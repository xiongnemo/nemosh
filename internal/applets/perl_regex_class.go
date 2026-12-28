package applets

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// class is [...]: characters, ranges, [:alpha:] and the escapes that are sets.
func (p *perlParser) class() (*perlNode, error) {
	p.at++
	negated := strings.HasPrefix(p.text[p.at:], "^")
	if negated {
		p.at++
	}
	var ranges []rune
	var sets []func(rune) bool
	for first := true; ; first = false {
		p.skipClassBlanks()
		if p.at >= len(p.text) {
			return nil, fmt.Errorf("missing terminating ] for character class")
		}
		rest := p.text[p.at:]
		if rest[0] == ']' && !first {
			p.at++
			break
		}
		if name, end := perlNamedClass(rest); end > 0 {
			in, err := perlPosixClass(name)
			if err != nil {
				return nil, err
			}
			sets, p.at = append(sets, in), p.at+end
			continue
		}
		low, set, err := p.classMember()
		if err != nil {
			return nil, err
		}
		if set != nil {
			sets = append(sets, set)
			continue
		}
		high := low
		p.skipClassBlanks()
		if rest := p.text[p.at:]; len(rest) > 1 && rest[0] == '-' && rest[1] != ']' {
			p.at++
			p.skipClassBlanks()
			if high, set, err = p.classMember(); err != nil {
				return nil, err
			}
			if set != nil {
				// [a-\d] is an a, a - and the digits.
				ranges, sets, high = append(ranges, '-', '-'), append(sets, set), low
			} else if high < low {
				return nil, fmt.Errorf("range out of order in character class")
			}
		}
		ranges = append(ranges, low, high)
	}
	fold := p.flags.fold
	inside := func(c rune) bool {
		for index := 0; index < len(ranges); index += 2 {
			if c >= ranges[index] && c <= ranges[index+1] {
				return true
			}
		}
		for _, in := range sets {
			if in(c) {
				return true
			}
		}
		return false
	}
	return &perlNode{kind: perlSet, in: func(c rune) bool {
		found := inside(c)
		for other := unicode.SimpleFold(c); fold && !found && other != c; other = unicode.SimpleFold(other) {
			found = inside(other)
		}
		return found != negated
	}}, nil
}

// skipClassBlanks passes over what (?xx) leaves out of a class.
func (p *perlParser) skipClassBlanks() {
	for p.flags.spacedClass && p.at < len(p.text) && (p.text[p.at] == ' ' || p.text[p.at] == '\t') {
		p.at++
	}
}

// classMember is one character of a class, or the set an escape in it is.
func (p *perlParser) classMember() (rune, func(rune) bool, error) {
	char, size := utf8.DecodeRuneInString(p.text[p.at:])
	p.at += size
	if char != '\\' || p.at >= len(p.text) {
		return char, nil, nil
	}
	switch letter := p.text[p.at]; {
	case letter == 'b':
		p.at++
		return '\b', nil, nil
	case letter == 'p' || letter == 'P':
		in, err := p.property()
		return 0, in, err
	case letter != 'N' && perlClassEscape(letter) != nil:
		p.at++
		return 0, perlClassEscape(letter), nil
	}
	char, err := p.character()
	return char, nil, err
}

func perlNamedClass(text string) (string, int) {
	if !strings.HasPrefix(text, "[:") {
		return "", 0
	}
	end := strings.Index(text[2:], ":]")
	if end < 0 {
		return "", 0
	}
	return text[2 : 2+end], end + 4
}

func perlPosixClass(name string) (func(rune) bool, error) {
	bare, negated := strings.CutPrefix(name, "^")
	in := map[string]func(rune) bool{
		"alpha": unicode.IsLetter, "digit": perlClassEscape('d'), "alnum": func(c rune) bool { return unicode.IsLetter(c) || unicode.IsNumber(c) },
		"lower": unicode.IsLower, "upper": unicode.IsUpper, "space": perlClassEscape('s'), "blank": perlClassEscape('h'),
		"punct": func(c rune) bool { return unicode.IsPunct(c) || c < utf8.RuneSelf && unicode.IsSymbol(c) }, "word": perlWord,
		"cntrl": unicode.IsControl, "graph": func(c rune) bool { return unicode.IsPrint(c) && c != ' ' }, "print": unicode.IsPrint,
		"xdigit": func(c rune) bool { return c < utf8.RuneSelf && strings.ContainsRune("0123456789abcdefABCDEF", c) },
		"ascii":  func(c rune) bool { return c < utf8.RuneSelf },
	}[bare]
	if in == nil {
		return nil, fmt.Errorf("unknown POSIX class name")
	}
	return func(c rune) bool { return in(c) != negated }, nil
}
