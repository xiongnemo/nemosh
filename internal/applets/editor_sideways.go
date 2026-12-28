package applets

import (
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rivo/uniseg"
)

// A line too long for the window, in nano.
//
// nano moves the line the cursor is on and no other, a page at a time, and marks with `<` and
// `>` where a line goes on out of sight; leaving the line puts it back at its start. tview's
// text area scrolls every line together, as micro does, and under nano's name that looked like
// lost text: some lines pasted, the last of them long, left the short ones blank and the long
// ones showing their middles, reported 2026-12-28. So the area is drawn with no scroll, and
// the cursor's line, when it needs one, drawn again over it where nano would start it.

// lineStart is the first column shown of the line the cursor is on: get_page_start in GNU
// nano's winio.c, whose pages overlap so that the cursor is never at an edge.
func lineStart(column, width int) int {
	switch {
	case column == 0 || column+2 < width:
		return 0
	case width > 8:
		return column - 6 - (column-6)%(width-8)
	}
	return column - max(width-2, 0)
}

// drawByLine draws the text with each line at its start but the cursor's, and the marks. The
// widget draws all of its lines from one column, so where the cursor's is another it draws
// twice: from there first, for that row to be taken from, and then from the start.
func (a *highlightedArea) drawByLine(screen tcell.Screen) {
	first, _ := a.GetOffset()
	x, y, width, height := a.GetInnerRect()
	line, column := a.cursorPlace()
	current, start := line-first, 0
	if current >= 0 && current < height {
		start = lineStart(column, width)
	}
	var moved []drawnCell
	if start > 0 {
		a.SetOffset(first, start)
		a.TextArea.Draw(screen)
		moved = takeRow(screen, x, y+current, width)
	}
	a.SetOffset(first, 0)
	a.TextArea.Draw(screen)
	a.colour(screen, 0, 0, height)
	if start > 0 {
		for _, cell := range moved {
			screen.Put(cell.x, y+current, cell.text, cell.style)
		}
		a.colour(screen, start, current, current+1)
		if a.HasFocus() {
			screen.ShowCursor(x+column-start, y+current)
		}
	}
	for row := 0; row < height && first+row < len(a.lines); row++ {
		from := 0
		if row == current {
			from = start
		}
		a.markCut(screen, a.lines[first+row], from, x, y+row, width)
	}
}

// drawnCell is what a screen holds in one place, a wide character in the first of its two.
type drawnCell struct {
	x     int
	text  string
	style tcell.Style
}

func takeRow(screen tcell.Screen, x, y, width int) []drawnCell {
	cells := make([]drawnCell, 0, width)
	for column := x; column < x+width; {
		text, style, wide := screen.Get(column, y)
		cells = append(cells, drawnCell{x: column, text: text, style: style})
		column += max(wide, 1)
	}
	return cells
}

// markCut puts nano's marks on a line shown from a column on: `<` in the first cell if it
// began before that, `>` in the last if it goes on after. Half of a wide character cannot be
// drawn, so one that a mark takes a cell of goes whole.
func (a *highlightedArea) markCut(screen tcell.Screen, line string, from, x, y, width int) {
	plain := a.GetTextStyle()
	if from > 0 {
		if _, _, cells := screen.Get(x, y); cells > 1 {
			screen.Put(x+1, y, " ", plain)
		}
		screen.Put(x, y, "<", plain.Reverse(true))
	}
	if widerThan(line, from+width) {
		if _, _, cells := screen.Get(x+width-2, y); cells > 1 {
			screen.Put(x+width-2, y, " ", plain)
		}
		screen.Put(x+width-1, y, ">", plain.Reverse(true))
	}
}

// widerThan reports whether a line takes more columns than there are.
func widerThan(line string, columns int) bool {
	// Nothing is wider than its bytes but a tab, so most lines are not walked.
	if len(line) <= columns && !strings.Contains(line, "\t") {
		return false
	}
	state, width := -1, 0
	for line != "" && width <= columns {
		cluster, rest, boundaries, next := uniseg.StepString(line, state)
		width += clusterCells(cluster, boundaries)
		line, state = rest, next
	}
	return width > columns
}

// clusterCells is the width tview draws a cluster in; see the file comment of
// highlight_render.go.
func clusterCells(cluster string, boundaries int) int {
	if cluster == "\t" {
		return tview.TabSize
	}
	return boundaries >> uniseg.ShiftWidth
}

// cursorPlace is the cursor's line and column. tview gives a selection's two ends and not
// which of them the cursor is at: it is the one that is not where the selection began, which
// is where the cursor was in the last frame with nothing selected.
func (a *highlightedArea) cursorPlace() (line, column int) {
	fromLine, fromColumn, toLine, toColumn := a.GetCursor()
	from, to := [2]int{fromLine, fromColumn}, [2]int{toLine, toColumn}
	if from == to {
		a.anchor = to
	} else if to == a.anchor {
		return fromLine, fromColumn
	}
	return toLine, toColumn
}
