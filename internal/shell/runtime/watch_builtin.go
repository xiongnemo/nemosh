package runtime

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/xiongnemo/nemosh/internal/applets"
)

// watch is busybox's applet (procps/watch.c), a builtin here because it runs a command line as
// the shell runs one. Every SEC seconds, two unless -n says, it clears the screen, heads it
// `Every 2.0s: CMD` with the date and time at its right edge and a blank line under, and runs
// CMD: its words joined with blanks and read as shell text, as `sh -c` would read them, or under
// -x run as the words they are. -t leaves the heading out. -d shows what changed since the run
// before in reverse video, as GNU's watch does (watchHighlight); busybox takes it and does
// nothing with it. It runs until it is interrupted, and answers as an interrupted command
// does. It was not here, and Windows has no program of the name.
func (r *Runtime) watchBuiltin(ctx context.Context, args []string) int {
	options, words, status := r.parseWatchArgs(args)
	if status != 0 {
		return status
	}
	command := strings.Join(words, " ")
	run := func(shell Runtime) {
		if options.execute {
			shell.runCommandResolved(ctx, words, true)
		} else {
			shell.runShellText(ctx, command)
		}
	}
	var previous *string
	for {
		fmt.Fprint(r.streams.Stdout, "\033[H\033[J")
		if options.heading {
			width := applets.TerminalColumns(r.streams.Stderr)
			fmt.Fprintf(r.streams.Stdout, "%s\n\n", watchHeading(options.period, command, width, r.now()))
		}
		if !options.differences {
			run(*r)
		} else if output := r.watchCapture(ctx, run); previous == nil {
			fmt.Fprint(r.streams.Stdout, output)
			previous = &output
		} else {
			fmt.Fprint(r.streams.Stdout, watchHighlight(*previous, output))
			previous = &output
		}
		select {
		case <-ctx.Done():
			return contextStatus(ctx)
		case <-time.After(options.period):
		}
	}
}

// watchOptions are what watch's options ask for.
type watchOptions struct {
	period                        time.Duration
	heading, execute, differences bool
}

// parseWatchArgs reads watch's options, up to the first word that is not one, as busybox's "+"
// stops there.
func (r *Runtime) parseWatchArgs(args []string) (watchOptions, []string, int) {
	options := watchOptions{period: 2 * time.Second, heading: true}
	for len(args) > 0 && len(args[0]) > 1 && args[0][0] == '-' {
		option := args[0]
		args = args[1:]
		if option == "--" {
			break
		}
		for index := 1; index < len(option); index++ {
			switch option[index] {
			case 'd':
				options.differences = true
			case 't':
				options.heading = false
			case 'x':
				options.execute = true
			case 'n':
				value := option[index+1:]
				if value == "" && len(args) > 0 {
					value, args = args[0], args[1:]
				}
				parsed, err := applets.ParseDuration(value)
				if err != nil || value == "" {
					fmt.Fprintf(r.streams.Stderr, "%swatch: invalid number '%s'\n", r.diagnosticPrefix(), value)
					return options, nil, 1
				}
				options.period, index = parsed, len(option)
			default:
				fmt.Fprintf(r.streams.Stderr, "%swatch: unknown option -- %c\n", r.diagnosticPrefix(), option[index])
				return options, nil, 1
			}
		}
	}
	if len(args) == 0 {
		fmt.Fprintf(r.streams.Stderr, "%swatch: expected a command to run\n", r.diagnosticPrefix())
		return options, nil, 1
	}
	return options, args, 0
}

// watchHeading is busybox's: `Every 2.0s: CMD` padded to the terminal's width, and the date and
// time written over its last twenty columns but one, where the width leaves room for them.
func watchHeading(period time.Duration, command string, width int, now time.Time) string {
	heading := fmt.Sprintf("Every %.1fs: %-*s", period.Seconds(), width, command)
	const stamp = len("2006-01-02 15:04:05") + 1
	if stamp < width && width <= len(heading) {
		heading = heading[:width-stamp] + now.Format("2006-01-02 15:04:05")
	}
	return heading
}
