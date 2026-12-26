package main

import (
	"fmt"
	"strings"

	"github.com/xiongnemo/nemosh/internal/capability"
	"github.com/xiongnemo/nemosh/internal/textgrid"
)

// completionOffer is several candidates for a word: what a first Tab lists, and what a second goes through.
type completionOffer struct {
	matches []string
	// typed is the word in the line that a candidate takes the place of, as it is spelled there.
	typed string
	// about is what is said beside a candidate, nil or "" for nothing.
	about func(candidate string) string
	// insert is how a candidate is spelled in the line, and after what follows one that was chosen.
	insert, after func(candidate string) string
	// line and cursor are the line once the offer was listed: a Tab on the same one asks for the menu.
	line   string
	cursor int
	// lift is how many rows the listing put between the line it was asked on and the one below it, which the
	// menu takes back; 0 for a listing that is to stay.
	lift int
}

func (o completionOffer) saying(candidate string) string {
	if o.about == nil {
		return ""
	}
	return o.about(candidate)
}

// aboutCommand says what a command does, for one this shell carries and nothing of its session's has the name
// of; and that a name is the session's own.
func (e *lineEditor) aboutCommand(name string) string {
	if e.commands.names[name] {
		return "defined in this session"
	}
	return capability.About(name)
}

// aboutOption is what the options of the command on the line do.
func (e *lineEditor) aboutOption(prefix string) func(string) string {
	command := commandInProgress(prefix)
	return func(option string) string { return capability.AboutOption(command, option) }
}

// aboutVariable is a variable's value, on one line.
func (e *lineEditor) aboutVariable(name string) string {
	if e.variableValue == nil {
		return ""
	}
	value, _ := e.variableValue(strings.Trim(name, "${}"))
	return strings.Join(strings.Fields(value), " ")
}

// aboutPrinted parts `name  (what it is)`, how cobra's bash scripts answer several candidates.
func aboutPrinted(candidate string) (string, string) {
	name, rest, found := strings.Cut(candidate, " ")
	about, opened := strings.CutPrefix(strings.TrimLeft(rest, " "), "(")
	if about, closed := strings.CutSuffix(about, ")"); found && opened && closed && name != "" {
		return name, about
	}
	return candidate, ""
}

// widestAbout is how much is said beside a candidate when they stand in columns; alone on its row it has the
// rest of the row.
const widestAbout = 40

// describedListing is the candidates with what is said beside each, in as many columns as fit, and how many
// rows that took; no rows when nothing is said of any of them, or they would take more than a listing may.
func (e *lineEditor) describedListing(offer completionOffer, width int) (string, int) {
	names, abouts, said := 0, make([]string, len(offer.matches)), 0
	for index, match := range offer.matches {
		names = max(names, textgrid.Cells(match))
		abouts[index] = offer.saying(match)
		said = max(said, textgrid.Cells(abouts[index]))
	}
	if said == 0 || names+4 >= width {
		return "", 0
	}
	cell, columns := names+2+min(said, widestAbout)+3, 1
	if len(offer.matches) > listedRowLimit {
		columns = max(1, width/cell)
	}
	if columns == 1 {
		cell = width
	}
	rows := (len(offer.matches) + columns - 1) / columns
	if rows > listedRowLimit {
		return "", 0
	}
	var out strings.Builder
	for row := range rows {
		line := ""
		for index := row; index < len(offer.matches); index += rows {
			about := clipCells(abouts[index], cell-names-3)
			line += offer.matches[index] + strings.Repeat(" ", names+2-textgrid.Cells(offer.matches[index]))
			line += span{text: about, codes: e.styling.colours.description}.render()
			if index+rows < len(offer.matches) {
				line += strings.Repeat(" ", cell-names-2-textgrid.Cells(about))
			}
		}
		out.WriteString(strings.TrimRight(line, " ") + "\n")
	}
	return out.String(), rows
}

// clipCells is text cut to a number of cells, with ... for what was cut.
func clipCells(text string, cells int) string {
	if textgrid.Cells(text) <= cells {
		return text
	}
	if cells < 4 {
		return ""
	}
	kept, width := "", 0
	for _, r := range text {
		if width += textgrid.RuneCells(r); width > cells-3 {
			break
		}
		kept += string(r)
	}
	return strings.TrimRight(kept, " ") + "..."
}

// offer lists the candidates above a fresh prompt, sorted, and keeps them for the next Tab; see
// complete_menu.go.
//
// A listing that would fill the screen asks first, which is bash's behaviour and for bash's reason:
// command completion reaches PATH, so `w` has a hundred and eighteen answers here and a bare Tab has
// two thousand. Printing those without asking scrolls the session away; refusing outright takes the
// decision from someone who may well want to look. Asking is the only one of the three that does
// neither.
func (e *lineEditor) offer(offer completionOffer, prompt string) {
	sortCandidates(offer.matches)
	e.offerAsGiven(offer, prompt)
}

// offerAsGiven lists them in the order they come in, which -o nosort asks for.
func (e *lineEditor) offerAsGiven(offer completionOffer, prompt string) {
	offer.line, offer.cursor = e.buffer.String(), e.buffer.cursor
	e.offered = &offer
	above := e.drawnRows + 1
	if e.menuNow {
		e.openMenu(prompt, 0)
		return
	}
	width := e.columnsOrDefault()
	listing, rows := e.describedListing(offer, width)
	if rows == 0 {
		listing, rows = layoutCandidates(offer.matches, width)
	}
	fmt.Fprintln(e.screen)
	menu := false
	if rows > listedRowLimit {
		var listed bool
		if listed, menu = e.confirmLongListing(len(offer.matches)); !listed {
			listing = ""
		}
	} else {
		offer.lift = above + rows + strings.Count(prompt, "\n")
	}
	fmt.Fprint(e.screen, listing)
	fmt.Fprint(e.screen, prompt)
	e.resetDrawState()
	if menu && e.opensMenu() {
		e.openMenu(prompt, 0)
	}
}
