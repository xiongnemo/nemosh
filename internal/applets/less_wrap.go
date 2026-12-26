package applets

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"
)

// A line longer than the screen is wide goes on in the next row, as every less has it, and with -S is
// cut at the edge. So what is at the top of the screen is a line and a row of it, and a screenful is
// counted in rows. Every line was cut, -S or not, and the rest of one could not be seen at all.
//
// The arrows left and right move the text sideways by half a screen, its lines cut while it is moved.

// lessRow is where a row of a line begins: the byte, how many characters of what a search reads are
// before it, and the colour in force there under -R.
type lessRow struct {
	at    int
	runes int
	style tcell.Style
}

// lessRows is a line's rows for a width, kept while the line is on or near the screen: finding them
// walks the whole of it, and one line may be a file of megabytes.
type lessRows struct {
	length, width int
	rows          []lessRow
}

// chopping is whether lines are cut rather than folded.
func (p *lessPager) chopping() bool { return p.settings.chop || p.shift > 0 }

// rowsOf is the rows of the line at index.
func (p *lessPager) rowsOf(index int) []lessRow {
	line := p.lines[index]
	width := p.width - p.numberWidth()
	if p.chopping() || width < 1 {
		return []lessRow{{}}
	}
	if known, ok := p.wrapped[index]; ok && known.length == len(line) && known.width == width {
		return known.rows
	}
	rows := lessFold(line, width, p.settings.raw)
	if p.wrapped == nil || len(p.wrapped) > 1024 {
		p.wrapped = map[int]lessRows{}
	}
	p.wrapped[index] = lessRows{length: len(line), width: width, rows: rows}
	return rows
}

// numberWidth is the columns -N's number takes before a line, blank before the rows it goes on in.
func (p *lessPager) numberWidth() int {
	if p.settings.numbers {
		return 8
	}
	return 0
}

// lessFold is a line's rows of width columns.
func lessFold(line string, width int, raw bool) []lessRow {
	rows := []lessRow{{}}
	// No character takes less than a byte, so a line this short needs no walk.
	if len(line) <= width && !hasTabOrControl(line) {
		return rows
	}
	column, runes, state, style := 0, 0, -1, tcell.StyleDefault
	for at := 0; at < len(line); {
		if length, params := lessSGRAt(line[at:]); raw && length > 0 {
			style, state = lessSGR(style, params), -1
			at += length
			continue
		}
		cluster, _, boundaries, next := uniseg.StepString(line[at:], state)
		state = next
		cells := lessCells(cluster, boundaries, column)
		if column > 0 && column+cells > width {
			rows = append(rows, lessRow{at: at, runes: runes, style: style})
			column = 0
			cells = lessCells(cluster, boundaries, column)
		}
		column += cells
		runes += len([]rune(cluster))
		at += len(cluster)
	}
	return rows
}

func hasTabOrControl(line string) bool {
	for index := range len(line) {
		if line[index] < 0x20 {
			return true
		}
	}
	return false
}

// lessCells is how many columns a character takes at column: a tab up to the next stop of eight, a
// control one, and any other what its cluster is wide.
func lessCells(cluster string, boundaries, column int) int {
	switch first := cluster[0]; {
	case first == '\t':
		return 8 - column%8
	case first < 0x20 || first == 0x7f:
		return 1
	}
	return max(boundaries>>uniseg.ShiftWidth, 1)
}

// down moves the view by count rows, up when count is negative. It goes past the end, which clampTop
// takes back.
func (p *lessPager) down(count int) {
	for ; count > 0 && p.top < len(p.lines); count-- {
		if p.sub++; p.sub >= len(p.rowsOf(p.top)) {
			p.top, p.sub = p.top+1, 0
		}
	}
	for ; count < 0; count++ {
		if p.sub > 0 {
			p.sub--
			continue
		}
		if p.top == 0 {
			return
		}
		p.top--
		if p.top < len(p.lines) {
			p.sub = len(p.rowsOf(p.top)) - 1
		}
	}
}

// goTo puts the beginning of a line at the top.
func (p *lessPager) goTo(line int) { p.top, p.sub = line, 0 }

// lastTop is the line and row that put the end of the text on the last row of the screen.
func (p *lessPager) lastTop() (int, int) {
	left := p.textRows()
	for line := len(p.lines) - 1; line >= 0; line-- {
		rows := len(p.rowsOf(line))
		if rows >= left {
			return line, rows - left
		}
		left -= rows
	}
	return 0, 0
}

// rowsBefore counts the rows of a text up to limit, for -F to ask whether it fits.
func (p *lessPager) rowsUpTo(limit int) int {
	rows := 0
	for line := 0; line < len(p.lines) && rows <= limit; line++ {
		rows += len(p.rowsOf(line))
	}
	return rows
}

// sideways moves the text by columns, no further left than it began.
func (p *lessPager) sideways(columns int) {
	p.shift = max(p.shift+columns, 0)
	p.sub = 0
}

// toggle is `-` and a letter: the option that letter is, the other way from what it was.
func (p *lessPager) toggle(letter rune) {
	said := func(on bool, yes, no string) {
		p.message = no
		if on {
			p.message = yes
		}
	}
	switch letter {
	case 'S':
		p.settings.chop, p.sub = !p.settings.chop, 0
		said(p.settings.chop, "Chop long lines", "Fold long lines")
	case 'N':
		p.settings.numbers, p.sub = !p.settings.numbers, 0
		said(p.settings.numbers, "Constantly display line numbers", "Don't use line numbers")
	case 'I', 'i':
		p.settings.ignoreCase = !p.settings.ignoreCase
		said(p.settings.ignoreCase, "Ignore case in searches", "Case is significant in searches")
	case '~':
		p.settings.noTildes = !p.settings.noTildes
		said(!p.settings.noTildes, "Show tildes after end of file", "Don't show tildes after end of file")
	default:
		p.message = "There is no " + string(letter) + " option to change here"
	}
}
