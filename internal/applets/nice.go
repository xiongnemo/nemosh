package applets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/xiongnemo/nemosh/internal/proc"
)

// nice and renice, coreutils' and util-linux's: a command run, or a process already running, at another
// priority. Windows has six classes of it and not forty steps, so a nice value is the class Cygwin takes
// it for, and reads back as that class's own; see internal/proc/nice_windows.go. A program started by one
// that is niced is niced too, as Windows has it for the two classes below normal. busybox has both
// applets and busybox-w32 is built without them.

// niceApplet is a type of its own, as nohupApplet is: it looks a command up in the registry, which a
// function value in the table would make the table's initialisation depend on itself.
type niceApplet struct{}

func newNiceApplet() Applet     { return niceApplet{} }
func (niceApplet) Name() string { return "nice" }

func (niceApplet) Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	adjustment, given, command, err := parseNice(args)
	if err != nil {
		return ExitStatusMessage(125, err)
	}
	if len(command) == 0 {
		if given {
			return ExitStatusMessage(125, errors.New("a command must be given with an adjustment"))
		}
		_, err := fmt.Fprintln(stdout, proc.OwnNice())
		return err
	}
	// An applet runs as a program of its own, since a priority is a process's.
	program, programArgs, ok := nohupProgram(ctx, command[0], command[1:])
	if !ok {
		return commandNotFound(command[0])
	}
	return program.Run(WithPriority(ctx, proc.PriorityClass(proc.OwnNice()+adjustment)), programArgs, stdin, stdout, stderr)
}

// parseNice reads nice's options: -n N, --adjustment=N, and the old -N and --N, which is -(-N). Without
// one the adjustment is 10.
func parseNice(args []string) (adjustment int, given bool, command []string, err error) {
	adjustment = 10
	for index := 0; index < len(args); index++ {
		option, value := args[index], ""
		switch {
		case option == "--":
			return adjustment, given, args[index+1:], nil
		case len(option) > 1 && option[0] == '-' && (isDecimalDigit(option[1]) || len(option) > 2 && (option[1] == '-' || option[1] == '+') && isDecimalDigit(option[2])):
			value = option[1:]
		case option == "-n" || option == "--adjustment":
			index++
			if index == len(args) {
				return 0, false, nil, missingOptionArgument(strings.TrimLeft(option, "-"))
			}
			value = args[index]
		case strings.HasPrefix(option, "--adjustment="):
			value = strings.TrimPrefix(option, "--adjustment=")
		case strings.HasPrefix(option, "-n"):
			value = option[2:]
		case len(option) > 1 && option[0] == '-':
			return 0, false, nil, unknownOption(option)
		default:
			return adjustment, given, args[index:], nil
		}
		if adjustment, err = strconv.Atoi(value); err != nil {
			return 0, false, nil, fmt.Errorf("invalid adjustment '%s'", value)
		}
		given = true
	}
	return adjustment, given, nil, nil
}

// newReniceApplet is `renice [-n] N [-p] PID...`: each process given nice value N, or with --relative its
// own and N more, and what it had and has said. busybox's -n is relative; Debian's is not.
func newReniceApplet() Applet {
	return simpleApplet{name: "renice", run: func(args []string, _ io.Reader, stdout, stderr io.Writer) error {
		value, relative, pids := "", false, []string{}
		for index := 0; index < len(args); index++ {
			option := args[index]
			name, attached, valued := strings.Cut(option, "=")
			switch {
			case option == "-p" || option == "--pid" || option == "--":
			case name == "-n" || name == "--priority" || name == "--relative":
				if !valued {
					if index++; index == len(args) {
						return missingOptionArgument(strings.TrimLeft(name, "-"))
					}
					attached = args[index]
				}
				value, relative = attached, name == "--relative"
			case strings.HasPrefix(option, "-n") && len(option) > 2:
				value = option[2:]
			case option == "-g" || option == "-u" || option == "--pgrp" || option == "--user":
				return fmt.Errorf("%s is not supported: name the processes, `renice -n %s $(pgrep -u USER)`", option, orElse(value, "N"))
			case len(option) > 1 && option[0] == '-' && !isDecimalDigit(option[1]):
				return unknownOption(option)
			case value == "":
				value = option
			default:
				pids = append(pids, option)
			}
		}
		if value == "" || len(pids) == 0 {
			return errors.New("not enough arguments")
		}
		nice, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("invalid priority '%s'", value)
		}
		failed := false
		for _, text := range pids {
			pid, err := strconv.Atoi(text)
			if err != nil {
				return fmt.Errorf("bad process ID value: %s", text)
			}
			before, after, err := proc.SetNice(pid, nice, relative)
			if err != nil {
				fmt.Fprintf(stderr, "renice: failed to set priority for %d (process ID): %v\n", pid, err)
				failed = true
				continue
			}
			if _, err := fmt.Fprintf(stdout, "%d (process ID) old priority %d, new priority %d\n", pid, before, after); err != nil {
				return err
			}
		}
		if failed {
			return ExitStatus(1)
		}
		return nil
	}}
}

func orElse(text, other string) string {
	if text == "" {
		return other
	}
	return text
}
