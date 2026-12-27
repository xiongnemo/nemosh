package runtime

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/xiongnemo/nemosh/internal/applets"
	"github.com/xiongnemo/nemosh/internal/proc"
)

// timeout is busybox-w32's applet (coreutils/timeout.c): `timeout [-s SIG] [-k KILL_SECS] SECS
// PROG ARGS` runs PROG and ends it once SECS have passed, answering 124 then, or 137 when SIG
// is KILL, and PROG's own status when it finishes first. SECS is sleep's `N[.N][smhd]`.
//
// The shell had none, so `timeout 5 cmd` found whatever PATH held. On a Windows that is
// System32's timeout.exe, a different program, which refused the line as invalid syntax and
// never ran cmd. PROG runs as any command does here, a function or a builtin too, and ends as
// Ctrl-C ends one: at once, so -k's second wait has nothing left to wait for. A bad option, a
// bad signal or a missing PROG is 125, as busybox answers on Windows.
//
// GNU's options are taken too, which busybox's has not. --preserve-status answers as PROG ended,
// which once it is timed out is 128 and the signal, as on Linux. -v says which signal was sent.
// --signal and --kill-after are -s and -k. --foreground is what timeout here always does: PROG
// keeps the console, and only PROG is ended, not what it started, as busybox ends it.
func (r *Runtime) timeoutBuiltin(ctx context.Context, args []string) int {
	options, args, complaint := parseTimeoutOptions(args)
	if complaint != "" {
		fmt.Fprintf(r.streams.Stderr, "timeout: %s\n", complaint)
		return 125
	}
	signal, err := proc.ParseSignal(options.signal)
	if err != nil {
		fmt.Fprintf(r.streams.Stderr, "timeout: unknown signal '%s'\n", options.signal)
		return 125
	}
	if len(args) < 2 {
		fmt.Fprintln(r.streams.Stderr, "timeout: expected SECS and a command to run")
		return 125
	}
	limit, err := applets.ParseDuration(args[0])
	if err != nil {
		fmt.Fprintf(r.streams.Stderr, "timeout: invalid number '%s'\n", args[0])
		return 125
	}
	timed, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	status := r.runCommandResolved(timed, args[1:], true)
	if !errors.Is(timed.Err(), context.DeadlineExceeded) || ctx.Err() != nil {
		return status
	}
	if options.verbose {
		fmt.Fprintf(r.streams.Stderr, "timeout: sending signal %s to command '%s'\n", signalName(signal), args[1])
	}
	switch {
	case options.preserveStatus:
		return 128 + signal
	case signal == 9:
		return 137
	}
	return 124
}

type timeoutOptions struct {
	signal                  string
	verbose, preserveStatus bool
}

// timeoutLongNames is GNU timeout's long options, no two beginning alike.
var timeoutLongNames = [...]string{"foreground", "kill-after", "preserve-status", "signal", "verbose"}

// parseTimeoutOptions reads the options before SECS, which end at the first word that is not one,
// as both references end them. A complaint is in getopt's words, as both say them on Windows,
// whose getopt is NetBSD's.
func parseTimeoutOptions(args []string) (timeoutOptions, []string, string) {
	options := timeoutOptions{signal: "TERM"}
	for len(args) > 0 && len(args[0]) > 1 && args[0][0] == '-' {
		option := args[0]
		args = args[1:]
		if option == "--" {
			break
		}
		var complaint string
		if strings.HasPrefix(option, "--") {
			args, complaint = options.long(option, args)
		} else {
			args, complaint = options.short(option, args)
		}
		if complaint != "" {
			return options, nil, complaint
		}
	}
	return options, args, ""
}

func (o *timeoutOptions) long(option string, args []string) ([]string, string) {
	given, value, attached := strings.Cut(option[2:], "=")
	name := ""
	for _, candidate := range timeoutLongNames {
		if given != "" && strings.HasPrefix(candidate, given) {
			name = candidate
			break
		}
	}
	switch name {
	case "":
		return args, "unknown option -- " + option[2:]
	case "kill-after", "signal":
		if !attached {
			if len(args) == 0 {
				return args, "option requires an argument -- " + name
			}
			value, args = args[0], args[1:]
		}
		return args, o.set(name[0], value)
	case "foreground", "preserve-status", "verbose":
		if attached {
			return args, "option does not take an argument -- " + name
		}
		o.preserveStatus = o.preserveStatus || name == "preserve-status"
		o.verbose = o.verbose || name == "verbose"
	}
	return args, ""
}

// short reads a word of letters, -vsKILL among them: -v alone, -s and -k with the rest of the
// word or the next one.
func (o *timeoutOptions) short(option string, args []string) ([]string, string) {
	for position := 1; position < len(option); position++ {
		switch letter := option[position]; letter {
		case 'v':
			o.verbose = true
		case 's', 'k':
			value := option[position+1:]
			if value == "" {
				if len(args) == 0 {
					return args, fmt.Sprintf("option requires an argument -- %c", letter)
				}
				value, args = args[0], args[1:]
			}
			return args, o.set(letter, value)
		default:
			return args, fmt.Sprintf("unknown option -- %c", letter)
		}
	}
	return args, ""
}

// set is -s's signal, kept to be read once every option is, or -k's wait, which is only checked:
// PROG is gone the moment SIG is sent.
func (o *timeoutOptions) set(letter byte, value string) string {
	if letter == 's' {
		o.signal = value
		return ""
	}
	if _, err := applets.ParseDuration(value); err != nil {
		return fmt.Sprintf("invalid number '%s'", value)
	}
	return ""
}

// signalName is the table's name for signal, which -v says it sent.
func signalName(signal int) string {
	for _, known := range proc.Signals() {
		if known.Number == signal {
			return known.Name
		}
	}
	return strconv.Itoa(signal)
}
