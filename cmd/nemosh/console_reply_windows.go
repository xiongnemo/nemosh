package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// readConsoleReply is a line typed at the console, read as one is with no editor -- echoed, the
// console's own editing, Enter ending it -- whatever modes a program left the input in, which go
// back before it returns; nothing runs in between. What else was typed or pasted stays for the
// prompt. It answers the question terminal_profile_offer_windows.go asks before the first one.
//
// ReadConsoleW itself, not the file's Read: Ctrl+C ends that read with nothing, and Go's Read
// read again, so the line typed after Ctrl+C was taken as the answer, and gone from the prompt.
func readConsoleReply(terminal *os.File) string {
	handle := windows.Handle(terminal.Fd())
	var mode uint32
	if windows.GetConsoleMode(handle, &mode) == nil {
		cooked := mode | windows.ENABLE_LINE_INPUT | windows.ENABLE_ECHO_INPUT | windows.ENABLE_PROCESSED_INPUT
		if cooked != mode && windows.SetConsoleMode(handle, cooked) == nil {
			defer windows.SetConsoleMode(handle, mode)
		}
	}
	units := make([]uint16, 1024)
	var read uint32
	if windows.ReadConsole(handle, &units[0], uint32(len(units)), &read, nil) != nil {
		return ""
	}
	return windows.UTF16ToString(units[:read])
}
