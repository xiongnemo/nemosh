package applets

import (
	"context"
	"fmt"
	"io"
)

// tty, coreutils': whether standard input is a terminal, and its name. From a file or a pipe it is
// `not a tty` and status 1, as coreutils' is, and -s says the same by its status alone, which is
// what a script asks. The name is /dev/tty, whichever console it is: Windows gives a console none of
// its own, and that one opens it, `echo x > $(tty)`. busybox-w32 has no tty.
func newTtyApplet() Applet {
	return simpleApplet{name: "tty", runContext: func(ctx context.Context, args []string, stdin io.Reader, stdout, _ io.Writer) error {
		options, operands, err := parseAppletLongOptions(ctx, args, "silent=s quiet=s", "s", "")
		switch {
		case err != nil:
			return err
		case len(operands) > 0:
			return ExitStatusMessage(2, fmt.Errorf("extra operand '%s'", operands[0]))
		case !inputIsTerminal(ctx, stdin):
			if !options.has('s') {
				fmt.Fprintln(stdout, "not a tty")
			}
			return ExitStatus(1)
		case options.has('s'):
			return nil
		}
		_, err = fmt.Fprintln(stdout, "/dev/tty")
		return err
	}}
}
