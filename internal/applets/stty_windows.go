package applets

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

// Reading and setting the console's echo bit on Windows.
//
// A Windows console has a **mode word** rather than a termios structure, and echo is one bit
// of it: `ENABLE_ECHO_INPUT`. The bit only means anything while `ENABLE_LINE_INPUT` is also
// set -- the console echoes as part of assembling a line -- so turning echo off means
// clearing both, which is also what makes the input arrive a key at a time rather than a
// line at a time. That is exactly what a password prompt wants, and it is why `stty -echo`
// and a raw-mode toggle are nearly the same operation here where on Unix they are not.

// terminalEcho reports whether the console is echoing what is typed.
// consoleMode is a console handle's whole mode word, which `stty -g` saves.
func consoleMode(handle *os.File) (uint32, error) {
	var mode uint32
	if err := windows.GetConsoleMode(windows.Handle(handle.Fd()), &mode); err != nil {
		return 0, fmt.Errorf("cannot read the console mode: %s", CauseText(err))
	}
	return mode, nil
}

// setConsoleMode puts a whole mode word back, as `stty WORD` does with what -g printed.
func setConsoleMode(handle *os.File, mode uint32) error {
	if err := windows.SetConsoleMode(windows.Handle(handle.Fd()), mode); err != nil {
		return fmt.Errorf("cannot set the console mode: %s", CauseText(err))
	}
	return nil
}

func terminalEcho(handle *os.File) (bool, error) {
	var mode uint32
	if err := windows.GetConsoleMode(windows.Handle(handle.Fd()), &mode); err != nil {
		return false, fmt.Errorf("cannot read the console mode: %s", CauseText(err))
	}
	return mode&windows.ENABLE_ECHO_INPUT != 0, nil
}

func setTerminalEcho(handle *os.File, on bool) error {
	var mode uint32
	if err := windows.GetConsoleMode(windows.Handle(handle.Fd()), &mode); err != nil {
		return fmt.Errorf("cannot read the console mode: %s", CauseText(err))
	}
	if on {
		mode |= windows.ENABLE_ECHO_INPUT | windows.ENABLE_LINE_INPUT
	} else {
		// Both bits, because the console will not stop echoing while it is still
		// assembling lines for us.
		mode &^= windows.ENABLE_ECHO_INPUT | windows.ENABLE_LINE_INPUT
	}
	if err := windows.SetConsoleMode(windows.Handle(handle.Fd()), mode); err != nil {
		return fmt.Errorf("cannot set the console mode: %s", CauseText(err))
	}
	return nil
}

// makeTerminalSane puts back the three bits a shell expects to find in the input, and in the
// output a line feed that returns, as termios's sane has onlcr.
//
// Not the whole mode word: something else may have turned on virtual-terminal processing or
// mouse input deliberately, and `stty sane` is asked for when the *typing* has stopped
// working, not to undo everything.
func makeTerminalSane(handle *os.File) error {
	var mode uint32
	if err := windows.GetConsoleMode(windows.Handle(handle.Fd()), &mode); err != nil {
		return fmt.Errorf("cannot read the console mode: %s", CauseText(err))
	}
	mode |= windows.ENABLE_ECHO_INPUT | windows.ENABLE_LINE_INPUT | windows.ENABLE_PROCESSED_INPUT
	if err := windows.SetConsoleMode(windows.Handle(handle.Fd()), mode); err != nil {
		return fmt.Errorf("cannot set the console mode: %s", CauseText(err))
	}
	if output, ok := sttyOutputConsole(); ok {
		return makeOutputSane(output)
	}
	return nil
}

// makeOutputSane sets the output's mode, and sets it even when the word already reads right.
// Windows 10's conhost keeps whether a line feed returns once for the whole console, from the
// mode last given any screen buffer, so a program that gave its own buffer
// DISABLE_NEWLINE_AUTO_RETURN and died -- btop4win, crashing over ssh, 2026-11-27 -- left every
// line feed going straight down while this buffer's word still read 0x7. Setting it again is
// what gives the return back; reset's escapes did not.
func makeOutputSane(output *os.File) error {
	var mode uint32
	if err := windows.GetConsoleMode(windows.Handle(output.Fd()), &mode); err != nil {
		return fmt.Errorf("cannot read the console mode: %s", CauseText(err))
	}
	mode = (mode | windows.ENABLE_PROCESSED_OUTPUT | windows.ENABLE_WRAP_AT_EOL_OUTPUT) &^ windows.DISABLE_NEWLINE_AUTO_RETURN
	if err := windows.SetConsoleMode(windows.Handle(output.Fd()), mode); err != nil {
		return fmt.Errorf("cannot set the console mode: %s", CauseText(err))
	}
	return nil
}

const sttyLine = windows.ENABLE_LINE_INPUT | windows.ENABLE_ECHO_INPUT

// sttyConsoleBits is what a setting sets and clears of the console's input mode, and whether it is one
// that does.
func sttyConsoleBits(setting string) (set, clear uint32, ok bool) {
	switch setting {
	case "raw", "-cooked":
		return 0, sttyLine | windows.ENABLE_PROCESSED_INPUT, true
	case "-raw", "cooked":
		return sttyLine | windows.ENABLE_PROCESSED_INPUT, 0, true
	case "cbreak", "-icanon":
		return 0, sttyLine, true
	case "-cbreak", "icanon":
		return sttyLine, 0, true
	case "isig":
		return windows.ENABLE_PROCESSED_INPUT, 0, true
	case "-isig":
		return 0, windows.ENABLE_PROCESSED_INPUT, true
	case "-ixon", "-ixoff", "-ixany":
		return 0, 0, true
	}
	return 0, 0, false
}

func changeConsoleInput(handle *os.File, set, clear uint32) error {
	mode, err := consoleMode(handle)
	if err != nil {
		return err
	}
	return setConsoleMode(handle, mode&^clear|set)
}

// sttyAsItIs takes a setting with a value where the value is what a console does anyway, and refuses
// any other.
func sttyAsItIs(setting, value string) error {
	switch setting + " " + value {
	case "min 1", "time 0", "erase ^H", "erase ^?", "erase \b", "erase \x7f":
		return nil
	}
	return fmt.Errorf("invalid argument '%s' to '%s': a console's read ends with one key and waits for it, and Backspace erases", value, setting)
}
