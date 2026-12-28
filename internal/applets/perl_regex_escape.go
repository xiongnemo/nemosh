package applets

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

func perlWord(c rune) bool {
	return c == '_' || unicode.IsLetter(c) || unicode.IsNumber(c) || unicode.Is(unicode.Mn, c)
}

// perlClassEscape is the set a letter after a backslash stands for, or nil. \d is 0 to 9 alone, as grep's
// is since 3.11.
func perlClassEscape(letter byte) func(rune) bool {
	switch letter {
	case 'd':
		return func(c rune) bool { return c >= '0' && c <= '9' }
	case 'w':
		return perlWord
	case 's':
		return func(c rune) bool { return c >= '\t' && c <= '\r' || c == ' ' || c > 0x7f && unicode.IsSpace(c) }
	case 'h':
		return func(c rune) bool { return c == ' ' || c == '\t' || c > 0x7f && unicode.Is(unicode.Zs, c) }
	case 'v':
		return func(c rune) bool { return c >= '\n' && c <= '\r' || c == 0x85 || c == 0x2028 || c == 0x2029 }
	case 'D', 'W', 'S', 'H', 'V':
		inside := perlClassEscape(letter | 0x20)
		return func(c rune) bool { return !inside(c) }
	case 'N':
		return func(c rune) bool { return c != '\n' }
	}
	return nil
}

// escape is a backslash and what it makes.
func (p *perlParser) escape() (*perlNode, error) {
	p.at++
	if p.at >= len(p.text) {
		return nil, fmt.Errorf(`\ at end of pattern`)
	}
	letter := p.text[p.at]
	if set := perlClassEscape(letter); set != nil {
		p.at++
		return &perlNode{kind: perlSet, in: set}, nil
	}
	simple := map[byte]perlKind{'A': perlTextBegin, 'z': perlTextEnd, 'Z': perlTextEndLine, 'b': perlWordEdge, 'B': perlWordEdge, 'K': perlKeep}
	if kind, ok := simple[letter]; ok {
		p.at++
		return &perlNode{kind: kind, negated: letter == 'B'}, nil
	}
	switch letter {
	case 'Q':
		text, _, _ := strings.Cut(p.text[p.at+1:], `\E`)
		p.at = min(p.at+1+len(text)+2, len(p.text))
		if text == "" {
			return nil, nil
		}
		node := &perlNode{kind: perlQuoted}
		for _, char := range text {
			node.subs = append(node.subs, p.literal(char))
		}
		return node, nil
	case 'E':
		p.at++
		return nil, nil
	case 'R':
		p.at++
		return &perlNode{kind: perlSet, in: perlClassEscape('v')}, nil
	case 'p', 'P':
		in, err := p.property()
		return &perlNode{kind: perlSet, in: in}, err
	case 'g', 'k':
		return p.namedReference(letter)
	case 'X', 'C', 'G':
		return nil, fmt.Errorf(`\%c is PCRE's, and this has not got it`, letter)
	}
	if letter >= '1' && letter <= '9' {
		end := p.at
		for end < len(p.text) && isDecimalDigit(p.text[end]) {
			end++
		}
		// \12 is group 12 when there are so many before it, and otherwise a character in octal.
		number, _ := strconv.Atoi(p.text[p.at:end])
		if number < 10 || number <= p.regex.groups-p.before {
			p.at = end
			return &perlNode{kind: perlBackref, group: p.before + number, fold: p.flags.fold}, nil
		}
	}
	char, err := p.character()
	if err != nil {
		return nil, err
	}
	return p.literal(char), nil
}

// namedReference is \g1, \g{1}, \g{-1}, \g{name}, \k<name>, \k{name} or \k'name'.
func (p *perlParser) namedReference(letter byte) (*perlNode, error) {
	rest := p.text[p.at+1:]
	name, width := "", 0
	for _, quote := range []string{"{}", "<>", "''"} {
		if strings.HasPrefix(rest, quote[:1]) {
			end := strings.IndexByte(rest[1:], quote[1])
			if end < 1 {
				return nil, fmt.Errorf("a name or a number is wanted after \\%c", letter)
			}
			name, width = rest[1:1+end], end+2
		}
	}
	if width == 0 && letter == 'g' {
		for width < len(rest) && (isDecimalDigit(rest[width]) || width == 0 && rest[width] == '-') {
			width++
		}
		name = rest[:width]
	}
	if name == "" || letter == 'g' && strings.HasPrefix(rest, "<") {
		return nil, fmt.Errorf("a name or a number is wanted after \\%c", letter)
	}
	p.at += 1 + width
	node := &perlNode{kind: perlBackref, fold: p.flags.fold}
	number, err := strconv.Atoi(name)
	switch {
	case err != nil || letter == 'k':
		node.name = name
	case number < 0:
		node.group = p.regex.groups + 1 + number
	default:
		node.group = p.before + number
	}
	return node, nil
}

// property is \pL, \p{Lu}, \p{Han} or \P of one, by Unicode's names.
func (p *perlParser) property() (func(rune) bool, error) {
	negated := p.text[p.at] == 'P'
	p.at++
	name, width := "", 1
	if strings.HasPrefix(p.text[p.at:], "{") {
		end := strings.IndexByte(p.text[p.at:], '}')
		if end < 0 {
			return nil, fmt.Errorf(`malformed \p or \P`)
		}
		name, width = p.text[p.at+1:p.at+end], end+1
	} else if p.at < len(p.text) {
		name = p.text[p.at : p.at+1]
	}
	p.at = min(p.at+width, len(p.text))
	if rest, found := strings.CutPrefix(name, "^"); found {
		name, negated = rest, !negated
	}
	table := unicode.Categories[name]
	if kind, script, found := strings.Cut(name, "="); found {
		switch strings.ToLower(kind) {
		case "script", "sc", "script_extensions", "scx":
			table = unicode.Scripts[script]
		}
	} else if table == nil {
		table = unicode.Scripts[name]
	}
	switch {
	case name == "L&", p.flags.fold && (name == "Lu" || name == "Ll" || name == "Lt"):
		return func(c rune) bool { return unicode.In(c, unicode.Lu, unicode.Ll, unicode.Lt) != negated }, nil
	case name == "Any":
		return func(rune) bool { return !negated }, nil
	case table == nil:
		return nil, fmt.Errorf(`unknown property name after \P or \p: %s`, name)
	}
	return func(c rune) bool { return unicode.Is(table, c) != negated }, nil
}

// character is the one an escape stands for, the backslash passed: a letter's control, \x41, \x{4e2d},
// \o{101}, \cA, octal, or itself.
func (p *perlParser) character() (rune, error) {
	char, size := utf8.DecodeRuneInString(p.text[p.at:])
	p.at += size
	switch char {
	case 'a':
		return '\a', nil
	case 'e':
		return 0x1b, nil
	case 'f':
		return '\f', nil
	case 'n':
		return '\n', nil
	case 'r':
		return '\r', nil
	case 't':
		return '\t', nil
	case 'c':
		if p.at >= len(p.text) {
			return 0, fmt.Errorf(`\c at end of pattern`)
		}
		p.at++
		return rune(p.text[p.at-1]&^0x20) ^ 0x40, nil
	case 'x', 'o':
		base, most := 16, 2
		if char == 'o' {
			base, most = 8, 3
		}
		rest := p.text[p.at:]
		if strings.HasPrefix(rest, "{") {
			end := strings.IndexByte(rest, '}')
			value, err := strconv.ParseUint(rest[1:max(end, 1)], base, 21)
			if end < 0 || err != nil {
				return 0, fmt.Errorf("character code point value in \\%c{} is too large or malformed", char)
			}
			p.at += end + 1
			return rune(value), nil
		}
		from := p.at
		value := p.digits(base, most)
		if p.at == from {
			return 0, fmt.Errorf("digits missing after \\%c", char)
		}
		return value, nil
	}
	if char >= '0' && char <= '7' {
		p.at--
		return p.digits(8, 3), nil
	}
	if char < utf8.RuneSelf && (char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9') {
		return 0, fmt.Errorf(`unrecognized character follows \: %c`, char)
	}
	return char, nil
}

func (p *perlParser) digits(base, most int) rune {
	value := 0
	for ; most > 0 && p.at < len(p.text); most-- {
		digit, err := strconv.ParseUint(p.text[p.at:p.at+1], base, 8)
		if err != nil {
			break
		}
		value = value*base + int(digit)
		p.at++
	}
	return rune(value)
}
