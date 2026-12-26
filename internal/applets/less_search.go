package applets

import "github.com/gdamore/tcell/v2"

// typeSearch collects the pattern after a `/` or `?`.
func (p *lessPager) typeSearch(event *tcell.EventKey) {
	switch event.Key() {
	case tcell.KeyEnter:
		direction := p.searching
		p.searching = 0
		if p.pending != "" {
			p.pattern = p.pending
		}
		p.pending = ""
		p.runSearch(direction == '/', p.top+1)
	case tcell.KeyEscape, tcell.KeyCtrlC:
		p.searching, p.pending = 0, ""
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if p.pending != "" {
			p.pending = p.pending[:len(p.pending)-1]
		}
	case tcell.KeyRune:
		p.pending += string(event.Rune())
	}
}

// runSearch moves to the next line matching the pattern, in the given direction.
//
// It does **not** wrap, and says so when it runs out: a pager that wrapped would take a
// reader back to the top without their noticing, and the message is the only way to tell
// "no more" from "none at all".
func (p *lessPager) runSearch(forward bool, from int) {
	if p.pattern == "" {
		p.message = "no previous pattern"
		return
	}
	if _, ok := p.compiledPattern(); !ok {
		p.message = "bad pattern: " + p.pattern
		return
	}
	if index := p.find(forward, from); index >= 0 {
		p.goTo(index)
		p.clampTop()
		return
	}
	p.message = "pattern not found: " + p.pattern
}

// lessSearchFrom is the search on its own, so a test can check where it lands without a
// screen. It answers the line it found, or -1.
func lessSearchFrom(lines []string, pattern string, from int, forward, ignoreCase bool) int {
	pager := &lessPager{lines: lines, pattern: pattern, height: 2}
	pager.settings.ignoreCase = ignoreCase
	pager.runSearch(forward, from)
	if pager.message != "" {
		return -1
	}
	return pager.top
}
