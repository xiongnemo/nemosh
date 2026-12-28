package applets

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rivo/uniseg"
)

// Drawing the highlighting, which tview's TextArea has no API for.
//
// The widget has one `SetTextStyle` for all of its text and writes every cell with it,
// so the only seam is *after* Draw: let the widget lay the text out -- wrapping,
// scrolling, cursor, selection, all of it -- and then re-colour the cells. The
// feasibility of that was measured before any of this was written; see
// highlight_feasibility_test.go, which also holds the negative control.
//
// Two facts make it work, and both are load-bearing:
//
//   - **Wrapping is off**, so one screen row is one buffer line and the mapping is
//     `line = rowOffset + row`. With wrapping on, a screen row is a *display* row and
//     tview's line-start table is unexported -- there is no mapping at all. That is why
//     the editor turns wrapping off rather than it being a preference.
//   - **The advance is uniseg's**, the same package and the same rule tview uses:
//     cluster width from `boundaries >> uniseg.ShiftWidth`, except a tab, which is a
//     flat `tview.TabSize` rather than an alignment to the next stop. Matching it
//     exactly is what stops the colours drifting from the characters -- and uniseg is
//     already linked, because tview uses it, so this costs a line in go.mod and no
//     bytes.

// highlightedArea is a TextArea that colours itself.
type highlightedArea struct {
	*tview.TextArea
	syntax *highlightSyntax
	// lines and spans are the lexed buffer. Recomputed when the text changes and not
	// when it scrolls, because scrolling cannot change what a line means.
	//
	// lines is kept even with no syntax, because the gutter counts them and a file
	// whose name matches no language still has line numbers.
	lines []string
	spans [][]highlightSpan
	// stale says the text changed since it was lexed. A change marks it and the next frame
	// lexes it, so the keys of a paste, which are handled between two frames, are lexed once
	// together rather than once each: the whole buffer for every character was what made a
	// paste take time by the square of its length. lexes counts the passes, for the test of it.
	stale bool
	lexes int
	// numbers and outer belong to the gutter; see editor_gutter.go. outer is the rect
	// the layout gave this widget, which is wider than the one the text area gets.
	numbers bool
	outer   [4]int
	// lineScrolls is nano's way with a long line, which moves alone, and anchor where the cursor
	// was when a selection began; see editor_sideways.go.
	lineScrolls bool
	anchor      [2]int
}

func newHighlightedArea(syntax *highlightSyntax) *highlightedArea {
	area := &highlightedArea{TextArea: tview.NewTextArea(), syntax: syntax}
	// Required, not chosen: see the file comment. It is also what micro does, and what
	// a reader of code generally wants -- a wrapped line of code is harder to read
	// than a scrolled one.
	area.SetWrap(false)
	return area
}

// relex re-reads the buffer: when it is opened, and in the first frame after the text changes.
//
// The lines are counted whichever way that goes: a file with no syntax still needs them
// for the gutter, and only the span pass depends on there being a language.
func (a *highlightedArea) relex() {
	a.stale = false
	a.lexes++
	a.lines = editorLines(a.GetText())
	if a.syntax == nil {
		return
	}
	a.spans = highlightBuffer(a.syntax, a.lines)
}

// relexIfStale is relex for a frame: only when the text has changed since the last one.
// Called from SetRect as well as Draw, because the gutter's width is the line count and the
// layout asks for it before it draws.
func (a *highlightedArea) relexIfStale() {
	if a.stale {
		a.relex()
	}
}

// The widget's own handlers, asked for through a variable. Promoted, or called by name, Go's compiler
// writes the whole of each into the caller, 12 KB for the keys' alone, once for the area and once
// for a pointer to it.
var (
	textAreaKeys  = (*tview.TextArea).InputHandler
	textAreaMouse = (*tview.TextArea).MouseHandler
	textAreaPaste = (*tview.TextArea).PasteHandler
)

func (a *highlightedArea) InputHandler() func(*tcell.EventKey, func(tview.Primitive)) {
	return textAreaKeys(a.TextArea)
}

func (a *highlightedArea) MouseHandler() func(tview.MouseAction, *tcell.EventMouse, func(tview.Primitive)) (bool, tview.Primitive) {
	return textAreaMouse(a.TextArea)
}

func (a *highlightedArea) PasteHandler() func(string, func(tview.Primitive)) {
	return textAreaPaste(a.TextArea)
}

// Draw lays the text out through the widget, then draws the gutter and re-colours what
// the widget drew.
//
// The gutter goes after TextArea.Draw for the scroll offset, and the colours after both
// because they read cells back off the screen.
func (a *highlightedArea) Draw(screen tcell.Screen) {
	a.relexIfStale()
	if a.lineScrolls {
		a.drawByLine(screen)
		a.drawGutter(screen)
		return
	}
	a.TextArea.Draw(screen)
	a.drawGutter(screen)
	_, _, _, height := a.GetInnerRect()
	_, columnOffset := a.GetOffset()
	a.colour(screen, columnOffset, 0, height)
}

// colour re-colours the rows from one to before another, drawn from a column of their lines on.
func (a *highlightedArea) colour(screen tcell.Screen, columnOffset, from, to int) {
	if a.syntax == nil || len(a.spans) == 0 {
		return
	}
	x, y, width, _ := a.GetInnerRect()
	rowOffset, _ := a.GetOffset()
	plain := a.GetTextStyle()
	for row := from; row < to; row++ {
		index := rowOffset + row
		if index >= len(a.lines) || index >= len(a.spans) {
			break
		}
		colourLine(screen, a.lines[index], a.spans[index],
			x, y+row, width, columnOffset, plain)
	}
}

// colourLine walks one line's grapheme clusters and re-colours the cells of any that
// fall inside a span.
//
// The `style != plain` skip is what keeps the selection and the cursor visible without
// this code knowing anything about either: the widget drew those cells with a different
// style, so they are already owned and are left alone. Reading the cell back rather
// than asking the widget what is selected is both simpler and correct for whatever else
// tview may decide to style later.
func colourLine(screen tcell.Screen, line string, spans []highlightSpan,
	x, y, width, columnOffset int, plain tcell.Style) {
	if len(spans) == 0 {
		return
	}
	offset, column, next := 0, 0, 0
	state := -1
	rest := line
	for len(rest) > 0 {
		cluster, remaining, boundaries, newState := uniseg.StepString(rest, state)
		clusterWidth := clusterCells(cluster, boundaries)
		// Advance the span cursor to the one covering this byte. Spans are ordered and
		// disjoint -- asserted by the engine's tests -- so this never goes backwards.
		for next < len(spans) && spans[next].end <= offset {
			next++
		}
		if next < len(spans) && offset >= spans[next].start {
			if group := spans[next].group; group != groupNone {
				paintCluster(screen, group,
					x, y, width, column-columnOffset, clusterWidth, plain)
			}
		}
		offset += len(cluster)
		column += clusterWidth
		rest, state = remaining, newState
		if column-columnOffset > width {
			break
		}
	}
}

// paintCluster re-writes one cluster's cells in the group's style.
func paintCluster(screen tcell.Screen, group highlightGroup,
	x, y, width, column, clusterWidth int, plain tcell.Style) {
	if column < 0 || column >= width || clusterWidth <= 0 {
		return
	}
	// Get and Put rather than GetContent and SetContent: the older pair is deprecated
	// in this tcell, and Put takes the grapheme as a string, which is exactly what the
	// uniseg walk already has.
	drawn, style, _ := screen.Get(x+column, y)
	if style != plain {
		// The widget drew this cell as something else -- selected text, or the cursor.
		// Whatever it is, it outranks a colour, and reading the cell back means this
		// code needs to know nothing about either.
		return
	}
	if drawn == "" {
		// Nothing was drawn here, which happens past the end of a clipped line.
		return
	}
	screen.Put(x+column, y, drawn, highlightStyleFor(group, plain))
}

// highlightStyleFor is the palette.
//
// Foreground only, and from the terminal's own sixteen colours rather than from a
// twenty-four-bit scheme. Both are deliberate: keeping the background means the
// editor still sits inside whatever theme the terminal has, and using the named
// colours means a user who has re-themed their terminal gets *their* green rather than
// a green chosen here that may be unreadable against their background.
func highlightStyleFor(group highlightGroup, plain tcell.Style) tcell.Style {
	switch group {
	case groupComment:
		// Grey rather than a colour: a comment should recede, which is the one thing
		// every scheme agrees on.
		return plain.Foreground(tcell.ColorGray)
	case groupString:
		return plain.Foreground(tcell.ColorGreen)
	case groupKeyword:
		return plain.Foreground(tcell.ColorFuchsia)
	case groupNumber:
		return plain.Foreground(tcell.ColorRed)
	case groupType:
		return plain.Foreground(tcell.ColorAqua)
	case groupSymbol:
		// Barely marked. Colouring every bracket and comma is noise, but leaving them
		// identical to identifiers loses the shape of the code, so they get the
		// dimmest distinction available.
		return plain.Foreground(tcell.ColorSilver)
	}
	return plain
}
