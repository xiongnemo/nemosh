package applets

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// The two parts of a regular expression with a syntax of their own, a bracket expression and an
// interval, and the escapes that name a character by its number.

// bracket is `[...]` as regcomp reads one: a `]` first in it is a member, a backslash is itself, and
// [:alpha:], [.x.] and [=x=] are classes and characters by name.
func (p *rxParser) bracket() (*rxNode, error) {
	unmatched := badRegex{reason: unmatchedBracketReason(p.text)}
	set := &rxSet{}
	p.at++
	if strings.HasPrefix(p.text[p.at:], "^") {
		set.negated = true
		p.at++
	}
	for first := true; ; first = false {
		if p.at >= len(p.text) {
			return nil, unmatched
		}
		if p.text[p.at] == ']' && !first {
			p.at++
			return &rxNode{kind: rxClass, set: set}, nil
		}
		if strings.HasPrefix(p.text[p.at:], "[:") {
			name, ok := p.named(':')
			if !ok {
				return nil, unmatched
			}
			ranges, known := posixClass(name)
			if !known {
				return nil, badRegex{reason: regexClassName}
			}
			set.ranges = append(set.ranges, ranges...)
			continue
		}
		low, err := p.member()
		if err != nil {
			return nil, err
		}
		high := low
		// A - is a range between two members, and itself at the end.
		if rest := p.text[p.at:]; len(rest) > 1 && rest[0] == '-' && rest[1] != ']' {
			p.at++
			if high, err = p.member(); err != nil {
				return nil, err
			}
			if high < low {
				return nil, badRegex{reason: regexRange}
			}
		}
		set.ranges = append(set.ranges, low, high)
	}
}

// member is one character of a bracket.
func (p *rxParser) member() (rune, error) {
	rest := p.text[p.at:]
	if strings.HasPrefix(rest, "[.") || strings.HasPrefix(rest, "[=") {
		name, ok := p.named(rest[1])
		if !ok {
			return 0, badRegex{reason: unmatchedBracketReason(p.text)}
		}
		if utf8.RuneCountInString(name) != 1 {
			return 0, badRegex{reason: regexCollation}
		}
		char, _ := utf8.DecodeRuneInString(name)
		return char, nil
	}
	if len(rest) > 1 && rest[0] == '\\' && (p.controls || p.awk) {
		if value, size := p.control(rest[1:]); size > 0 {
			p.at += 1 + size
			return value, nil
		}
		// sed keeps a doubled backslash whole, which is one here either way.
		if p.awk || rest[1] == '\\' {
			p.at++
		}
	}
	char, size := utf8.DecodeRuneInString(p.text[p.at:])
	p.at += size
	return char, nil
}

// named reads `[:name:]` and its like, whose marks are around name.
func (p *rxParser) named(mark byte) (string, bool) {
	name, _, found := strings.Cut(p.text[p.at+2:], string([]byte{mark, ']'}))
	if !found {
		return "", false
	}
	p.at += len(name) + 4
	return name, true
}

// posixClass is a class's characters, in the C locale as Go has them.
func posixClass(name string) ([]rune, bool) {
	switch name {
	case "alpha":
		return []rune{'A', 'Z', 'a', 'z'}, true
	case "digit":
		return []rune{'0', '9'}, true
	case "alnum":
		return []rune{'0', '9', 'A', 'Z', 'a', 'z'}, true
	case "upper":
		return []rune{'A', 'Z'}, true
	case "lower":
		return []rune{'a', 'z'}, true
	case "space":
		return []rune{'\t', '\r', ' ', ' '}, true
	case "blank":
		return []rune{'\t', '\t', ' ', ' '}, true
	case "punct":
		return []rune{'!', '/', ':', '@', '[', '`', '{', '~'}, true
	case "print":
		return []rune{' ', '~'}, true
	case "graph":
		return []rune{'!', '~'}, true
	case "cntrl":
		return []rune{0, 0x1f, 0x7f, 0x7f}, true
	case "xdigit":
		return []rune{'0', '9', 'A', 'F', 'a', 'f'}, true
	}
	return nil, false
}

// maxInterval is the largest count Go's RE2 takes; regcomp's is 32767.
const maxInterval = 1000

// interval is `{n}`, `{n,}`, `{,m}` or `{n,m}` after an atom. A brace that opens none is itself in an
// extended expression, and in a basic one, where it was written `\{`, an error.
func (p *rxParser) interval() (least, most int, found bool, err error) {
	open, closer := p.at+1, "}"
	if !p.extended {
		open, closer = p.at+2, `\}`
	}
	inside, _, closed := strings.Cut(p.text[open:], closer)
	low, high, ranged := strings.Cut(inside, ",")
	if !closed || low == "" && !ranged || strings.Trim(low, "0123456789") != "" || strings.Trim(high, "0123456789") != "" {
		switch {
		case p.extended && !p.braces:
			return 0, 0, false, nil
		case !closed:
			return 0, 0, false, badRegex{reason: regexBrace}
		}
		return 0, 0, false, badRegex{reason: regexBraceContent}
	}
	p.at = open + len(inside) + len(closer)
	least, lowErr := strconv.Atoi("0" + low)
	most, highErr := strconv.Atoi("0" + high)
	switch {
	case !ranged:
		most = least
	case high == "":
		most = -1
	}
	if lowErr != nil || highErr != nil || most >= 0 && least > most || max(least, most) > maxInterval {
		return 0, 0, false, badRegex{reason: regexBraceContent}
	}
	return least, most, true, nil
}

// numberedEscape is the character \a, \f, \v, \cX, \dNNN, \oNNN or \xHH names, which GNU's sed reads
// in a pattern and in a replacement, or with awk set, awk's \NNN, \xHH and the rest of C's; rest is
// what follows the backslash. The size is 0 where it names none.
func numberedEscape(rest string, awk bool) (rune, int) {
	number := func(at, digits, base int) (rune, int) {
		end := at
		for end < len(rest) && end < at+digits {
			if value, digit := digitValue(rest[end]); !digit || value >= uint64(base) {
				break
			}
			end++
		}
		value, err := strconv.ParseUint(rest[at:end], base, 16)
		if err != nil {
			return 0, 0
		}
		return rune(value & 0xff), end
	}
	switch char := rest[0]; {
	case char == 'a':
		return '\a', 1
	case char == 'f':
		return '\f', 1
	case char == 'v':
		return '\v', 1
	case char == 'x':
		return number(1, 2, 16)
	case awk && char >= '0' && char <= '7':
		return number(0, 3, 8)
	case awk:
		return 0, 0
	case char == 'o':
		return number(1, 3, 8)
	case char == 'd':
		return number(1, 3, 10)
	case char == 'c' && len(rest) > 1:
		upper := rest[1]
		if upper >= 'a' && upper <= 'z' {
			upper -= 'a' - 'A'
		}
		return rune(upper ^ 0x40), 2
	}
	return 0, 0
}
