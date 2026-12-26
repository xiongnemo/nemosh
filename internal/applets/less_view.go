package applets

import (
	"context"
	"fmt"

	"github.com/gdamore/tcell/v2"
)

// The pager itself: what is on the screen, and what a key does to it.
//
// **`top` is clamped so the last screenful is the last screenful**, which is the rule that
// makes `G` and a page-forward at the end agree with each other. Without it a reader can
// scroll past the text into blank rows and then wonder whether the file really ended.

type lessPager struct {
	lines    []string
	name     string
	settings lessOptions
	// feed is where the lines come from as they are read, and waiting says more may come;
	// see less_feed.go. A pager given its lines outright has no feed and waits for nothing.
	feed    *lessFeed
	waiting bool
	// top is the index of the first line on the screen, sub the first of its rows there and shift
	// how many columns the text is moved left; see less_wrap.go. wrapped is rows worked out before.
	top, sub, shift int
	wrapped         map[int]lessRows
	// last is the line after the last the screen has the whole of, as it was drawn.
	last int
	// message is the bottom line: the prompt, or what a failed search had to say.
	message string
	// pattern is the last search, which `n` and `N` repeat.
	pattern string
	screen  tcell.Screen
	width   int
	height  int
	// pending is the search being typed, and searching says which direction it is.
	pending   string
	searching byte
	quit      bool
	// files are the FILEs and current the one shown, attached whether their feeds wake the
	// screen yet; see less_files.go. start is +CMD, following is F, and colon is a `:` waiting
	// for its letter; see less_start.go.
	ctx       context.Context
	files     []*lessFile
	current   int
	attached  bool
	start     lessStart
	following bool
	colon     bool
	// option is a `-` waiting for the letter of the option it changes.
	option bool
	// interrupted is -K's ^C, which leaves with status 2; see less_gnu.go.
	interrupted bool
}

// textRows is how many rows hold text: everything but the prompt at the bottom.
func (p *lessPager) textRows() int {
	if p.height < 2 {
		return 1
	}
	return p.height - 1
}

// clampTop keeps the view inside the text.
//
// The last screenful is the last screenful: `top` never goes past the point where the final
// line sits on the bottom row, so paging forward at the end does nothing rather than
// scrolling into blank space.
func (p *lessPager) clampTop() {
	if p.top < 0 {
		p.goTo(0)
	}
	if p.top < len(p.lines) && p.sub >= len(p.rowsOf(p.top)) {
		p.sub = 0
	}
	// Nowhere near the end there is nothing to ask of it.
	if len(p.lines)-p.top > p.textRows() {
		return
	}
	if line, row := p.lastTop(); p.top > line || p.top == line && p.sub > row {
		p.top, p.sub = line, row
	}
}

func (p *lessPager) draw() {
	p.clampTop()
	p.screen.Clear()
	style := tcell.StyleDefault
	index, sub, matched := p.top, p.sub, -1
	var spans [][2]int
	for row := 0; row < p.textRows(); row++ {
		if index >= len(p.lines) {
			// Past the end less draws a tilde, which is how a reader tells "the file
			// ended" from "the screen is short", but under -~.
			if !p.settings.noTildes {
				p.drawText(0, row, "~", style.Foreground(tcell.ColorBlue))
			}
			continue
		}
		if p.settings.numbers && sub == 0 {
			p.putPlain(row, 0, fmt.Sprintf("%6d", index+1), style)
		}
		if matched != index {
			spans, matched = p.matchSpans(p.searched(p.lines[index]), 0), index
		}
		rows := p.rowsOf(index)
		end := len(p.lines[index])
		if sub+1 < len(rows) {
			end = rows[sub+1].at
		}
		p.drawLine(row, p.lines[index][rows[sub].at:end], rows[sub], spans)
		if sub++; sub == len(rows) {
			index, sub = index+1, 0
		}
	}
	p.last = index
	p.drawText(0, p.height-1, p.prompt(), style.Reverse(true))
	p.screen.Show()
}

func (p *lessPager) drawText(column, row int, text string, style tcell.Style) {
	for _, character := range text {
		if column >= p.width {
			return
		}
		p.screen.SetContent(column, row, character, nil, style)
		column++
	}
}

// prompt is the bottom line: what is being typed, what went wrong, or where we are.
func (p *lessPager) prompt() string {
	if p.searching != 0 {
		return string(p.searching) + p.pending
	}
	if p.message != "" {
		return p.message
	}
	if p.following {
		return "Waiting for data... (interrupt to abort)"
	}
	if p.atEnd() && p.waiting {
		// What has arrived is all on the screen and more may come: not the end, which it
		// would be wrong to announce while the input is still open.
		return fmt.Sprintf("%s lines %d -- waiting for more, q to quit", p.name, len(p.lines))
	}
	if p.atEnd() {
		return fmt.Sprintf("%s (END) -- press q to quit", p.name)
	}
	if len(p.lines) == 0 {
		return p.name + " (empty)"
	}
	// The last line of which there is any on the screen.
	last := min(max(p.last, p.top+1), len(p.lines))
	return fmt.Sprintf("%s lines %d-%d/%d %d%%", p.name, p.top+1, last, len(p.lines),
		last*100/len(p.lines))
}

func (p *lessPager) atEnd() bool {
	if len(p.lines) == 0 {
		return true
	}
	if len(p.lines)-p.top > p.textRows() {
		return false
	}
	line, row := p.lastTop()
	return p.top > line || p.top == line && p.sub >= row
}

func (p *lessPager) handle(event tcell.Event) {
	switch typed := event.(type) {
	case *tcell.EventResize:
		p.width, p.height = typed.Size()
		p.screen.Sync()
	case *lessWake:
		// More has arrived, which the loop takes before it draws.
	case *tcell.EventKey:
		if p.interruptQuits(typed) {
			return
		}
		if p.searching != 0 {
			p.typeSearch(typed)
			return
		}
		p.command(typed)
	}
}

func (p *lessPager) command(event *tcell.EventKey) {
	p.message = ""
	// A key the reader presses takes over from +CMD, and ^C stops F rather than less.
	p.start.kind = 0
	if p.option {
		p.option = false
		p.toggle(event.Rune())
		p.clampTop()
		return
	}
	if p.colon {
		p.colon = false
		p.colonCommand(event)
		p.clampTop()
		return
	}
	if p.following && (event.Key() == tcell.KeyCtrlC || event.Rune() != 'F' && event.Rune() != 'q') {
		p.stopFollowing()
		if event.Key() == tcell.KeyCtrlC {
			return
		}
	}
	switch event.Key() {
	case tcell.KeyDown, tcell.KeyEnter:
		p.down(1)
	case tcell.KeyUp:
		p.down(-1)
	case tcell.KeyPgDn:
		p.down(p.textRows())
	case tcell.KeyPgUp:
		p.down(-p.textRows())
	case tcell.KeyRight:
		p.sideways(p.width / 2)
	case tcell.KeyLeft:
		p.sideways(-p.width / 2)
	case tcell.KeyHome:
		p.goTo(0)
	case tcell.KeyEnd:
		p.goTo(len(p.lines))
	case tcell.KeyCtrlC:
		p.quit = true
	case tcell.KeyRune:
		p.runeCommand(event.Rune())
	}
	p.clampTop()
}

func (p *lessPager) runeCommand(key rune) {
	switch key {
	case 'q', 'Q':
		p.quit = true
	case ' ', 'f':
		p.down(p.textRows())
		p.clampTop()
		if p.settings.quitAtEOF && p.atEnd() && !p.waiting {
			// -E: a page forward at the end leaves, rather than sitting on (END).
			p.quit = true
		}
	case 'b':
		p.down(-p.textRows())
	case 'j':
		p.down(1)
	case 'k':
		p.down(-1)
	case 'd':
		p.down(p.textRows() / 2)
	case 'u':
		p.down(-p.textRows() / 2)
	case 'g':
		p.goTo(0)
	case 'G':
		p.goTo(len(p.lines))
	case '-':
		p.option = true
	case '/', '?':
		p.searching, p.pending = byte(key), ""
	case 'n':
		p.runSearch(true, p.top+1)
	case 'N':
		p.runSearch(false, p.top-1)
	case 'F':
		p.startFollowing()
	case ':':
		p.colon = true
	}
}
