package main

import "time"

// vi editing mode, `set -o vi`, as busybox's editor has it (libbb/lineedit.c,
// FEATURE_EDITING_VI, which busybox-w32 builds in).
//
// A line starts in insert mode, where the keys are the ones the editor always had. Escape
// goes to command mode, and the cursor one place back, as vi leaves it. There the keys are
// busybox's:
//
//	i I a A          insert: here, at the start, after the cursor, at the end
//	x X              delete the character under the cursor, before it
//	w W e E b B      word motions, busybox's: w and e stop at punctuation, W and E at blanks
//	0 $ h l space    start, end, left, right; Backspace goes left too
//	j k              the next and the previous history line, which start at their beginning
//	D C              delete to the end, and C goes on to insert
//	d c + motion     delete over w W e E b B, a space, or to the end with $; dd and cc
//	                 the whole line; c goes on to insert
//	p P              put back what the last deletion took, after the cursor or before it
//	r                replace the character under the cursor with the next one typed
//
// The rest of readline's vi mode, which bash's users have at a prompt and busybox's have not, is
// here too: a count before a command or its motion, u and U, . for the last change again, f F t T
// with ; and , the motions ^ % and |, y with a motion and Y, s and S, ~, and / with n and N over
// the history. See lineedit_vi_change.go and lineedit_vi_motion.go.
//
// Enter, ^C, ^D, ^L, ^U, ^W, ^N, ^P, Delete and the arrows, Home and End, Ctrl with Left and
// Right, and Page Up and Down do in command mode what they do in insert mode. Any other key
// does nothing there, so a letter never lands in the line by accident; a line starts in insert
// mode again, and with nothing to put.
//
// The keys arrive from a terminal that sends Escape at the start of its sequences, which
// busybox-w32, reading the console's key events, never sees. So an Escape is the start of one
// only with `[` or `O` straight after it, and one that nothing follows within 50 ms is the key
// on its own, as busybox's read_key waits on a terminal; Alt with a letter, which is Escape and
// the letter, is the two keys here.

// viState is the editor's vi mode: whether it is on, whether the line is in command mode,
// an operator waiting for the key it applies to, and what the last deletion took.
type viState struct {
	on, command bool
	pending     rune
	deleted     []rune
	// count is the number typed so far, and operatorCount the one before the operator. seeking is
	// the f, F, t or T waiting for its character, and find the last one that had it.
	count, operatorCount int
	seeking              rune
	find                 viFind
	// through is whether the last motion takes the character it ends on, as e and f do.
	through bool
	viChange
	viSought
}

// escapeWait is how long a lone Escape waits for the rest of an escape sequence before it is a
// key of its own: busybox's read_key waits 50 ms.
const escapeWait = 50 * time.Millisecond

// viHandle handles k when the editor is in vi mode, and reports whether it did; a key it leaves
// is the ordinary bindings'.
func (e *lineEditor) viHandle(k key) bool {
	v := &e.vi
	if v.seeking != 0 || v.pending != 0 {
		e.viOperand(k)
		return true
	}
	if k.kind == keyEscape {
		if !v.command {
			e.viEndInsert()
		}
		v.count = 0
		return true
	}
	// A history line starts at its beginning in vi mode, in either mode, as busybox draws it.
	if k.kind == keyUp || k.kind == keyDown {
		direction := 1
		if k.kind == keyDown {
			direction = -1
		}
		for range max(v.takeCount(), 1) {
			before := e.recall
			e.recallHistory(direction)
			if e.recall != before {
				e.buffer.moveHome()
			}
		}
		return true
	}
	if !v.command {
		return false
	}
	switch k.kind {
	case keyEnter, keyInterrupt, keyEndOfInput, keyCtrlZ, keyPaste, keyLeft, keyRight, keyHome, keyEnd, keyDelete,
		keyWordLeft, keyWordRight, keyClearLine, keyDeleteWord, keyClearScreen,
		keyHistoryPrefixBackward, keyHistoryPrefixForward, keyReverseSearch:
		return false
	case keyBackspace:
		e.viMove('h', v.takeCount(), true)
	case keyRune:
		if k.value >= '1' && k.value <= '9' || k.value == '0' && v.count > 0 {
			v.count = min(v.count*10+int(k.value-'0'), viMostTimes)
			return true
		}
		e.viCommand(k.value)
	}
	return true
}

// viCommand is a key typed in command mode.
func (e *lineEditor) viCommand(command rune) {
	v, b := &e.vi, e.buffer
	count := v.takeCount()
	times := max(count, 1)
	switch command {
	case 'i':
		e.viInsert()
	case 'I':
		b.moveHome()
		e.viInsert()
	case 'a':
		b.moveRight()
		e.viInsert()
	case 'A':
		b.moveEnd()
		e.viInsert()
	case 'x':
		e.viDelete(b.cursor, b.cursor+times)
	case 'X':
		e.viDelete(max(b.cursor-times, 0), b.cursor)
	case 's':
		e.viDelete(b.cursor, b.cursor+times)
		e.viInsert()
	case 'S':
		e.viDelete(0, len(b.runes))
		e.viInsert()
	case 'f', 'F', 't', 'T':
		v.seeking, v.count = command, count
	case 'j':
		v.count = count
		e.viHandle(key{kind: keyDown})
	case 'k':
		v.count = count
		e.viHandle(key{kind: keyUp})
	case 'C', 'D':
		e.viDelete(b.cursor, len(b.runes))
		if command == 'C' {
			e.viInsert()
		}
	case 'Y':
		v.deleted = append([]rune(nil), b.runes[b.cursor:]...)
	case 'c', 'd', 'r', 'y':
		v.pending, v.operatorCount = command, count
		// c leaves command mode before its motion is typed, as busybox's does, so a motion it
		// does not take still leaves the line in insert mode.
		if command == 'c' {
			e.viInsert()
		}
	case 'p':
		b.moveRight()
		e.viPut(times)
	case 'P':
		e.viPut(times)
	case '~':
		for ; times > 0 && b.cursor < len(b.runes); times-- {
			b.runes[b.cursor] = toggledCase(b.runes[b.cursor])
			b.cursor++
		}
	case 'u':
		for ; times > 0 && e.undo.undo(b); times-- {
		}
	case 'U':
		e.undo.revert(b)
	case '.':
		v.again(count)
	case '/':
		e.beginHistorySearch()
	case 'n', 'N':
		e.viSearchAgain(command == 'N')
	default:
		e.viMove(command, count, true)
	}
}

// viOperand is the key after d, c, y or r, or after f, F, t or T, which may themselves be the
// motion of one of them.
func (e *lineEditor) viOperand(k key) {
	v, b := &e.vi, e.buffer
	if v.seeking != 0 {
		find := viFind{motion: v.seeking, target: k.value}
		v.seeking = 0
		start, count := b.cursor, v.takeCount()
		if k.kind != keyRune {
			v.pending = 0
			return
		}
		v.find = find
		if e.viFindTo(find, max(count, 1)*max(v.operatorCount, 1)) && v.pending != 0 {
			e.viOperate(start)
		}
		v.pending, v.operatorCount = 0, 0
		return
	}
	operator := v.pending
	if k.kind == keyRune && operator != 'r' {
		switch motion := k.value; {
		case motion >= '1' && motion <= '9' || motion == '0' && v.count > 0:
			v.count = min(v.count*10+int(motion-'0'), viMostTimes)
			return
		case motion == 'f' || motion == 'F' || motion == 't' || motion == 'T':
			v.seeking = motion
			return
		}
	}
	count := max(v.takeCount(), 1) * max(v.operatorCount, 1)
	v.pending, v.operatorCount = 0, 0
	if k.kind == keyBackspace && operator != 'r' {
		k = key{kind: keyRune, value: 'h'}
	}
	if k.kind != keyRune {
		return
	}
	if operator == 'r' {
		if k.value >= ' ' && b.cursor+count <= len(b.runes) {
			for at := range count {
				b.runes[b.cursor+at] = k.value
			}
			b.cursor += count - 1
		}
		return
	}
	v.pending = operator
	if start := b.cursor; k.value == operator && operator == 'y' {
		v.deleted = append([]rune(nil), b.runes...)
	} else if k.value == operator {
		e.viDelete(0, len(b.runes))
	} else if e.viMove(k.value, count, operator != 'c') {
		// dw takes the blanks after the word with it; cw leaves them, as vi's does.
		e.viOperate(start)
	}
	v.pending = 0
}
