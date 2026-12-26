package applets

import (
	"math"
	"strings"
)

// ^V's block, vim's: the rectangle between where it began and the cursor, in columns of the screen, or to each
// line's end after a $. ^Q begins one too, vim's other key for it, since Windows Terminal takes ^V for its own
// paste. d x y c s D C r ~ u U and J act on it, I and A put what is typed on each of its lines, and what it
// takes goes back as a block: p puts it after the cursor's column, on lines made if there are not enough.
// A tab or a wide character the edge falls in is taken whole, where vim makes spaces of the tab.

const viBlockMode rune = 22

type viBlock struct {
	top, bottom, left, right int
	toEnd                    bool
}

// cellsOf is the first and the last column of the screen the character at p is drawn in.
func (e *viEditor) cellsOf(p viPos) (int, int) {
	column := 0
	for index, r := range e.lines[p.row] {
		_, width := viGlyph(r, column, e.tabstop)
		if index == p.col {
			return column, column + max(1, width) - 1
		}
		column += width
	}
	return column, column
}

func (e *viEditor) blockSelection() viBlock {
	start, cursor := e.visualStart, e.cursor()
	startFrom, startTo := e.cellsOf(start)
	cursorFrom, cursorTo := e.cellsOf(cursor)
	return viBlock{
		top: min(start.row, cursor.row), bottom: max(start.row, cursor.row),
		left: min(startFrom, cursorFrom), right: max(startTo, cursorTo), toEnd: e.want == math.MaxInt,
	}
}

// within is the characters of a line the block has, [from, to), and whether the line reaches it at all.
func (e *viEditor) within(block viBlock, row int) (int, int, bool) {
	column, from, line := 0, -1, e.lines[row]
	for index, r := range line {
		_, width := viGlyph(r, column, e.tabstop)
		if from < 0 && column+max(1, width) > block.left {
			from = index
		}
		if from >= 0 && !block.toEnd && column > block.right {
			return from, index, true
		}
		column += width
	}
	if from < 0 {
		return len(line), len(line), column == block.left
	}
	return from, len(line), true
}

// blockOperate does key to the block, and leaves visual mode.
func (e *viEditor) blockOperate(key rune) {
	block := e.blockSelection()
	e.endVisual()
	switch key {
	case 'y', 'Y':
		e.takeBlock("Yank", block)
		e.goToBlock(block)
	case 'D', 'C':
		block.toEnd = true
		fallthrough
	case 'd', 'x', 'X', 'c', 's':
		operation := "Delete"
		if key != 'd' && key != 'D' {
			operation = ""
		}
		e.takeBlock(operation, block)
		var rows []int
		for row := block.top; row <= block.bottom; row++ {
			from, to, reaches := e.within(block, row)
			if reaches {
				rows = append(rows, row)
			}
			if from < to {
				line := e.lines[row]
				e.replaceLines(row, row+1, [][]rune{append(append([]rune(nil), line[:from]...), line[to:]...)})
			}
		}
		e.goToBlock(block)
		if key == 'c' || key == 's' || key == 'C' {
			e.insertBlock(block, rows, false, false)
		}
	case 'I':
		var rows []int
		for row := block.top; row <= block.bottom; row++ {
			if _, _, reaches := e.within(block, row); reaches {
				rows = append(rows, row)
			}
		}
		block.toEnd = false
		e.insertBlock(block, rows, false, true)
	case 'A':
		var rows []int
		for row := block.top; row <= block.bottom; row++ {
			rows = append(rows, row)
		}
		e.insertBlock(block, rows, true, true)
	}
}

// goToBlock puts the cursor at the block's first corner, as far as its line goes.
func (e *viEditor) goToBlock(block viBlock) {
	e.row = block.top
	e.col, _, _ = e.within(viBlock{left: block.left, right: block.left}, block.top)
	e.clampColumn()
}

// takeBlock puts the block in the register the command named.
func (e *viEditor) takeBlock(operation string, block viBlock) {
	var pieces []string
	width := 0
	for row := block.top; row <= block.bottom; row++ {
		from, to, _ := e.within(block, row)
		pieces = append(pieces, string(e.lines[row][from:to]))
		width = max(width, e.widthOf(e.lines[row][from:to]))
	}
	e.appending = false
	index := e.register
	e.store(operation, []rune(strings.Join(pieces, "\n")), false)
	for _, register := range []int{index, viDefaultRegister} {
		e.registers[register].block, e.registers[register].width = true, width
	}
}

func (e *viEditor) widthOf(text []rune) int {
	column := 0
	for _, r := range text {
		_, width := viGlyph(r, column, e.tabstop)
		column += width
	}
	return column
}

// viBlockInsert is what is typed on a block's first line, to be put on its others at the Escape.
type viBlockInsert struct {
	rows         []int
	column, left int
	after, toEnd bool
	// back is that the cursor goes back to the block's first corner, as it does for I and A.
	back  bool
	start viPos
}

// insertBlock begins an insert that the lines rows share: at the block's left edge, or with after at its
// right, a line that is too short padded to it, or at each line's end when the block goes there.
func (e *viEditor) insertBlock(block viBlock, rows []int, after, back bool) {
	if len(rows) == 0 {
		e.beep()
		return
	}
	column := block.left
	if after {
		column = block.right + 1
	}
	insert := &viBlockInsert{rows: rows[1:], column: column, left: block.left, after: after, toEnd: after && block.toEnd, back: back}
	e.row = rows[0]
	e.col = e.blockColumn(insert, rows[0])
	insert.start = e.cursor()
	e.enterInsert(viInsert)
	e.block = insert
}

// blockColumn is where in a line the insert goes, the line padded to it when it is to reach further.
func (e *viEditor) blockColumn(insert *viBlockInsert, row int) int {
	if insert.toEnd {
		return len(e.lines[row])
	}
	column := 0
	for index, r := range e.lines[row] {
		if column >= insert.column {
			return index
		}
		_, width := viGlyph(r, column, e.tabstop)
		column += width
	}
	if insert.after && column < insert.column {
		e.replaceLines(row, row+1, [][]rune{append(append([]rune(nil), e.lines[row]...), []rune(strings.Repeat(" ", insert.column-column))...)})
	}
	return len(e.lines[row])
}

// endBlockInsert is the Escape: what was typed goes on the other lines, unless it went onto another line.
func (e *viEditor) endBlockInsert() {
	insert := e.block
	e.block = nil
	if e.row != insert.start.row || e.col <= insert.start.col {
		return
	}
	typed := append([]rune(nil), e.line()[insert.start.col:e.col]...)
	for _, row := range insert.rows {
		if row >= len(e.lines) {
			break
		}
		at := e.blockColumn(insert, row)
		line := e.lines[row]
		e.replaceLines(row, row+1, [][]rune{append(append(append([]rune(nil), line[:at]...), typed...), line[at:]...)})
	}
	// After I and A the cursor goes to the block's first corner; the Escape then steps back once.
	if insert.back {
		e.col, _, _ = e.within(viBlock{left: insert.left, right: insert.left}, e.row)
		e.col++
	}
}

// putBlock is p and P of a block: a piece to a line, at the column after the cursor's or at it.
func (e *viEditor) putBlock(key rune, register viRegister, times int) {
	from, to := e.cellsOf(e.cursor())
	column := from
	if key == 'p' && len(e.line()) > 0 {
		column = to + 1
	}
	at := viBlockInsert{column: column, after: true}
	top, col := e.row, 0
	for index, piece := range strings.Split(string(register.text), "\n") {
		row := top + index
		if row == len(e.lines) {
			e.replaceLines(row, row, [][]rune{{}})
		}
		text := []rune(piece)
		padding := strings.Repeat(" ", register.width-e.widthOf(text))
		where := e.blockColumn(&at, row)
		if index == 0 {
			col = where
		}
		line := e.lines[row]
		put := []rune(strings.Repeat(piece+padding, times))
		if where == len(line) {
			put = put[:len(put)-len(padding)]
		}
		e.replaceLines(row, row+1, [][]rune{append(append(append([]rune(nil), line[:where]...), put...), line[where:]...)})
	}
	e.row, e.col = top, col
}
