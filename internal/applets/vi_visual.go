package applets

import (
	"math"
	"strings"
	"unicode"
)

// Visual mode, vim's, busybox having none: v selects characters, V lines and ^V a block
// (vi_block.go), from where it was typed to the cursor, which any motion moves; o goes to the
// other end, and gv selects again what was selected last. d x y c s > < ~ u U J and r act on what
// is selected, X D Y C S and R on its lines, p puts a register in its place, and : begins
// `:'<,'>`, the marks '< and '> left where it began and ended. Escape, or v again, leaves it. The
// selection is drawn in reverse, and the status line says `-- VISUAL --`.

// visualKey is a key while a selection is made, and reports whether it was one of visual mode's
// own; a motion is not, and moves the cursor as ever.
func (e *viEditor) visualKey(key rune) bool {
	switch key {
	case viEscape, 3:
		e.endVisual()
	case 'v', 'V', viBlockMode, 17:
		if key == 17 {
			key = viBlockMode
		}
		if e.visual == key {
			e.endVisual()
		} else {
			e.visual = key
		}
	case 'o':
		at := e.cursor()
		e.setCursor(e.visualStart)
		e.visualStart = at
	case 'r', 'i', 'a':
		e.pending = key
	case ':':
		e.endVisual()
		e.mode, e.command = viCommandLine, []rune(":'<,'>")
	case 'O':
		// A block's other corner on the same line; for the rest it is o.
		if at := e.cursor(); e.visual == viBlockMode {
			e.col, e.visualStart.col = e.visualStart.col, at.col
		} else {
			e.setCursor(e.visualStart)
			e.visualStart = at
		}
	case 'I', 'A':
		if e.visual == viBlockMode {
			e.blockOperate(key)
			return true
		}
		// At the start of the first line selected, or after the last character, vim's.
		p, q, _ := e.selection()
		e.endVisual()
		if e.setCursor(viPos{p.row, 0}); key == 'A' {
			e.setCursor(viPos{q.row, min(q.col+1, len(e.lines[q.row]))})
		}
		e.enterInsert(viInsert)
	case 'p', 'P':
		e.putOverSelection(key)
	case 'd', 'x', 'X', 'D', 'y', 'Y', 'c', 's', 'C', 'S', 'R', '>', '<', '~', 'J', 'u', 'U':
		e.visualOperate(key)
	default:
		return false
	}
	return true
}

// selectAgain is gv.
func (e *viEditor) selectAgain() {
	from, to := e.visualMarks[0], e.visualMarks[1]
	if e.lastVisual == 0 || !from.set || from.pos.row >= len(e.lines) || to.pos.row >= len(e.lines) {
		e.beep()
		return
	}
	e.visual, e.visualStart = e.lastVisual, from.pos
	e.setCursor(to.pos)
}

// selection is what is selected: its first and last place, and whether it is lines. After $ it
// takes the newline at the end of its last line, as vim's does.
func (e *viEditor) selection() (viPos, viPos, bool) {
	p, q := orderPositions(e.visualStart, e.cursor())
	if e.want == math.MaxInt && q == e.cursor() {
		q.col = len(e.lines[q.row])
	}
	return p, q, e.visual == 'V'
}

// visualOperate does key to the selection, and leaves visual mode.
func (e *viEditor) visualOperate(key rune) {
	if e.visual == viBlockMode && strings.ContainsRune("dxXycsDYC", key) {
		e.blockOperate(key)
		return
	}
	if e.visual == viBlockMode && (key == '<' || key == '>') {
		e.endVisual()
		e.say(true, "'%c' of a block is not implemented", key)
		return
	}
	p, q, linewise := e.selection()
	change := map[rune]func(rune) rune{'u': unicode.ToLower, 'U': unicode.ToUpper, '~': func(r rune) rune {
		if unicode.IsUpper(r) {
			return unicode.ToLower(r)
		}
		return unicode.ToUpper(r)
	}}[key]
	if change != nil {
		e.mapSelection(change)
		return
	}
	e.endVisual()
	if strings.ContainsRune("XDYCSR", key) {
		linewise = true
	}
	switch key {
	case 'J':
		e.row, e.count = p.row, max(2, q.row-p.row+1)
		e.join()
	default:
		switch e.op = key; key {
		case 'x', 'X', 'D':
			e.op = 'd'
		case 'Y':
			e.op = 'y'
		case 's', 'C', 'S', 'R':
			e.op = 'c'
		}
		e.applyOperator(p, q, linewise)
	}
}

// replaceSelection is r in visual mode: every character selected becomes key.
func (e *viEditor) replaceSelection(key rune) {
	if key == viEscape || key == 3 {
		e.endVisual()
		return
	}
	e.mapSelection(func(rune) rune { return key })
}

// mapSelection changes each character selected by change, and leaves visual mode.
func (e *viEditor) mapSelection(change func(rune) rune) {
	p, q, linewise := e.selection()
	block, blockwise := viBlock{}, e.visual == viBlockMode
	if blockwise {
		block = e.blockSelection()
	}
	e.endVisual()
	for row := p.row; row <= q.row; row++ {
		line := append([]rune(nil), e.lines[row]...)
		from, to := 0, len(line)
		if !linewise && row == p.row {
			from = p.col
		}
		if !linewise && row == q.row {
			to = min(q.col+1, len(line))
		}
		if blockwise {
			from, to, _ = e.within(block, row)
		}
		for index := from; index < to; index++ {
			line[index] = change(line[index])
		}
		e.replaceLines(row, row+1, [][]rune{line})
	}
	e.setCursor(p)
	if blockwise {
		e.goToBlock(block)
	}
}

// putOverSelection is p in visual mode: what a register holds takes the place of the selection, which goes
// in the unnamed one, or with P goes nowhere.
func (e *viEditor) putOverSelection(key rune) {
	register, times, unnamed := e.registers[e.register], e.times(), e.registers[viDefaultRegister]
	if len(register.text) == 0 {
		e.endVisual()
		e.say(true, "Nothing in register %c", registerName(e.register))
		return
	}
	p, q, linewise := e.selection()
	blockwise := e.visual == viBlockMode
	atEnd := q.col >= len(e.lines[q.row])-1
	lastLine := q.row == len(e.lines)-1
	e.register, e.appending = viDefaultRegister, false
	if blockwise {
		block := e.blockSelection()
		_, to, _ := e.within(block, block.top)
		p, atEnd = viPos{block.top, 0}, to == len(e.lines[block.top])
		p.col, _, _ = e.within(block, block.top)
		e.blockOperate('d')
	} else {
		e.endVisual()
		e.op, e.quiet = 'd', true
		e.applyOperator(p, q, linewise)
	}
	if text := string(register.text); blockwise && !register.block && !register.linewise && !strings.Contains(text, "\n") {
		// Text of one line goes on each line of the block.
		lines := min(q.row, len(e.lines)-1) - p.row
		register = viRegister{text: []rune(text + strings.Repeat("\n"+text, lines)), block: true, width: e.widthOf(register.text)}
	}
	taken := e.registers[viDefaultRegister]
	if key == 'P' {
		taken = unnamed
	}
	e.registers[viDefaultRegister], e.count = register, times
	put := 'P'
	switch {
	case linewise && !register.linewise:
		// Text in the place of lines is a line of its own.
		e.registers[viDefaultRegister] = viRegister{text: append([]rune(strings.Repeat(string(register.text), times)), '\n'), linewise: true}
		e.count = 1
		if lastLine {
			put = 'p'
		}
	case linewise:
		if lastLine {
			put = 'p'
		}
	case blockwise && register.linewise:
		// Lines in the place of a block go below it.
		e.row, put = min(q.row, len(e.lines)-1), 'p'
	case register.linewise:
		// Lines in the place of text part the line in two.
		line := e.lines[p.row]
		at := min(p.col, len(line))
		e.replaceLines(p.row, p.row+1, [][]rune{append([]rune(nil), line[:at]...), append([]rune(nil), line[at:]...)})
		e.row, put = p.row, 'p'
	case atEnd && p.col > 0:
		e.col, put = len(e.line())-1, 'p'
	}
	emptied := linewise && len(e.lines) == 1 && len(e.lines[0]) == 0 && lastLine
	e.put(put)
	if emptied {
		e.replaceLines(0, 1, nil)
		e.row = max(0, e.row-1)
	}
	e.registers[viDefaultRegister] = taken
	e.message = ""
}

// endVisual leaves visual mode, marking where the selection began and ended for '< and '>.
func (e *viEditor) endVisual() {
	if e.visual == 0 {
		return
	}
	p, q := orderPositions(e.visualStart, e.cursor())
	e.visualMarks = [2]viMark{{pos: p, set: true}, {pos: q, set: true}}
	e.visual, e.lastVisual = 0, e.visual
}

// selected says whether the character at col of line row is in the selection being made.
func (e *viEditor) selected(row, col int) bool {
	if e.visual == 0 {
		return false
	}
	p, q, linewise := e.selection()
	switch {
	case row < p.row || row > q.row:
		return false
	case linewise:
		return true
	case row == p.row && col < p.col, row == q.row && col > q.col:
		return false
	}
	return true
}
