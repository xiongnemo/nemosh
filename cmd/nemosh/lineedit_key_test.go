package main

import "testing"

// Keys arrive as bytes, and an arrow is three of them. The decoder has to say
// "not yet" for a partial sequence rather than guess, because an escape byte on
// its own is also a real key.
func TestDecodeKey(t *testing.T) {
	for _, test := range []struct {
		name     string
		input    string
		want     keyKind
		wantRune rune
		consumed int
	}{
		{name: "printable ascii", input: "a", want: keyRune, wantRune: 'a', consumed: 1},
		{name: "a multi-byte rune", input: "你", want: keyRune, wantRune: '你', consumed: 3},
		{name: "enter", input: "\r", want: keyEnter, consumed: 1},
		{name: "newline is enter too", input: "\n", want: keyEnter, consumed: 1},
		{name: "backspace", input: "\x7f", want: keyBackspace, consumed: 1},
		{name: "ctrl-h, which is ctrl-backspace too", input: "\x08", want: keyCtrlH, consumed: 1},
		{name: "shift-left moves a character", input: "\x1b[1;2D", want: keyLeft, consumed: 6},
		{name: "shift-right moves a character", input: "\x1b[1;2C", want: keyRight, consumed: 6},
		{name: "alt-left moves a word", input: "\x1b[1;3D", want: keyWordLeft, consumed: 6},
		{name: "ctrl-shift-left moves a word", input: "\x1b[1;6D", want: keyWordLeft, consumed: 6},
		{name: "ctrl-delete deletes a word", input: "\x1b[3;5~", want: keyDeleteWordForward, consumed: 6},
		{name: "alt-delete deletes a word", input: "\x1b[3;3~", want: keyDeleteWordForward, consumed: 6},
		{name: "shift-delete is delete", input: "\x1b[3;2~", want: keyDelete, consumed: 6},
		{name: "an unfinished modified delete", input: "\x1b[3;5", want: keyIncomplete},
		{name: "tab", input: "\t", want: keyTab, consumed: 1},
		{name: "ctrl-c", input: "\x03", want: keyInterrupt, consumed: 1},
		{name: "ctrl-d", input: "\x04", want: keyEndOfInput, consumed: 1},
		{name: "ctrl-z", input: "\x1a", want: keyCtrlZ, consumed: 1},
		{name: "ctrl-a", input: "\x01", want: keyHome, consumed: 1},
		{name: "ctrl-e", input: "\x05", want: keyEnd, consumed: 1},
		{name: "ctrl-u", input: "\x15", want: keyClearLine, consumed: 1},
		{name: "ctrl-w", input: "\x17", want: keyDeleteWord, consumed: 1},
		{name: "ctrl-l", input: "\x0c", want: keyClearScreen, consumed: 1},
		{name: "up", input: "\x1b[A", want: keyUp, consumed: 3},
		{name: "down", input: "\x1b[B", want: keyDown, consumed: 3},
		{name: "right", input: "\x1b[C", want: keyRight, consumed: 3},
		{name: "left", input: "\x1b[D", want: keyLeft, consumed: 3},
		{name: "home", input: "\x1b[H", want: keyHome, consumed: 3},
		{name: "end", input: "\x1b[F", want: keyEnd, consumed: 3},
		{name: "home, the other spelling", input: "\x1b[1~", want: keyHome, consumed: 4},
		{name: "delete", input: "\x1b[3~", want: keyDelete, consumed: 4},
		{name: "end, the other spelling", input: "\x1b[4~", want: keyEnd, consumed: 4},
		{name: "a lone escape", input: "\x1b", want: keyIncomplete},
		{name: "escape and bracket only", input: "\x1b[", want: keyIncomplete},
		{name: "an unfinished parameter", input: "\x1b[3", want: keyIncomplete},
		{name: "an incomplete rune", input: "\xe4\xbd", want: keyIncomplete},
		{name: "an unknown sequence is skipped whole", input: "\x1b[9~", want: keyUnknown, consumed: 4},
		// What a terminal reports once a program has turned the reports on and ended without
		// turning them off: the mouse, SGR-encoded, and a key in the kitty protocol with its
		// event type. Each is a control sequence, and the whole of it is skipped.
		{name: "a mouse report is skipped whole", input: "\x1b[<35;10;5M", want: keyUnknown, consumed: 11},
		{name: "so is a button's release", input: "\x1b[<0;10;5m", want: keyUnknown, consumed: 10},
		{name: "an unfinished mouse report", input: "\x1b[<35;10", want: keyIncomplete},
		{name: "a mouse report with no marker", input: "\x1b[32;10;5M", want: keyUnknown, consumed: 10},
		{name: "a kitty key report with its event type", input: "\x1b[99;5:3u", want: keyUnknown, consumed: 9},
		{name: "a broken sequence leaves the key after it", input: "\x1b[3\r", want: keyUnknown, consumed: 3},
		{name: "nothing at all", input: "", want: keyIncomplete},
	} {
		t.Run(test.name, func(t *testing.T) {
			// When
			key, consumed := decodeKey([]byte(test.input))

			// Then
			if key.kind != test.want {
				t.Fatalf("decodeKey(%q).kind = %v, want %v", test.input, key.kind, test.want)
			}
			if test.want == keyRune && key.value != test.wantRune {
				t.Fatalf("decodeKey(%q).value = %q, want %q", test.input, key.value, test.wantRune)
			}
			if test.want != keyIncomplete && consumed != test.consumed {
				t.Fatalf("decodeKey(%q) consumed %d, want %d", test.input, consumed, test.consumed)
			}
		})
	}
}

// After an ssh session to a program that had turned on mouse tracking ended when the machine
// slept, moving the mouse over Windows Terminal typed `35;10;5M` into the line: the editor read
// ESC [ < as a key and the rest of the report as text, and its semicolons made commands of it.
func TestLineEditor_leavesOutWhatATerminalReportsUnasked(t *testing.T) {
	// When
	line, err, _ := editLine(t, "ec\x1b[<35;10;5M\x1b[<35;11;5Mho\x1b[99;5:3u hi\r")

	// Then
	if err != nil {
		t.Fatalf("readLine: %v", err)
	}
	if line != "echo hi" {
		t.Fatalf("line = %q, want %q", line, "echo hi")
	}
}

// A sequence split across two reads must survive, because a terminal is free to
// deliver an arrow key one byte at a time.
func TestDecodeKey_acceptsASequenceArrivingInPieces(t *testing.T) {
	// Given
	var pending []byte

	// When: the three bytes of an up arrow arrive separately
	for _, b := range []byte{0x1b, '[', 'A'} {
		pending = append(pending, b)
		key, consumed := decodeKey(pending)
		if key.kind == keyIncomplete {
			continue
		}
		// Then
		if key.kind != keyUp || consumed != 3 {
			t.Fatalf("decoded %v consuming %d, want keyUp consuming 3", key.kind, consumed)
		}
		return
	}
	t.Fatal("the sequence never completed")
}

// The Meta bindings readline defines for word motion and word deletion, taken
// from bash's own `bind -q`: kill-word is "\ed", backward-kill-word is "\e\C-h"
// and "\e\C-?", backward-word is "\eb" and "\e[1;5D", forward-word is "\ef" and
// "\e[1;5C".
func TestDecodeKey_readsTheMetaWordBindings(t *testing.T) {
	for _, test := range []struct {
		name     string
		input    string
		want     keyKind
		consumed int
	}{
		{name: "alt-d kills the word forward", input: "\x1bd", want: keyDeleteWordForward, consumed: 2},
		{name: "alt-backspace kills it backward", input: "\x1b\x7f", want: keyDeleteWord, consumed: 2},
		{name: "alt-ctrl-h does too", input: "\x1b\x08", want: keyDeleteWord, consumed: 2},
		{name: "alt-b moves back a word", input: "\x1bb", want: keyWordLeft, consumed: 2},
		{name: "alt-f moves forward a word", input: "\x1bf", want: keyWordRight, consumed: 2},
		{name: "ctrl-left moves back a word", input: "\x1b[1;5D", want: keyWordLeft, consumed: 6},
		{name: "ctrl-right moves forward a word", input: "\x1b[1;5C", want: keyWordRight, consumed: 6},
		{name: "an unbound meta key is skipped, not inserted", input: "\x1bq", want: keyUnknown, consumed: 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			key, consumed := decodeKey([]byte(test.input))
			if key.kind != test.want {
				t.Fatalf("decodeKey(%q).kind = %v, want %v", test.input, key.kind, test.want)
			}
			if consumed != test.consumed {
				t.Fatalf("decodeKey(%q) consumed %d, want %d", test.input, consumed, test.consumed)
			}
		})
	}
}
