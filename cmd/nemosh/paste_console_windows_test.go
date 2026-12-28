//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// What is pasted, through a real console and into a file, compared with the text it was: a paste
// that lost characters, or stopped part of the way, passed every test that had no console in it.
// Each text ends in END, which is how the test knows that all of it was taken.

// pastedLines are one line each, which is what a paste usually is.
func pastedLines() map[string]string {
	var ascii, long strings.Builder
	for c := ' '; c <= '~'; c++ {
		// The prompt's command has the text in single quotes.
		if c != '\'' {
			ascii.WriteRune(c)
		}
	}
	for word := range 600 {
		fmt.Fprintf(&long, "w%04d ", word)
	}
	return map[string]string{
		"every character of ASCII": strings.Repeat(ascii.String(), 3) + "END",
		"what no key types":        strings.Repeat("中文，“引号”——… and English → £ é 👍 ", 5) + "END",
		"tabs":                     "one\ttwo\t\tfour  and blanks\tEND",
		"a long one":               long.String() + "END",
	}
}

// pastedText is lines of every length, blank ones and a long one last among them.
func pastedText() string {
	var text strings.Builder
	for line := range 300 {
		if line%7 != 3 {
			fmt.Fprintf(&text, "%s%03d %s", strings.Repeat("\t", line%3), line, strings.Repeat("字 word ", line%12))
		}
		text.WriteByte('\n')
	}
	return text.String() + strings.Repeat("the last is long, ", 40) + "END"
}

// asPasted is text as a terminal sends it, each line's end the character Enter is.
func asPasted(text string, marked bool) string {
	text = strings.ReplaceAll(text, "\n", "\r")
	if marked {
		return "\x1b[200~" + text + "\x1b[201~"
	}
	return text
}

// pasteHome is a home whose prompt is one a test can wait for.
func pasteHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".nemoshrc"), []byte("PS1='ready> '\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return home
}

func checkPasted(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) == want {
		return
	}
	at := 0
	for at < len(got) && at < len(want) && got[at] == want[at] {
		at++
	}
	t.Errorf("%d bytes came of %d, and from byte %d they are %.60q, want %.60q", len(got), len(want), at, got[at:], want[at:])
}

func TestPaste_isWholeInNano(t *testing.T) {
	shell := buildCtrlCShell(t)
	pasteHome(t)
	texts := pastedLines()
	texts["many lines"] = pastedText()
	for name, text := range texts {
		t.Run(name, func(t *testing.T) {
			// Given
			file := filepath.Join(t.TempDir(), "pasted.txt")
			console := startPseudoConsole(t, syscall.EscapeArg(shell)+" nano "+syscall.EscapeArg(file), t.TempDir())
			console.await("Write Out")
			time.Sleep(200 * time.Millisecond)

			// When: nano asks for no marks, so it is sent none
			console.press(asPasted(text, false))
			console.await("END")
			console.press("\x0f")
			console.await("File Name to Write")
			console.press("\r")
			console.await("Wrote")
			console.press("\x18")
			console.ended()

			// Then
			checkPasted(t, file, text)
		})
	}
}

// At the prompt, marked as Windows Terminal marks a paste and as keys alone, which is all Windows
// 10's console sends: that one lost the tabs.
func TestPaste_isWholeAtThePrompt(t *testing.T) {
	shell := buildCtrlCShell(t)
	pasteHome(t)
	for name, text := range pastedLines() {
		for _, marked := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, marked %v", name, marked), func(t *testing.T) {
				// Given
				directory := t.TempDir()
				console := startPseudoConsole(t, syscall.EscapeArg(shell)+" -i", directory)
				console.await("ready>")
				time.Sleep(200 * time.Millisecond)

				// When
				console.press(asPasted("printf '%s' '"+text+"' > pasted.txt; echo WRITTEN | tr A-Z a-z", marked))
				console.await("a-z")
				console.press("\r")
				console.await("written")
				console.press("exit\r")
				console.ended()

				// Then
				checkPasted(t, filepath.Join(directory, "pasted.txt"), text)
			})
		}
	}
}
