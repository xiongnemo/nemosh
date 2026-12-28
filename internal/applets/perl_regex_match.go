package applets

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// perlSearch is one search of one line, trying each way through a pattern in Perl's order: what comes
// after a node is a function the node calls with where it ended, and a way that fails gives back what
// it had set.
type perlSearch struct {
	text   string
	groups []int
	// keep is where \K put the beginning of the match.
	keep         int
	steps, depth int
	stopped      bool
}

// A line is given up past so many steps, PCRE's own match limit, or with so many calls one in another.
const (
	perlMostSteps = 10_000_000
	perlMostDepth = 100_000
)

// find is the first match at from or after it, as FindStringSubmatchIndex answers one.
func (r *perlRegex) find(text string, from int) []int {
	search := &perlSearch{text: text, groups: make([]int, 2*(r.groups+1))}
	for start := from; start <= len(text); {
		if r.prefix != "" {
			next := strings.Index(text[start:], r.prefix)
			if next < 0 {
				return nil
			}
			start += next
		}
		for index := range search.groups {
			search.groups[index] = -1
		}
		search.keep = start
		if search.match(r.root, start, func(end int) bool {
			search.groups[0], search.groups[1] = min(search.keep, end), end
			return true
		}) {
			return search.groups
		}
		if search.stopped {
			r.stopped = true
			return nil
		}
		_, size := utf8.DecodeRuneInString(text[start:])
		start += max(size, 1)
	}
	return nil
}

// findAll is up to count matches, one after another, an empty one not beside the last.
func (r *perlRegex) findAll(text string, count int) [][]int {
	var found [][]int
	for from, last := 0, -1; from <= len(text) && (count < 0 || len(found) < count); {
		match := r.find(text, from)
		if match == nil {
			break
		}
		if match[1] > match[0] || match[1] != last {
			found = append(found, match)
		}
		last = match[1]
		if from = match[1]; match[1] == match[0] {
			_, size := utf8.DecodeRuneInString(text[from:])
			from += max(size, 1)
		}
	}
	return found
}

func (s *perlSearch) match(node *perlNode, at int, next func(int) bool) bool {
	if s.steps++; s.steps > perlMostSteps || s.depth > perlMostDepth || s.stopped {
		s.stopped = true
		return false
	}
	s.depth++
	defer func() { s.depth-- }()
	switch node.kind {
	case perlEmpty:
		return next(at)
	case perlChar, perlSet:
		size := s.one(node, at)
		return size > 0 && next(at+size)
	case perlConcat:
		return s.sequence(node.subs, at, next)
	case perlAlternate:
		for _, sub := range node.subs {
			if s.match(sub, at, next) {
				return true
			}
		}
		return false
	case perlRepeat:
		if sub := node.subs[0]; sub.kind == perlChar || sub.kind == perlSet {
			return s.repeatOne(node, at, next)
		}
		return s.repeat(node, 0, at, next)
	case perlGroup:
		return s.match(node.subs[0], at, func(end int) bool {
			from, to := s.groups[2*node.group], s.groups[2*node.group+1]
			s.groups[2*node.group], s.groups[2*node.group+1] = at, end
			if next(end) {
				return true
			}
			s.groups[2*node.group], s.groups[2*node.group+1] = from, to
			return false
		})
	case perlAtomic, perlAhead, perlBehind:
		return s.alone(node, at, next)
	case perlKeep:
		kept := s.keep
		if s.keep = at; next(at) {
			return true
		}
		s.keep = kept
		return false
	case perlBackref:
		end, ok := s.repeated(node, at)
		return ok && next(end)
	}
	return s.edge(node, at) && next(at)
}

func (s *perlSearch) sequence(nodes []*perlNode, at int, next func(int) bool) bool {
	if len(nodes) == 0 {
		return next(at)
	}
	return s.match(nodes[0], at, func(end int) bool { return s.sequence(nodes[1:], end, next) })
}

// one is how much of the text at at a node of one character takes, 0 for no match.
func (s *perlSearch) one(node *perlNode, at int) int {
	if at >= len(s.text) {
		return 0
	}
	char, size := utf8.DecodeRuneInString(s.text[at:])
	switch {
	case node.kind == perlSet && node.in(char), node.kind == perlChar && char == node.char, node.kind == perlChar && node.fold && sameFold(char, node.char):
		return size
	}
	return 0
}

func sameFold(left, right rune) bool {
	for other := unicode.SimpleFold(left); other != left; other = unicode.SimpleFold(other) {
		if other == right {
			return true
		}
	}
	return left == right
}

// repeatOne is a count of one character's node, which needs no call for each: `.*` over a long line.
func (s *perlSearch) repeatOne(node *perlNode, at int, next func(int) bool) bool {
	sub, count, end := node.subs[0], 0, at
	for count < node.min {
		size := s.one(sub, end)
		if size == 0 {
			return false
		}
		count, end = count+1, end+size
	}
	if node.lazy {
		for {
			if next(end) {
				return true
			}
			size := s.one(sub, end)
			if size == 0 || node.max >= 0 && count >= node.max || s.stopped {
				return false
			}
			count, end = count+1, end+size
		}
	}
	least := end
	for node.max < 0 || count < node.max {
		size := s.one(sub, end)
		if size == 0 {
			break
		}
		count, end = count+1, end+size
	}
	for {
		if next(end) {
			return true
		}
		if end <= least || s.stopped {
			return false
		}
		_, size := utf8.DecodeLastRuneInString(s.text[least:end])
		end -= size
	}
}

func (s *perlSearch) repeat(node *perlNode, count, at int, next func(int) bool) bool {
	again := func() bool {
		if node.max >= 0 && count >= node.max {
			return false
		}
		return s.match(node.subs[0], at, func(end int) bool {
			// One that took nothing would go on for ever, and is the last.
			if end == at && count >= node.min {
				return next(end)
			}
			return s.repeat(node, count+1, end, next)
		})
	}
	switch {
	case count < node.min:
		return again()
	case node.lazy:
		return next(at) || again()
	}
	return again() || next(at)
}
