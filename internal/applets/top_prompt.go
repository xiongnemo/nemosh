package applets

import (
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rivo/uniseg"
)

// The line top asks for a filter or a search on, and the question it asks before it ends a process.
// They were tview's InputField and Modal, which bring a list of completions, a form, its buttons and
// a frame with them, and 120 KB of the binary for one line and one question.

// topPrompt is a label and a line of text being typed after it.
type topPrompt struct {
	*tview.Box
	label  string
	text   []rune
	cursor int
	// changed is told what the text is each time it is another, and done which key ended it.
	changed func(string)
	done    func(tcell.Key)
}

func newTopPrompt(label, text string) *topPrompt {
	typed := []rune(text)
	return &topPrompt{Box: tview.NewBox(), label: label, text: typed, cursor: len(typed)}
}

func (p *topPrompt) Draw(screen tcell.Screen) {
	p.DrawForSubclass(screen, p)
	x, y, width, height := p.GetInnerRect()
	if width <= 0 || height <= 0 {
		return
	}
	plain := tcell.StyleDefault.Background(tview.Styles.PrimitiveBackgroundColor).Foreground(tview.Styles.SecondaryTextColor)
	field := tcell.StyleDefault.Background(tview.Styles.ContrastBackgroundColor).Foreground(tview.Styles.PrimaryTextColor)
	end := x + width
	x = putText(screen, x, y, end, p.label, plain)
	// What does not fit is left out from its beginning, so that where the cursor is is seen.
	from := 0
	for from < p.cursor && uniseg.StringWidth(string(p.text[from:p.cursor])) >= end-x {
		from++
	}
	for column := x; column < end; column++ {
		screen.Put(column, y, " ", field)
	}
	putText(screen, x, y, end, string(p.text[from:]), field)
	if p.HasFocus() {
		screen.ShowCursor(x+uniseg.StringWidth(string(p.text[from:p.cursor])), y)
	}
}

func (p *topPrompt) InputHandler() func(*tcell.EventKey, func(tview.Primitive)) {
	return p.WrapInputHandler(func(event *tcell.EventKey, _ func(tview.Primitive)) {
		before := string(p.text)
		switch key := event.Key(); key {
		case tcell.KeyEnter, tcell.KeyEscape, tcell.KeyTab, tcell.KeyBacktab:
			p.done(key)
			return
		case tcell.KeyRune:
			if event.Modifiers()&tcell.ModAlt == 0 {
				p.replace(p.cursor, p.cursor, event.Rune())
			}
		case tcell.KeyLeft, tcell.KeyCtrlB:
			p.cursor = max(p.cursor-1, 0)
		case tcell.KeyRight, tcell.KeyCtrlF:
			p.cursor = min(p.cursor+1, len(p.text))
		case tcell.KeyHome, tcell.KeyCtrlA:
			p.cursor = 0
		case tcell.KeyEnd, tcell.KeyCtrlE:
			p.cursor = len(p.text)
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			p.replace(max(p.cursor-1, 0), p.cursor)
		case tcell.KeyDelete, tcell.KeyCtrlD:
			p.replace(p.cursor, min(p.cursor+1, len(p.text)))
		case tcell.KeyCtrlU:
			p.replace(0, len(p.text))
		case tcell.KeyCtrlK:
			p.replace(p.cursor, len(p.text))
		case tcell.KeyCtrlW:
			start := p.cursor
			for start > 0 && unicode.IsSpace(p.text[start-1]) {
				start--
			}
			for start > 0 && !unicode.IsSpace(p.text[start-1]) {
				start--
			}
			p.replace(start, p.cursor)
		}
		if text := string(p.text); text != before && p.changed != nil {
			p.changed(text)
		}
	})
}

// replace puts with where the text from start to end was, and the cursor after it.
func (p *topPrompt) replace(start, end int, with ...rune) {
	p.text = append(append(append([]rune{}, p.text[:start]...), with...), p.text[end:]...)
	p.cursor = start + len(with)
}

// topConfirm is a question in the middle of the screen, with two answers. The first is the one a
// key pressed without looking gives, and the one Escape does.
type topConfirm struct {
	*tview.Box
	question string
	answers  [2]string
	chosen   int
	done     func(yes bool)
}

func newTopConfirm(question, no, yes string) *topConfirm {
	return &topConfirm{Box: tview.NewBox(), question: question, answers: [2]string{no, yes}}
}

func (c *topConfirm) Draw(screen tcell.Screen) {
	c.DrawForSubclass(screen, c)
	x, y, width, height := c.GetInnerRect()
	buttons := uniseg.StringWidth(c.answers[0]) + uniseg.StringWidth(c.answers[1]) + 10
	inside := min(width, max(buttons, 56)) - 4
	if inside <= 0 {
		return
	}
	lines := wrapWords(c.question, inside)
	// On a screen too low for all of it the answers come first.
	lines = lines[:min(len(lines), max(height-3, 0))]
	left, top := x+(width-inside)/2, y+max((height-len(lines)-4)/2, 0)
	panel := tcell.StyleDefault.Background(tview.Styles.ContrastBackgroundColor).Foreground(tview.Styles.PrimaryTextColor)
	for row := top; row < min(top+len(lines)+4, y+height); row++ {
		for column := left - 2; column < left+inside+2; column++ {
			screen.Put(column, row, " ", panel)
		}
	}
	for index, line := range lines {
		if row := top + 1 + index; row < y+height {
			putText(screen, left+max((inside-uniseg.StringWidth(line))/2, 0), row, left+inside, line, panel)
		}
	}
	row, column := min(top+len(lines)+2, y+height-1), left+max((inside-buttons+2)/2, 0)
	if row < y {
		return
	}
	for index, answer := range c.answers {
		style := tcell.StyleDefault.Background(tview.Styles.PrimitiveBackgroundColor).Foreground(tview.Styles.PrimaryTextColor)
		if index == c.chosen {
			style = style.Reverse(true)
		}
		column = putText(screen, column, row, left+inside+2, "  "+answer+"  ", style) + 2
	}
	screen.HideCursor()
}

func (c *topConfirm) InputHandler() func(*tcell.EventKey, func(tview.Primitive)) {
	return c.WrapInputHandler(func(event *tcell.EventKey, _ func(tview.Primitive)) {
		switch event.Key() {
		case tcell.KeyTab, tcell.KeyBacktab, tcell.KeyLeft, tcell.KeyRight, tcell.KeyUp, tcell.KeyDown:
			c.chosen = 1 - c.chosen
		case tcell.KeyEnter:
			c.done(c.chosen == 1)
		case tcell.KeyEscape:
			c.done(false)
		}
	})
}

// putText writes text from x, no further than end, and answers where it stopped.
func putText(screen tcell.Screen, x, y, end int, text string, style tcell.Style) int {
	for state := -1; text != ""; {
		var cluster string
		var width int
		cluster, text, width, state = uniseg.FirstGraphemeClusterInString(text, state)
		if x+width > end {
			break
		}
		screen.Put(x, y, cluster, style)
		x += width
	}
	return x
}

// wrapWords is text in lines no wider than width, broken at a space where there is one.
func wrapWords(text string, width int) []string {
	var lines []string
	for line := range strings.SplitSeq(text, "\n") {
		broken := uniseg.StringWidth(line) > width
		for uniseg.StringWidth(line) > width {
			cut, column, space := 0, 0, 0
			for state, rest := -1, line; rest != ""; {
				var cluster string
				var wide int
				cluster, rest, wide, state = uniseg.FirstGraphemeClusterInString(rest, state)
				if cluster == " " {
					space = cut
				}
				// One too wide for a line by itself is a line all the same.
				if column += wide; column > width && cut > 0 {
					break
				}
				cut += len(cluster)
			}
			if space > 0 {
				cut = space
			}
			lines, line = append(lines, line[:cut]), strings.TrimLeft(line[cut:], " ")
		}
		if line != "" || !broken {
			lines = append(lines, line)
		}
	}
	return lines
}
