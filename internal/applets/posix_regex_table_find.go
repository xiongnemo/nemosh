package applets

import (
	"strings"
	"unicode/utf8"
)

// rxUnsaid is a table's answer when it has given the pattern up, and rxNowhere that there is no match.
const (
	rxNowhere = -1
	rxUnsaid  = -2
)

// step is where char leads from a state, nil once the table has given up.
func (t *rxTable) step(from *rxSpot, char rune) *rxSpot {
	var kept *rxWide
	if char >= utf8.RuneSelf {
		if t.wide == nil {
			t.wide = make([]rxWide, rxTableWide)
		}
		kept = &t.wide[(uint32(char)*31+from.number)%rxTableWide]
		if kept.from == from && kept.char == char {
			return kept.to
		}
	}
	t.clear()
	from.each(func(at uint32) {
		if instruction := &t.prog.Inst[at]; instruction.Rune != nil && instruction.MatchRune(char) {
			t.follow(instruction.Out, false, false)
		}
	})
	if from.search {
		t.follow(uint32(t.prog.Start), false, false)
	}
	to := t.spot(from.search, false)
	switch {
	case to == nil || t.states == nil:
	case kept != nil && t.wide != nil:
		*kept = rxWide{from: from, char: char, to: to}
	case kept == nil:
		from.next[char] = to
	}
	return to
}

// search is where the match that ends first ends, looked for from a place in text on, or rxNowhere.
func (t *rxTable) search(text string, from int) int {
	if t.prefix != "" {
		at := strings.Index(text[from:], t.prefix)
		if at < 0 {
			return rxNowhere
		}
		from += at
	}
	state := t.start(true, from == 0)
	for at := from; state != nil; {
		if state.settled {
			if state.matched {
				return at
			}
			return rxNowhere
		}
		if at == len(text) {
			if state.atEnd {
				return at
			}
			return rxNowhere
		}
		if char := text[at]; char < utf8.RuneSelf {
			next := state.next[char]
			if next == nil {
				next = t.step(state, rune(char))
			}
			state = next
			at++
			continue
		}
		char, size := utf8.DecodeRuneInString(text[at:])
		state = t.step(state, char)
		at += size
	}
	return rxUnsaid
}

// longest is where the longest match that begins at a place ends, or rxNowhere, and what is left of
// the characters it may read.
func (t *rxTable) longest(text string, from, allowed int) (int, int) {
	end := rxNowhere
	state := t.start(false, from == 0)
	for at := from; ; allowed-- {
		if state == nil || allowed < 0 {
			return rxUnsaid, 0
		}
		if state.matched || at == len(text) && state.atEnd {
			end = at
		}
		if state.dead || at == len(text) {
			return end, allowed
		}
		if char := text[at]; char < utf8.RuneSelf {
			next := state.next[char]
			if next == nil {
				next = t.step(state, rune(char))
			}
			state = next
			at++
			continue
		}
		char, size := utf8.DecodeRuneInString(text[at:])
		state = t.step(state, char)
		at += size
	}
}

// find is the first match from a place on, the longest of those that begin there. The match that
// ends first says there is one, and that the first to begin begins no later than its end; so each
// place up to there is tried. A pattern whose tries read a long way and come to nothing is Go's,
// which goes over the text once whatever it is.
func (t *rxTable) find(text string, from int) (int, int) {
	last := t.search(text, from)
	if last < 0 {
		return last, last
	}
	allowed := 16*(len(text)-from) + rxTableLong
	fresh := t.start(false, false)
	for at := from; at <= last; {
		if t.prefix != "" {
			at += max(strings.Index(text[at:], t.prefix), 0)
		}
		// A character no match begins with is passed over here: most are that.
		if fresh != nil && !fresh.matched && !(t.begins && at == 0) {
			for at < last && text[at] < utf8.RuneSelf && fresh.next[text[at]] != nil && fresh.next[text[at]].dead {
				at++
			}
		}
		var end int
		if end, allowed = t.longest(text, at, allowed); end != rxNowhere {
			if end == rxUnsaid {
				at = rxUnsaid
			}
			return at, end
		}
		_, size := utf8.DecodeRuneInString(text[at:])
		at += max(size, 1)
	}
	return rxUnsaid, rxUnsaid
}
