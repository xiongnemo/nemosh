package main

import "unicode/utf8"

type keyKind int

const (
	// keyIncomplete means the bytes so far are a prefix of something longer.
	// A terminal is free to deliver an escape sequence one byte at a time, so
	// guessing here would turn a slow arrow key into a stray Escape.
	keyIncomplete keyKind = iota
	keyUnknown
	keyRune
	keyEnter
	keyBackspace
	keyDelete
	keyTab
	keyInterrupt
	keyEndOfInput
	keyUp
	keyDown
	keyLeft
	keyRight
	keyHome
	keyEnd
	keyClearLine
	// keyKillToEnd is ^K and keyYank is ^Y. The pair is the point: the three kill
	// keys destroyed what they removed until yank existed to take it back.
	keyKillToEnd
	keyYank
	// keyYankPop is M-y: straight after ^Y, the kill before the one it put in.
	keyYankPop
	keyDeleteWord
	keyDeleteWordForward
	keyWordLeft
	keyWordRight
	keyClearScreen
	keyReverseSearch
	// keyAbort is Ctrl-G, which readline binds to abort. It only means anything
	// during an incremental search, where it is the escape hatch that puts the
	// line back.
	keyAbort
	// Page Up and Page Down: history filtered by what is left of the cursor, which is
	// zsh's history-beginning-search-backward and -forward. A third way to reach history
	// beside the arrows and Ctrl-R, and the one that matches how a command is usually
	// remembered -- by how it started. See lineedit_prefix_history.go.
	keyHistoryPrefixBackward
	keyHistoryPrefixForward
	// readline's, which busybox's editor has not got: transpose-chars, C-t; yank-last-arg,
	// M-. and M-_; and M-u, M-l and M-c, which change a word's case, the letter the value.
	// See lineedit_readline.go.
	keyTranspose
	keyYankLastArg
	keyWordCase
	// keyEscape is Escape on its own, which is only a key in vi mode: it goes to command
	// mode. See lineedit_vi.go.
	keyEscape
	// keyUndo is C-_ and C-x C-u, and keyRevertLine M-r: readline's undo and revert-line.
	// See lineedit_undo.go.
	keyUndo
	keyRevertLine
	// keyEditAndExecute is C-x C-e, readline's edit-and-execute-command: the line goes to an
	// editor, and what it leaves runs. See edit_and_execute.go.
	keyEditAndExecute
	// keyCtrlZ turns the line's backslashes into slashes, as busybox-w32's editor does, or
	// is end of input under NEMOSH_CTRL_Z=eof; see lineedit_ctrlz.go.
	keyCtrlZ
	// keyPasteStart and keyPasteEnd are the marks a terminal in bracketed-paste mode puts
	// around what is pasted; see lineedit_paste.go.
	keyPasteStart
	keyPasteEnd
	// keyPaste is what came between them, gathered into text by readPaste.
	keyPaste
	// keyCtrlH is 0x08: Ctrl+Backspace in Windows Terminal, and Backspace on a terminal set to
	// erase with ^H. nextKey makes it one or the other; see lineedit_ctrlh.go.
	keyCtrlH
	// keyBoundCommand is keys bind -x bound to a shell command, which text holds; see
	// lineedit_bind.go.
	keyBoundCommand
)

type key struct {
	kind  keyKind
	value rune
	// text is what keyPaste carries.
	text string
}

// decodeKey reads one key from the front of buffer, returning how many bytes it
// consumed. A zero count with keyIncomplete means "read more first".
//
// Ctrl-D reports end of input. Ctrl-Z, the Windows spelling of it, is a key of its own,
// which the editor reads as busybox-w32's does, or as end of input when asked to; see
// lineedit_ctrlz.go.
func decodeKey(buffer []byte) (key, int) {
	if len(buffer) == 0 {
		return key{kind: keyIncomplete}, 0
	}
	switch buffer[0] {
	case '\r':
		// CRLF is one Enter, not two. In raw mode Enter arrives as a bare CR, which is
		// what this normally sees -- but a command reads the same console in cooked mode,
		// where a line comes back ending CRLF, and whatever it did not consume is still
		// buffered when the editor reads next. Two Enters there is two empty commands and
		// a spare prompt for each: ending `wc` with Ctrl-Z printed three.
		if len(buffer) > 1 && buffer[1] == '\n' {
			return key{kind: keyEnter}, 2
		}
		return key{kind: keyEnter}, 1
	case '\n':
		// A bare line feed is still Enter: that is how a pipe or a file spells it, and
		// `nemosh < script` depends on it.
		return key{kind: keyEnter}, 1
	case 0x7f:
		return key{kind: keyBackspace}, 1
	case 0x08:
		return key{kind: keyCtrlH}, 1
	case '\t':
		return key{kind: keyTab}, 1
	case 0x03:
		return key{kind: keyInterrupt}, 1
	case 0x04:
		return key{kind: keyEndOfInput}, 1
	case 0x1a:
		return key{kind: keyCtrlZ}, 1
	case 0x01:
		return key{kind: keyHome}, 1
	// C-b, C-f, C-p and C-n are the arrows, as busybox's editor and readline bind them.
	case 0x02:
		return key{kind: keyLeft}, 1
	case 0x06:
		return key{kind: keyRight}, 1
	case 0x10:
		return key{kind: keyUp}, 1
	case 0x0e:
		return key{kind: keyDown}, 1
	case 0x14:
		return key{kind: keyTranspose}, 1
	case 0x05:
		return key{kind: keyEnd}, 1
	case 0x07:
		return key{kind: keyAbort}, 1
	case 0x0c:
		return key{kind: keyClearScreen}, 1
	case 0x12:
		return key{kind: keyReverseSearch}, 1
	case 0x0b:
		return key{kind: keyKillToEnd}, 1
	case 0x19:
		return key{kind: keyYank}, 1
	case 0x15:
		return key{kind: keyClearLine}, 1
	case 0x17:
		return key{kind: keyDeleteWord}, 1
	case 0x1f:
		return key{kind: keyUndo}, 1
	case 0x00:
		// C-@, which Ctrl+Space sends: readline's set-mark.
		return key{kind: keySetMark}, 1
	case 0x18:
		return decodeControlX(buffer)
	case 0x1b:
		return decodeEscapeSequence(buffer)
	}
	if buffer[0] < 0x20 {
		return key{kind: keyUnknown}, 1
	}
	r, size := utf8.DecodeRune(buffer)
	if r == utf8.RuneError && size <= 1 {
		// Either a real replacement character split across reads, or invalid
		// input. Wait for more before deciding.
		if !utf8.FullRune(buffer) {
			return key{kind: keyIncomplete}, 0
		}
		return key{kind: keyUnknown}, 1
	}
	return key{kind: keyRune, value: r}, size
}

// decodeViKey is decodeKey for vi mode, where Escape is a key of its own. Only a terminal's
// sequence, `[` or `O` after it, is read with it; any other byte is the next key, so an Escape
// typed just before a command letter is both, as busybox's read_key splits them.
func decodeViKey(buffer []byte) (key, int) {
	if len(buffer) >= 2 && buffer[0] == 0x1b && buffer[1] != '[' && buffer[1] != 'O' {
		return key{kind: keyEscape}, 1
	}
	return decodeKey(buffer)
}

// decodeControlX is readline's C-x prefix, a key and the one after it: C-x C-u is undo and
// C-x C-e edit-and-execute-command. Any other pair is skipped whole, as an unbound Meta key
// is.
func decodeControlX(buffer []byte) (key, int) {
	if len(buffer) < 2 {
		return key{kind: keyIncomplete}, 0
	}
	switch buffer[1] {
	case 0x15:
		return key{kind: keyUndo}, 2
	case 0x05:
		return key{kind: keyEditAndExecute}, 2
	case 0x18:
		return key{kind: keyExchangeMark}, 2
	}
	return key{kind: keyUnknown}, 2
}

// decodeEscapeSequence handles the CSI forms a terminal sends for the arrows
// and the navigation block.
func decodeEscapeSequence(buffer []byte) (key, int) {
	if len(buffer) < 2 {
		return key{kind: keyIncomplete}, 0
	}
	if buffer[1] != '[' && buffer[1] != 'O' {
		// A Meta key. readline's word bindings live here; bash reports them as
		// kill-word "\ed", backward-kill-word "\e\C-h" and "\e\C-?",
		// backward-word "\eb", forward-word "\ef".
		switch buffer[1] {
		case 'd':
			return key{kind: keyDeleteWordForward}, 2
		case 0x7f, 0x08:
			return key{kind: keyDeleteWord}, 2
		case 'b':
			return key{kind: keyWordLeft}, 2
		case 'f':
			return key{kind: keyWordRight}, 2
		case '.', '_':
			return key{kind: keyYankLastArg}, 2
		case 'y':
			return key{kind: keyYankPop}, 2
		case 'r':
			return key{kind: keyRevertLine}, 2
		case 'u', 'l', 'c':
			return key{kind: keyWordCase, value: rune(buffer[1])}, 2
		case ' ':
			return key{kind: keySetMark}, 2
		case 0x05:
			return key{kind: keyShellExpandLine}, 2
		case '\n':
			return key{kind: keyViEditingMode}, 2
		}
		// Anything else Meta is skipped whole rather than inserted, so an
		// unbound Alt key cannot leave its letter in the line.
		return key{kind: keyUnknown}, 2
	}
	if len(buffer) < 3 {
		return key{kind: keyIncomplete}, 0
	}
	switch buffer[2] {
	case 'A':
		return key{kind: keyUp}, 3
	case 'B':
		return key{kind: keyDown}, 3
	case 'C':
		return key{kind: keyRight}, 3
	case 'D':
		return key{kind: keyLeft}, 3
	case 'H':
		return key{kind: keyHome}, 3
	case 'F':
		return key{kind: keyEnd}, 3
	case 'Z':
		return key{kind: keyBackTab}, 3
	}
	if buffer[1] != '[' {
		return decodeParameterised(buffer)
	}
	// A control sequence is skipped whole when it is no key of the editor's, by the shape
	// ECMA-48 gives every one. Reading only digits put the rest of a report a terminal sends
	// unasked -- the mouse's, once a program turned it on and ended without turning it off --
	// into the line, `35;10;5M` from ESC[<35;10;5M, and a sequence cut short took the key after it.
	length, complete := controlSequenceLength(buffer)
	if !complete {
		return key{kind: keyIncomplete}, 0
	}
	if decoded, consumed := decodeParameterised(buffer); consumed == length {
		return decoded, consumed
	}
	return key{kind: keyUnknown}, length
}

// decodeParameterised is a key a terminal sends with parameters: digits and then a final
// byte, or a number, a modifier and a final byte; see decodeModifiedKey.
func decodeParameterised(buffer []byte) (key, int) {
	end := 2
	for end < len(buffer) && buffer[end] >= '0' && buffer[end] <= '9' {
		end++
	}
	if end >= len(buffer) {
		return key{kind: keyIncomplete}, 0
	}
	if buffer[end] == ';' {
		return decodeModifiedKey(buffer, end)
	}
	if buffer[end] != '~' {
		return key{kind: keyUnknown}, end + 1
	}
	switch string(buffer[2:end]) {
	case "1", "7":
		return key{kind: keyHome}, end + 1
	case "3":
		return key{kind: keyDelete}, end + 1
	case "4", "8":
		return key{kind: keyEnd}, end + 1
	case "5":
		return key{kind: keyHistoryPrefixBackward}, end + 1
	case "6":
		return key{kind: keyHistoryPrefixForward}, end + 1
	case "200":
		return key{kind: keyPasteStart}, end + 1
	case "201":
		return key{kind: keyPasteEnd}, end + 1
	}
	return key{kind: keyUnknown}, end + 1
}
