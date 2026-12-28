package applets

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Perl's regular expressions, for grep -P: what RE2, which reads the rest of them, has not got -- (?=...)
// and its three kin, \K, back-references, atomic groups and possessive counts -- and its words, digits
// and case in a line that is not all ASCII, where RE2's \w is A to Z. A pattern is tried with this one
// where RE2 refuses it or the line is not ASCII, and with RE2 otherwise, which reads a line once
// whatever the pattern.
//
// What PCRE has and this has not is refused by name: recursion, (?1), conditions, (?(1)...), \X, \C and
// verbs, (*SKIP).

type perlKind uint8

const (
	perlEmpty perlKind = iota
	perlChar
	perlSet
	perlBegin       // ^
	perlEnd         // $
	perlTextBegin   // \A
	perlTextEnd     // \z
	perlTextEndLine // \Z
	perlWordEdge    // \b, or \B negated
	perlKeep        // \K
	perlBackref
	perlGroup
	perlConcat
	perlAlternate
	perlRepeat
	perlAtomic
	perlAhead
	perlBehind
	// perlQuoted is \Q...\E's characters, which concat takes apart.
	perlQuoted
)

type perlNode struct {
	kind perlKind
	char rune
	// in is whether a character is in a set.
	in   func(rune) bool
	subs []*perlNode
	// min and max are a repeat's counts, max -1 for no end, and a lookbehind's lengths.
	min, max        int
	lazy, negated   bool
	fold, multiline bool
	group           int
	name            string
}

type perlRegex struct {
	root   *perlNode
	groups int
	names  map[string]int
	// prefix is what every match begins with, where that is plain text.
	prefix string
	// stopped is a line some pattern went back over too often to say whether it matches.
	stopped bool
}

// perlFlags are (?imsx)'s, and (?xx)'s, under which a class leaves out its blanks too.
type perlFlags struct{ fold, multiline, dotAll, spaced, spacedClass bool }

type perlParser struct {
	text  string
	at    int
	regex *perlRegex
	flags perlFlags
	depth int
	// before is how many groups the patterns before this one have, whose \1 is its own first.
	before int
}

// compilePerl compiles patterns any of which may match, under options' -i, -x and -w, whose edges are
// PCRE's own looks, `(?<!\w)` and `(?!\w)`, as GNU's has them.
func compilePerl(patterns []string, options rxOptions) (*perlRegex, error) {
	regex := &perlRegex{names: map[string]int{}}
	root := &perlNode{kind: perlAlternate}
	for _, pattern := range patterns {
		parser := &perlParser{text: pattern, regex: regex, flags: perlFlags{fold: options.fold}, before: regex.groups}
		tree, err := parser.alternation()
		if err == nil && parser.at < len(pattern) {
			err = fmt.Errorf("unmatched closing parenthesis")
		}
		if err == nil {
			err = regex.resolve(tree)
		}
		if err != nil {
			return nil, fmt.Errorf("-P: %s: %w", pattern, err)
		}
		root.subs = append(root.subs, tree)
	}
	if len(root.subs) == 1 {
		root = root.subs[0]
	}
	word := &perlNode{kind: perlSet, in: perlWord}
	switch {
	case options.line:
		root = &perlNode{kind: perlConcat, subs: []*perlNode{{kind: perlTextBegin}, root, {kind: perlTextEnd}}}
	case options.word:
		root = &perlNode{kind: perlConcat, subs: []*perlNode{{kind: perlBehind, negated: true, min: 1, max: 1, subs: []*perlNode{word}}, root,
			{kind: perlAhead, negated: true, subs: []*perlNode{word}}}}
	}
	regex.root, regex.prefix = root, perlPrefix(root)
	return regex, nil
}

// resolve gives each back-reference by name its number, and refuses one to a group there is none of.
func (r *perlRegex) resolve(node *perlNode) error {
	if node.kind == perlBackref {
		if node.name != "" {
			node.group = r.names[node.name]
		}
		if node.group < 1 || node.group > r.groups {
			return fmt.Errorf("reference to non-existent subpattern")
		}
	}
	for _, sub := range node.subs {
		if err := r.resolve(sub); err != nil {
			return err
		}
	}
	return nil
}

// perlPrefix is the characters a match of node begins with, past what takes no room.
func perlPrefix(node *perlNode) string {
	switch node.kind {
	case perlChar:
		if !node.fold {
			return string(node.char)
		}
	case perlGroup, perlAtomic:
		return perlPrefix(node.subs[0])
	case perlConcat:
		var prefix strings.Builder
		for _, sub := range node.subs {
			switch sub.kind {
			case perlBehind, perlKeep, perlWordEdge, perlTextBegin, perlBegin, perlEmpty:
				continue
			case perlChar:
				if !sub.fold {
					prefix.WriteRune(sub.char)
					continue
				}
			case perlGroup, perlAtomic, perlConcat:
				prefix.WriteString(perlPrefix(sub))
			}
			break
		}
		return prefix.String()
	}
	return ""
}

func (p *perlParser) alternation() (*perlNode, error) {
	flags := p.flags
	defer func() { p.flags = flags }()
	if p.depth++; p.depth > 200 {
		return nil, fmt.Errorf("parentheses are too deeply nested")
	}
	defer func() { p.depth-- }()
	var ways []*perlNode
	for {
		way, err := p.concat()
		if err != nil {
			return nil, err
		}
		ways = append(ways, way)
		if p.at >= len(p.text) || p.text[p.at] != '|' {
			break
		}
		p.at++
	}
	if len(ways) == 1 {
		return ways[0], nil
	}
	return &perlNode{kind: perlAlternate, subs: ways}, nil
}

func (p *perlParser) concat() (*perlNode, error) {
	node := &perlNode{kind: perlConcat}
	for {
		if _, _, width, err := p.count(); err != nil {
			return nil, err
		} else if width > 0 {
			return nil, errPerlRepeat
		}
		if p.at >= len(p.text) || p.text[p.at] == '|' || p.text[p.at] == ')' {
			break
		}
		atom, err := p.atom()
		if err != nil {
			return nil, err
		}
		if atom == nil {
			continue
		}
		if atom.kind == perlQuoted {
			// A count after \E is the last character's alone.
			last := len(atom.subs) - 1
			node.subs, atom = append(node.subs, atom.subs[:last]...), atom.subs[last]
		}
		if atom, err = p.quantified(atom); err != nil {
			return nil, err
		}
		node.subs = append(node.subs, atom)
	}
	return node, nil
}

// skipSpace passes over what (?x) leaves out: blanks, and a # to the end of its line.
func (p *perlParser) skipSpace() bool {
	switch c := p.text[p.at]; {
	case isCSpace(c):
		p.at++
	case c == '#':
		if end := strings.IndexByte(p.text[p.at:], '\n'); end >= 0 {
			p.at += end + 1
		} else {
			p.at = len(p.text)
		}
	default:
		return false
	}
	return true
}

func (p *perlParser) atom() (*perlNode, error) {
	char, size := utf8.DecodeRuneInString(p.text[p.at:])
	switch char {
	case '(':
		return p.group()
	case '[':
		return p.class()
	case '\\':
		return p.escape()
	}
	p.at += size
	switch char {
	case '.':
		all := p.flags.dotAll
		return &perlNode{kind: perlSet, in: func(c rune) bool { return all || c != '\n' }}, nil
	case '^':
		return &perlNode{kind: perlBegin, multiline: p.flags.multiline}, nil
	case '$':
		return &perlNode{kind: perlEnd, multiline: p.flags.multiline}, nil
	}
	return p.literal(char), nil
}

func (p *perlParser) literal(char rune) *perlNode {
	return &perlNode{kind: perlChar, char: char, fold: p.flags.fold && unicode.SimpleFold(char) != char}
}
