package applets

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"golang.org/x/term"
)

// stty, scoped to what a Windows console can actually answer.
//
// The full command sets forty-odd termios flags, most of which describe a serial line: parity,
// baud rate, flow control, the erase and kill characters. **Windows has none of that.** Its
// console is a different object with a handful of mode bits, and the honest set of questions
// it can answer is small:
//
//	stty size        the window, as ROWS COLS
//	stty -echo       stop echoing what is typed -- the reason scripts call stty at all
//	stty echo        start again
//	stty sane        put it back the way a shell expects it
//	stty -a          report what this can say
//	stty -g          the state as one word, which `stty WORD` puts back (stty_saved.go)
//	stty raw         a key at a time, unechoed, ^C a key like another; -raw or cooked undoes it
//	stty -icanon     a key at a time, ^C still an interrupt, as cbreak; icanon undoes it
//	stty -isig       ^C a key like another; isig undoes it
//
// Those are the console's modes. What it does anyway is taken as said: `min 1 time 0`, a read ends
// with a key; -ixon, ^S stops nothing; and erase ^H or ^?, which both erase. Everything else is
// **refused by name**: a `stty` that accepted a setting and did nothing would be worse than one that
// is not there, the script carrying on believing the terminal had changed. The echo is the console's
// as part of a line, so what ends the lines ends it too, and icanon and cooked bring it back.
func newSttyApplet() Applet {
	return simpleApplet{name: "stty", run: func(args []string, _ io.Reader, stdout, _ io.Writer) error {
		if err := checkSttyWords(args); err != nil {
			return err
		}
		settings := sttySettings(args)
		handle, ok := sttyTerminal()
		if !ok {
			return fmt.Errorf("standard input: not a terminal")
		}
		if len(settings) == 0 || (len(settings) == 1 && settings[0] == "-a") {
			return writeSttyReport(stdout, handle, len(settings) == 1)
		}
		if len(settings) == 1 && settings[0] == "-g" {
			return writeSttySaved(stdout, handle)
		}
		return applySttySettings(stdout, handle, settings)
	}}
}

// checkSttyWords refuses a dashed word that is neither an option, -a or -g, nor a setting, -echo.
// Not getopt, which read -echo as the options e, c, h and o and refused the e, so `stty -echo`
// failed on every real console.
func checkSttyWords(words []string) error {
	for _, word := range words {
		switch _, _, console := sttyConsoleBits(word); {
		case !strings.HasPrefix(word, "-"), word == "-a", word == "-g", word == "-echo", console:
		default:
			return fmt.Errorf("unknown option -- %s", strings.TrimPrefix(word, "-"))
		}
	}
	return nil
}

// sttyWindow is the window's columns and rows, which only a console's output handle answers:
// asked of the input handle, Windows said Bad file descriptor, and `stty` and `stty size` failed
// on every real console.
func sttyWindow(handle *os.File) (int, int, error) {
	if console, ok := sttyOutputConsole(); ok {
		handle = console
	}
	columns, rows, err := term.GetSize(int(handle.Fd()))
	if err != nil {
		return 0, 0, fmt.Errorf("cannot read the terminal size: %s", CauseText(err))
	}
	return columns, rows, nil
}

// sttySettings keeps the arguments in the order they were written, because stty's are
// positional -- `stty -echo echo` ends with echo on.
func sttySettings(args []string) []string {
	settings := make([]string, 0, len(args))
	settings = append(settings, args...)
	return settings
}

// sttyTerminal answers the handle to ask about, preferring standard input.
//
// Standard input first because that is what stty describes, and standard output second
// because `stty size > file` is a thing people write and the window is the same either way.
func sttyTerminal() (*os.File, bool) {
	for _, file := range []*os.File{os.Stdin, os.Stdout, os.Stderr} {
		if term.IsTerminal(int(file.Fd())) {
			return file, true
		}
	}
	return nil, false
}

func writeSttyReport(out io.Writer, handle *os.File, verbose bool) error {
	columns, rows, err := sttyWindow(handle)
	if err != nil {
		return err
	}
	echo, err := terminalEcho(handle)
	if err != nil {
		return err
	}
	state := "echo"
	if !echo {
		state = "-echo"
	}
	if !verbose {
		// The bare form is one line, as the references' is -- theirs lists speed and a
		// line discipline, neither of which a Windows console has.
		_, err := fmt.Fprintf(out, "rows %d; columns %d; %s\n", rows, columns, state)
		return err
	}
	_, err = fmt.Fprintf(out, "rows %d; columns %d;\n%s\n", rows, columns, state)
	return err
}

func applySttySettings(out io.Writer, handle *os.File, settings []string) error {
	// Whatever was set before a setting failed is set, and kept.
	defer func() {
		if slices.ContainsFunc(settings, func(setting string) bool { return setting != "size" }) {
			noteSttySet(handle)
		}
	}()
	for index := 0; index < len(settings); index++ {
		setting := settings[index]
		if set, clear, console := sttyConsoleBits(setting); console {
			if err := changeConsoleInput(handle, set, clear); err != nil {
				return err
			}
			continue
		}
		switch setting {
		case "min", "time", "erase":
			if index+1 >= len(settings) {
				return fmt.Errorf("missing argument to '%s'", setting)
			}
			index++
			if err := sttyAsItIs(setting, settings[index]); err != nil {
				return err
			}
		case "size":
			columns, rows, err := sttyWindow(handle)
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintf(out, "%d %d\n", rows, columns); err != nil {
				return err
			}
		case "echo":
			if err := setTerminalEcho(handle, true); err != nil {
				return err
			}
		case "-echo":
			if err := setTerminalEcho(handle, false); err != nil {
				return err
			}
		case "sane":
			// What a shell expects to find: echo on, and whatever else the platform
			// layer considers normal.
			if err := makeTerminalSane(handle); err != nil {
				return err
			}
		default:
			if in, out, hasOut, ok := parseSttySaved(setting); ok {
				if err := restoreSttySaved(handle, in, out, hasOut); err != nil {
					return err
				}
				continue
			}
			return fmt.Errorf("invalid argument '%s': this stty knows size, sane, [-]echo, [-]raw, [-]cooked, [-]icanon, [-]cbreak, [-]isig, -a, -g and what -g prints", strings.TrimSpace(setting))
		}
	}
	return nil
}
