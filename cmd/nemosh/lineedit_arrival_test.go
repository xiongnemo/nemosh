package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// arrivals is a console's input as it comes: each piece is there whole once the one before it has
// been read, and a read takes what the editor has room for, 64 bytes.
type arrivals struct {
	pieces []arrival
	left   string
	// ran is that the command before the line has just run, so what was typed meanwhile is there.
	ran bool
}

type arrival struct {
	keys string
	// ahead says the keys were typed while the command before the line ran, and took is how long
	// the editor was busy, a completion being worked out, as they were typed.
	ahead bool
	took  time.Duration
}

func (a *arrivals) Read(into []byte) (int, error) {
	if a.left == "" {
		if len(a.pieces) == 0 {
			return 0, io.EOF
		}
		a.left, a.pieces, a.ran = a.pieces[0].keys, a.pieces[1:], false
	}
	count := copy(into, a.left)
	a.left = a.left[count:]
	return count, nil
}

func (a *arrivals) waiting(time.Duration) bool {
	if a.left != "" || len(a.pieces) == 0 {
		return a.left != ""
	}
	time.Sleep(a.pieces[0].took)
	return a.pieces[0].took > 0 || a.pieces[0].ahead && a.ran
}

// A console that does not mark a paste hands it over as keys, and a Tab in it was a completion: a
// table's row pasted at the prompt of Windows 10's console lost its tabs, `a<Tab>b` arriving as
// `ab`. What comes faster than anyone types is text; a Tab somebody pressed completes, whether the
// editor was waiting for it or was busy as it was typed.
func TestLineEditor_takesATabInAnUnmarkedPasteAsText(t *testing.T) {
	long := "echo 0123456789 0123456789 0123456789 0123456789 0123456789 012"
	for _, test := range []struct {
		name   string
		pieces []arrival
		want   []string
	}{
		{"a paste", []arrival{{keys: "echo a\tb\t\tc"}, {keys: "\r"}}, []string{"echo a\tb\t\tc"}},
		{"a tab first", []arrival{{keys: "\techo a"}, {keys: "\r"}}, []string{"\techo a"}},
		{"the tab last of what one read took", []arrival{{keys: long + "\tb"}, {keys: "\r"}}, []string{long + "\tb"}},
		{"two lines", []arrival{{keys: "echo a\tb\recho c\td\r"}}, []string{"echo a\tb", "echo c\td"}},
		{"typed", []arrival{{keys: "l"}, {keys: "s"}, {keys: " "}, {keys: "f"}, {keys: "\t"}, {keys: "\r"}}, []string{"ls found "}},
		{"sent by a program, the tab last", []arrival{{keys: "ls f\t"}, {keys: "\r"}}, []string{"ls found "}},
		{"typed while a command ran", []arrival{{keys: "ls f\tx\r", ahead: true}}, []string{"ls found x"}},
		{"typed while the editor was busy", []arrival{{keys: "l"}, {keys: "s f\tx", took: 200 * time.Millisecond}, {keys: "\r"}},
			[]string{"ls found x"}},
		{"typed after a pasted line, as it ran", []arrival{{keys: "echo a\tb\r"}, {keys: "ls f\tx\r", ahead: true}},
			[]string{"echo a\tb", "ls found x"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			// Given: a directory with one name beginning with f, and nothing on PATH
			directory := t.TempDir()
			if err := os.WriteFile(filepath.Join(directory, "found"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			input := &arrivals{pieces: test.pieces}
			editor := newLineEditor(input, io.Discard, directory)
			editor.width = func() int { return 80 }
			editor.commands = newShellCommands(settledIndex(t, ""))
			editor.inputWaiting = input.waiting

			for _, want := range test.want {
				// When
				input.ran = true
				line, err := editor.readLine(context.Background(), "$ ")
				// Then
				if err != nil || line != want {
					t.Fatalf("line = %q, %v; want %q", line, err, want)
				}
			}
		})
	}
}

// The keys of a paste already read are drawn once, not once each.
func TestLineEditor_drawsKeysThatCameTogetherOnce(t *testing.T) {
	input := &arrivals{pieces: []arrival{{keys: "echo 你好 and more"}, {keys: "\r"}}}
	draws := &countedWrites{}
	editor := newLineEditor(input, draws, t.TempDir())
	editor.width = func() int { return 80 }
	editor.commands = newShellCommands(settledIndex(t, ""))
	editor.inputWaiting = input.waiting

	line, err := editor.readLine(context.Background(), "$ ")

	if err != nil || line != "echo 你好 and more" {
		t.Fatalf("line = %q, %v", line, err)
	}
	// The prompt, the line, and the newline Enter writes.
	if draws.count != 3 {
		t.Fatalf("%d writes for one paste, want 3", draws.count)
	}
}

type countedWrites struct{ count int }

func (w *countedWrites) Write(text []byte) (int, error) { w.count++; return len(text), nil }
