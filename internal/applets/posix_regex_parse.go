package applets

import (
	"strings"
	"unicode/utf8"
)

// POSIX regular expressions, basic and extended, as regcomp reads them in busybox-w32 and GNU's
// tools: a pattern is parsed to a tree here, which posix_regex.go gives to Go's RE2 or, for what
// RE2 cannot say, to the matcher in posix_regex_match.go.
//
// A basic expression used to be rewritten into Go's syntax character by character, and an extended
// one handed to Go as it was, since the two look alike. They are not: `grep -E '\<foo\>'` looked
// for the text <foo>, `[\\]` was a bracket never closed, `a{,3}` was itself, `a+?` was Perl's lazy
// plus, and `\d` a digit where it is a d.

type rxKind uint8

const (
	rxEmpty rxKind = iota
	rxLiteral
	rxAny
	rxClass
	rxGroup
	rxConcat
	rxAlternate
	rxRepeat
	rxBackref
	rxEdge
)

type rxNode struct {
	kind rxKind
	// char is a literal's character, utf8.RuneError for a byte that is none.
	char rune
	set  *rxSet
	subs []*rxNode
	// min and max are a repeat's counts, max -1 for no end.
	min, max int
	// group is a group's number, or the number of the one a back-reference repeats.
	group int
	// edge is ^ or $, or the character after the backslash in \< \> \b \B \` and \'.
	edge byte
}

// rxSet is a bracket expression: ranges, each a first and a last character.
type rxSet struct {
	ranges  []rune
	negated bool
}

// rxSyntax is what a pattern is written in.
type rxSyntax struct {
	extended bool
	// controls has sed's escapes, \n and \x41 among them, be characters in a bracket too, where to
	// regcomp a backslash is itself: sed turns them into characters before regcomp sees them.
	controls bool
	// awk has a backslash escape in a bracket whatever follows it.
	awk bool
	// braces has a { that begins no interval refused in an extended expression, as busybox-w32's
	// regcomp and bash's [[ =~ ]] refuse one, where GNU's grep, sed and awk read a brace.
	braces bool
}

type rxParser struct {
	rxSyntax
	text string
	at   int
	// before is how many groups come before this pattern's own, whose first is \1 to it.
	before, groups int
	// closed is which groups have ended, by number, and depth how many are open.
	closed map[int]bool
	depth  int
}

// parsePosixRegex parses one pattern, whose groups are numbered from before+1. It answers how many
// there are, before's included.
func parsePosixRegex(pattern string, syntax rxSyntax, before int) (*rxNode, int, error) {
	parser := &rxParser{rxSyntax: syntax, text: pattern, before: before, groups: before, closed: map[int]bool{}}
	tree, err := parser.alternation()
	if err != nil {
		return nil, 0, asBadRegex(pattern, err)
	}
	return tree, parser.groups, nil
}

// operator is whether the character here is op as an operator: bare in an extended expression, and
// after a backslash in a basic one.
func (p *rxParser) operator(op byte) bool {
	if p.extended {
		return p.at < len(p.text) && p.text[p.at] == op
	}
	return p.at+1 < len(p.text) && p.text[p.at] == '\\' && p.text[p.at+1] == op
}

func (p *rxParser) skipOperator() {
	p.at++
	if !p.extended {
		p.at++
	}
}

func (p *rxParser) alternation() (*rxNode, error) {
	var branches []*rxNode
	for {
		branch, err := p.branch()
		if err != nil {
			return nil, err
		}
		branches = append(branches, branch)
		if !p.operator('|') {
			break
		}
		p.skipOperator()
	}
	if len(branches) == 1 {
		return branches[0], nil
	}
	return &rxNode{kind: rxAlternate, subs: branches}, nil
}

// branch is what comes between two bars: pieces one after another.
func (p *rxParser) branch() (*rxNode, error) {
	branch := &rxNode{kind: rxConcat}
	for p.at < len(p.text) && !p.operator('|') {
		if p.operator(')') && (p.depth > 0 || !p.extended) {
			if p.depth == 0 {
				return nil, badRegex{reason: regexParen}
			}
			break
		}
		// start is where nothing comes before that could be repeated.
		start := len(branch.subs) == 0 || branch.subs[len(branch.subs)-1].is('^')
		atom, err := p.atom(start, len(branch.subs) == 0)
		if err == nil && !atom.is('^') {
			atom, err = p.repeats(atom)
		}
		if err != nil {
			return nil, err
		}
		branch.subs = append(branch.subs, atom)
	}
	switch len(branch.subs) {
	case 0:
		return &rxNode{kind: rxEmpty}, nil
	case 1:
		return branch.subs[0], nil
	}
	return branch, nil
}

func (n *rxNode) is(edge byte) bool { return n.kind == rxEdge && n.edge == edge }

// atom is one piece with nothing repeating it yet. start is where a repetition has nothing to
// repeat, which an extended expression is refused for and a basic one reads as the character;
// first is the very start of the branch, where a basic expression's ^ is an anchor.
func (p *rxParser) atom(start, first bool) (*rxNode, error) {
	if p.operator('(') {
		return p.group()
	}
	if start && (!p.extended || p.braces) && p.operator('{') || start && p.extended && strings.IndexByte("*+?", p.text[p.at]) >= 0 {
		return nil, badRegex{reason: regexPreceding}
	}
	switch char := p.text[p.at]; char {
	case '\\':
		return p.escape()
	case '[':
		return p.bracket()
	case '.':
		p.at++
		return &rxNode{kind: rxAny}, nil
	case '^':
		if p.extended || first {
			p.at++
			return &rxNode{kind: rxEdge, edge: '^'}, nil
		}
	case '$':
		p.at++
		if p.extended || p.at == len(p.text) || p.operator(')') || p.operator('|') {
			return &rxNode{kind: rxEdge, edge: '$'}, nil
		}
		return &rxNode{kind: rxLiteral, char: '$'}, nil
	}
	return p.literal(), nil
}

// literal is the character here as itself.
func (p *rxParser) literal() *rxNode {
	char, size := utf8.DecodeRuneInString(p.text[p.at:])
	p.at += size
	return &rxNode{kind: rxLiteral, char: char}
}

func (p *rxParser) group() (*rxNode, error) {
	p.skipOperator()
	p.groups++
	number := p.groups
	p.depth++
	body, err := p.alternation()
	if err != nil {
		return nil, err
	}
	if !p.operator(')') {
		return nil, badRegex{reason: regexParen}
	}
	p.skipOperator()
	p.depth--
	p.closed[number] = true
	return &rxNode{kind: rxGroup, group: number, subs: []*rxNode{body}}, nil
}

// repeats is atom with every repetition written after it: a**, a+* and a{2}{3} are each a
// repetition of the one before.
func (p *rxParser) repeats(atom *rxNode) (*rxNode, error) {
	for p.at < len(p.text) {
		least, most := 0, -1
		switch {
		case p.text[p.at] == '*':
			p.at++
		case p.operator('+'):
			least = 1
			p.skipOperator()
		case p.operator('?'):
			most = 1
			p.skipOperator()
		case p.operator('{'):
			var found bool
			var err error
			if least, most, found, err = p.interval(); err != nil || !found {
				return atom, err
			}
		default:
			return atom, nil
		}
		atom = &rxNode{kind: rxRepeat, min: least, max: most, subs: []*rxNode{atom}}
	}
	return atom, nil
}

// escape is a backslash and what follows it, outside a bracket.
func (p *rxParser) escape() (*rxNode, error) {
	if p.at+1 >= len(p.text) {
		return nil, badRegex{reason: regexBackslash}
	}
	char := p.text[p.at+1]
	switch char {
	case '<', '>', 'b', 'B', '`', '\'':
		p.at += 2
		return &rxNode{kind: rxEdge, edge: char}, nil
	case 'y':
		if p.awk {
			p.at += 2
			return &rxNode{kind: rxEdge, edge: 'b'}, nil
		}
	case 'w', 'W', 's', 'S':
		p.at += 2
		set := &rxSet{ranges: []rune{'0', '9', 'A', 'Z', '_', '_', 'a', 'z'}, negated: char == 'W' || char == 'S'}
		if char == 's' || char == 'S' {
			set.ranges = []rune{'\t', '\r', ' ', ' '}
		}
		return &rxNode{kind: rxClass, set: set}, nil
	case '1', '2', '3', '4', '5', '6', '7', '8', '9':
		if p.awk {
			break
		}
		number := p.before + int(char-'0')
		if !p.closed[number] {
			return nil, badRegex{reason: regexBackReference}
		}
		p.at += 2
		return &rxNode{kind: rxBackref, group: number}, nil
	}
	if value, size := p.control(p.text[p.at+1:]); size > 0 {
		p.at += 1 + size
		return &rxNode{kind: rxLiteral, char: value}, nil
	}
	p.at++
	return p.literal(), nil
}

// control is the character an escape without its backslash names, and how much of rest it is, 0 for
// none. \n, \t and \r are characters whoever reads the pattern, which regcomp leaves undefined.
func (p *rxParser) control(rest string) (rune, int) {
	if text, ok := sedControlEscapes(rest[0]); ok {
		return rune(text[0]), 1
	}
	if p.controls || p.awk {
		return numberedEscape(rest, p.awk)
	}
	return 0, 0
}
