package applets

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The matcher for what RE2 cannot say: back-references, and the edges of words by side.
//
// A pattern is a list of instructions run by trying each way it can go in turn, the greediest first,
// and keeping the longest match; of two as long, the first found. **No state is tried twice.** Where
// an instruction, a place in the text and the groups a back-reference reads are what they were
// before, what follows is what followed then, so `^(a+)+\1$` against forty a's and a b, 2^39 ways to
// go, is some thousands of states. RE2 needs no such care, which is why it has the rest.

// rxState is an instruction, a place in the text, and what the groups that are read hold.
type rxState struct {
	at, position int
	groups       string
}

// rxThread is one way still to try.
type rxThread struct {
	at, position int
	slots        []int
}

// rxSearch is one search of one text. What was tried from an earlier start and matched nothing
// matches nothing from a later one, so seen is kept from start to start.
type rxSearch struct {
	*rxProgram
	text string
	seen map[rxState]bool
}

// find is the leftmost, longest match at from or after it, as FindStringSubmatchIndex answers one.
func (p *rxProgram) find(text string, from int) []int {
	search := rxSearch{rxProgram: p, text: text}
	for start := from; ; {
		if found := search.from(start); found != nil {
			return found
		}
		if start >= len(text) {
			return nil
		}
		_, size := utf8.DecodeRuneInString(text[start:])
		start += size
	}
}

func (s *rxSearch) from(start int) []int {
	slots := make([]int, 2*(s.groups+1))
	for index := range slots {
		slots[index] = -1
	}
	slots[0] = start
	var best []int
	threads := []rxThread{{0, start, slots}}
	for len(threads) > 0 {
		thread := threads[len(threads)-1]
		threads = threads[:len(threads)-1]
		for alive := true; alive; {
			instruction := s.code[thread.at]
			switch instruction.op {
			case rxOpMatch:
				if best == nil || thread.position > best[1] {
					best = append([]int(nil), thread.slots...)
					best[1] = thread.position
				}
				if thread.position == len(s.text) {
					return best
				}
				alive = false
			case rxOpSave:
				thread.slots = append([]int(nil), thread.slots...)
				thread.slots[instruction.x] = thread.position
				thread.at++
			case rxOpJump:
				thread.at = instruction.x
			case rxOpSplit:
				if alive = s.unseen(thread); alive {
					threads = append(threads, rxThread{instruction.y, thread.position, thread.slots})
					thread.at = instruction.x
				}
			default:
				var size int
				if size, alive = s.step(instruction, thread); alive {
					thread.position += size
					thread.at++
				}
			}
		}
	}
	return best
}

// unseen notes a thread's state, and is whether it is new.
func (s *rxSearch) unseen(thread rxThread) bool {
	state := rxState{at: thread.at, position: thread.position}
	if len(s.read) > 0 {
		var groups strings.Builder
		for _, group := range s.read {
			fmt.Fprintf(&groups, "%d,%d;", thread.slots[2*group], thread.slots[2*group+1])
		}
		state.groups = groups.String()
	}
	if s.seen[state] {
		return false
	}
	if s.seen == nil {
		s.seen = map[rxState]bool{}
	}
	s.seen[state] = true
	return true
}

// step is an instruction that reads the text: how much of it, and whether it matched.
func (s *rxSearch) step(instruction rxInstruction, thread rxThread) (int, bool) {
	rest := s.text[thread.position:]
	switch instruction.op {
	case rxOpEdge:
		return 0, s.onEdge(instruction.edge, thread.position)
	case rxOpBackref:
		from, to := thread.slots[2*instruction.x], thread.slots[2*instruction.x+1]
		if from < 0 || to < 0 || to-from > len(rest) {
			return 0, false
		}
		repeated, group := rest[:to-from], s.text[from:to]
		return to - from, repeated == group || s.fold && strings.EqualFold(repeated, group)
	}
	if rest == "" {
		return 0, false
	}
	char, size := utf8.DecodeRuneInString(rest)
	switch instruction.op {
	case rxOpChar:
		return size, char == instruction.char || s.fold && foldsTo(char, func(other rune) bool { return other == instruction.char })
	case rxOpClass:
		in := instruction.set.holds(char) || s.fold && foldsTo(char, instruction.set.holds)
		return size, in != instruction.set.negated
	}
	return size, true
}

// foldsTo is whether another case of char answers is.
func foldsTo(char rune, is func(rune) bool) bool {
	for other := unicode.SimpleFold(char); other != char; other = unicode.SimpleFold(other) {
		if is(other) {
			return true
		}
	}
	return false
}

// holds is whether char is in one of the ranges.
func (s *rxSet) holds(char rune) bool {
	for index := 0; index < len(s.ranges); index += 2 {
		if s.ranges[index] <= char && char <= s.ranges[index+1] {
			return true
		}
	}
	return false
}

func (s *rxSearch) onEdge(edge byte, position int) bool {
	before := position > 0 && isWordByte(s.text[position-1])
	after := position < len(s.text) && isWordByte(s.text[position])
	switch edge {
	case '^':
		return position == 0 || s.multiline && s.text[position-1] == '\n'
	case '$':
		return position == len(s.text) || s.multiline && s.text[position] == '\n'
	case '`':
		return position == 0
	case '\'':
		return position == len(s.text)
	case '<':
		return !before && after
	case '>':
		return before && !after
	case 'b':
		return before != after
	}
	return before == after
}

// findAll is every match after the one before it, count of them at most unless it is negative. An
// empty one right after another is none, as Go's regexp and both references' sed have it.
func (p *rxProgram) findAll(text string, count int) [][]int {
	var all [][]int
	last := -1
	for position := 0; position <= len(text) && (count < 0 || len(all) < count); {
		found := p.find(text, position)
		if found == nil {
			break
		}
		if found[1] > position {
			position = found[1]
		} else {
			_, size := utf8.DecodeRuneInString(text[position:])
			position += max(size, 1)
		}
		if found[0] != found[1] || found[0] != last {
			all = append(all, found)
		}
		last = found[1]
	}
	return all
}
