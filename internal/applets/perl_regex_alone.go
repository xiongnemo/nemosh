package applets

import (
	"strings"
	"unicode/utf8"
)

// alone is a group matched by itself, whose first way is the only one: (?>...), and a look before or
// after, which takes nothing.
func (s *perlSearch) alone(node *perlNode, at int, next func(int) bool) bool {
	before := append([]int(nil), s.groups...)
	kept := s.keep
	end, matched := at, false
	switch node.kind {
	case perlBehind:
		from, back := at, 0
		for ; back < node.min && from > 0; back++ {
			_, size := utf8.DecodeLastRuneInString(s.text[:from])
			from -= size
		}
		for ; back >= node.min && back <= node.max && !matched; back++ {
			matched = s.match(node.subs[0], from, func(to int) bool { return to == at })
			if from == 0 {
				break
			}
			_, size := utf8.DecodeLastRuneInString(s.text[:from])
			from -= size
		}
	default:
		matched = s.match(node.subs[0], at, func(to int) bool {
			end = to
			return true
		})
	}
	if node.kind != perlAtomic {
		end = at
	}
	if matched && node.negated {
		copy(s.groups, before)
		s.keep = kept
	}
	if matched != node.negated && !s.stopped && next(end) {
		return true
	}
	copy(s.groups, before)
	s.keep = kept
	return false
}

// repeated is the text a group matched, again.
func (s *perlSearch) repeated(node *perlNode, at int) (int, bool) {
	from, to := s.groups[2*node.group], s.groups[2*node.group+1]
	if from < 0 {
		return 0, false
	}
	want := s.text[from:to]
	if !node.fold {
		return at + len(want), strings.HasPrefix(s.text[at:], want)
	}
	for _, char := range want {
		have, size := utf8.DecodeRuneInString(s.text[at:])
		if at >= len(s.text) || !sameFold(have, char) {
			return 0, false
		}
		at += size
	}
	return at, true
}

func (s *perlSearch) edge(node *perlNode, at int) bool {
	switch node.kind {
	case perlTextBegin:
		return at == 0
	case perlTextEnd:
		return at == len(s.text)
	case perlTextEndLine:
		return at == len(s.text) || s.text[at:] == "\n"
	case perlBegin:
		return at == 0 || node.multiline && s.text[at-1] == '\n'
	case perlEnd:
		return at == len(s.text) || s.text[at:] == "\n" || node.multiline && s.text[at] == '\n'
	case perlWordEdge:
		before, _ := utf8.DecodeLastRuneInString(s.text[:at])
		after, _ := utf8.DecodeRuneInString(s.text[at:])
		return (at > 0 && perlWord(before)) != (at < len(s.text) && perlWord(after)) != node.negated
	}
	return false
}
