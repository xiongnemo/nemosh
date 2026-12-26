package main

import (
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/xiongnemo/nemosh/internal/textgrid"
)

// The menu a second Tab opens, zsh's and fish's: the candidates under the line, one of them chosen and in the
// line already. Tab and the arrows go through them and Shift-Tab goes back; Enter keeps the one chosen, which
// runs nothing, and any other key keeps it and is then what it always is. ^G, ^C, Escape and Backspace put back
// the word that was typed.
//
// It is drawn below the line and taken away with it, so nothing of it stays in the scrollback; the listing the
// first Tab printed is there. busybox has none, and bash's menu-complete, which bind can put on a key here too,
// goes through the candidates with nothing shown.
type completionMenu struct {
	offer completionOffer
	at    int
	// shown is the word in the line now, and rows how many the menu's grid has.
	shown string
	rows  int
}

// The menu's keys, beside Tab and the arrows: Shift-Tab, which with no menu open opens it at its last
// candidate, readline's menu-complete-backward; and menu-complete, which is on no key until bind puts it there.
const (
	keyBackTab keyKind = iota + 2000
	keyMenuComplete
)

// menuRows is the most rows of candidates the menu shows at once.
const menuRows = 10

// openMenu begins the menu on the offer last made, at a candidate. The listing just above is the same
// candidates, so it is taken back, the line going to where it was asked for, unless some of it has gone off the
// screen by now.
func (e *lineEditor) openMenu(prompt string, at int) {
	offer := *e.offered
	if up := offer.lift + e.drawnRows; offer.lift > 0 && up+strings.Count(prompt, "\n") < e.rowsOrDefault()-1 {
		fmt.Fprintf(e.screen, "\033[%dA\r\033[J%s", up, lastPromptLine(prompt))
		e.resetDrawState()
	}
	e.menu = &completionMenu{offer: offer, shown: offer.typed}
	e.choose(at)
}

// choose puts a candidate in the line.
func (e *lineEditor) choose(at int) {
	menu := e.menu
	spelled := menu.offer.insert(menu.offer.matches[at])
	e.replaceWord(menu.shown, spelled)
	menu.at, menu.shown = at, spelled
}

// opensMenu is whether a Tab on this line is one after another, with nothing changed between.
func (e *lineEditor) opensMenu() bool {
	return e.offered != nil && e.styling.enabled && len(e.offered.matches) > 1 &&
		e.offered.line == e.buffer.String() && e.offered.cursor == e.buffer.cursor
}

// menuComplete is readline's menu-complete, and -backward: the menu at once, with no listing first.
func (e *lineEditor) menuComplete(prompt string, backward bool) {
	if !e.opensMenu() {
		e.menuNow = true
		e.complete(prompt)
		e.menuNow = false
	} else {
		e.openMenu(prompt, 0)
	}
	if e.menu != nil && backward {
		e.choose(len(e.menu.offer.matches) - 1)
	}
}

// menuKey is a key while the menu is open, and reports whether it was the menu's.
func (e *lineEditor) menuKey(prompt string, k key) bool {
	menu := e.menu
	count := len(menu.offer.matches)
	step := func(by int) bool {
		e.choose(((menu.at+by)%count + count) % count)
		return true
	}
	switch k.kind {
	case keyTab, keyDown, keyMenuComplete:
		return step(1)
	case keyBackTab, keyUp:
		return step(-1)
	case keyRight, keyLeft:
		// Across the columns; off the last one is where the list goes on, and there is none to go to.
		by := max(1, menu.rows)
		if k.kind == keyLeft {
			by = -by
		}
		if at := menu.at + by; at >= 0 && at < count {
			e.choose(at)
		}
		return true
	case keyEnter:
		chosen := menu.offer.matches[menu.at]
		e.menu, e.offered = nil, nil
		if menu.offer.after != nil {
			for _, r := range menu.offer.after(chosen) {
				e.buffer.insert(r)
			}
		}
		return true
	case keyAbort, keyInterrupt, keyEscape, keyBackspace:
		e.replaceWord(menu.shown, menu.offer.typed)
		e.menu, e.offered = nil, nil
		return true
	}
	e.menu, e.offered = nil, nil
	// Taken off the screen before the key has it.
	e.redraw(prompt)
	return false
}

// drawMenu draws the menu under the line, which was just drawn, and puts the cursor back in it: below is how
// many rows the line has under the cursor's, used how many above and with it, and column where the cursor is.
//
// The one chosen is known by its colour alone, so without colour nothing is drawn, and the keys go through the
// candidates in the line, as readline's menu-complete does.
func (e *lineEditor) drawMenu(below, used, column int) {
	menu, width := e.menu, e.columnsOrDefault()
	if !e.styling.enabled {
		return
	}
	widest := 0
	for _, match := range menu.offer.matches {
		widest = max(widest, textgrid.Cells(match))
	}
	widest = min(widest, width-1)
	columns := max(1, (width+1)/(widest+2))
	menu.rows = (len(menu.offer.matches) + columns - 1) / columns
	// A row is left for what is said of the one chosen, and one for the prompt's own first.
	fits := min(menuRows, menu.rows, e.rowsOrDefault()-used-below-2)
	if fits < 1 {
		return
	}
	top := max(0, min(menu.at%menu.rows-fits/2, menu.rows-fits))
	var out strings.Builder
	if below > 0 {
		fmt.Fprintf(&out, "\033[%dB", below)
	}
	for row := top; row < top+fits; row++ {
		out.WriteString("\r\n")
		for index := row; index < len(menu.offer.matches); index += menu.rows {
			name := clipCells(menu.offer.matches[index], widest)
			padding := strings.Repeat(" ", widest-textgrid.Cells(name))
			if index == menu.at {
				name, padding = span{text: name + padding, codes: e.styling.colours.chosen}.render(), ""
			}
			out.WriteString(name + padding)
			if index+menu.rows < len(menu.offer.matches) {
				out.WriteString("  ")
			}
		}
	}
	said := fmt.Sprintf("%d/%d", menu.at+1, len(menu.offer.matches))
	if about := menu.offer.saying(menu.offer.matches[menu.at]); about != "" {
		said += "  " + about
	}
	out.WriteString("\r\n" + span{text: clipCells(said, width-1), codes: e.styling.colours.description}.render())
	fmt.Fprintf(&out, "\033[%dA\r", below+fits+1)
	if column > 0 {
		fmt.Fprintf(&out, "\033[%dC", column)
	}
	fmt.Fprint(e.screen, out.String())
}

// defaultTerminalRows is used when the terminal will not say; the menu is then small.
const defaultTerminalRows = 24

func (e *lineEditor) rowsOrDefault() int {
	if e.height != nil {
		if rows := e.height(); rows > 0 {
			return rows
		}
	}
	if file, ok := e.screen.(*os.File); ok {
		if _, rows, err := term.GetSize(int(file.Fd())); err == nil && rows > 0 {
			return rows
		}
	}
	return defaultTerminalRows
}
