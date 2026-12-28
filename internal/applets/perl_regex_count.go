package applets

import (
	"fmt"
	"strconv"
	"strings"
)

// perlInvalid is what PCRE refuses and RE2 may not, so that its refusal is the answer whatever RE2 says.
type perlInvalid string

func (e perlInvalid) Error() string { return string(e) }

// errPerlRepeat is a count of what cannot be repeated: nothing, an edge of the text, another count.
const errPerlRepeat = perlInvalid("quantifier does not follow a repeatable item")

// quantified is atom with the count after it: greedy, lazy with a ?, and possessive, which gives nothing
// back, with a +.
func (p *perlParser) quantified(atom *perlNode) (*perlNode, error) {
	minimum, maximum, width, err := p.count()
	if err != nil || width == 0 {
		return atom, err
	}
	if atom.kind >= perlBegin && atom.kind <= perlKeep {
		return nil, errPerlRepeat
	}
	if maximum >= 0 && maximum < minimum {
		return nil, fmt.Errorf("numbers out of order in {} quantifier")
	}
	p.at += width
	repeat := &perlNode{kind: perlRepeat, subs: []*perlNode{atom}, min: minimum, max: maximum}
	atom = repeat
	switch rest := p.text[p.at:]; {
	case strings.HasPrefix(rest, "?"):
		repeat.lazy = true
		p.at++
	case strings.HasPrefix(rest, "+"):
		atom = &perlNode{kind: perlAtomic, subs: []*perlNode{repeat}}
		p.at++
	}
	if _, _, width, err := p.count(); err != nil || width > 0 {
		return nil, errPerlRepeat
	}
	return atom, nil
}

// count is the count that is next, past what is nothing, and how long it is, 0 for none.
func (p *perlParser) count() (minimum, maximum, width int, err error) {
	p.skipNothing()
	switch rest := p.text[p.at:]; {
	case strings.HasPrefix(rest, "*"):
		return 0, -1, 1, nil
	case strings.HasPrefix(rest, "+"):
		return 1, -1, 1, nil
	case strings.HasPrefix(rest, "?"):
		return 0, 1, 1, nil
	case strings.HasPrefix(rest, "{"):
		return perlInterval(rest)
	}
	return 0, 0, 0, nil
}

// skipNothing passes over comments, and under (?x) what that leaves out.
func (p *perlParser) skipNothing() {
	for p.at < len(p.text) {
		if p.flags.spaced && p.skipSpace() {
			continue
		}
		end := strings.IndexByte(p.text[p.at:], ')')
		if end < 0 || !strings.HasPrefix(p.text[p.at:], "(?#") {
			return
		}
		p.at += end + 1
	}
}

// perlInterval is {n}, {n,}, {,m} or {n,m}, blanks beside its numbers, as PCRE2 reads one from 10.43 on. Its
// width is 0 for a brace that begins none, which is a brace.
func perlInterval(text string) (minimum, maximum, width int, err error) {
	end := strings.IndexByte(text, '}')
	if end < 0 {
		return 0, 0, 0, nil
	}
	low, high, ranged := strings.Cut(text[1:end], ",")
	low, high = strings.Trim(low, " \t"), strings.Trim(high, " \t")
	if low+high == "" || strings.Trim(low+high, "0123456789") != "" {
		return 0, 0, 0, nil
	}
	number := func(digits string, none int) int {
		if digits == "" {
			return none
		}
		value, failed := strconv.Atoi(digits)
		if failed != nil || value > 65535 {
			err = fmt.Errorf("number too big in {} quantifier")
		}
		return value
	}
	minimum, maximum = number(low, 0), number(high, -1)
	if !ranged {
		maximum = minimum
	}
	return minimum, maximum, end + 1, err
}

// hasPCRECount is whether a pattern may have a count that RE2 reads as the text it is: `\d{02}`, `a{,3}`,
// `a{ 1, 3 }`.
func hasPCRECount(pattern string) bool {
	for at := range len(pattern) {
		if pattern[at] != '{' {
			continue
		}
		minimum, maximum, width, err := perlInterval(pattern[at:])
		if err != nil {
			return true
		}
		plain := "{" + strconv.Itoa(minimum) + "}"
		if text := pattern[at : at+width]; strings.Contains(text, ",") {
			plain = "{" + strconv.Itoa(minimum) + ",}"
			if maximum >= 0 {
				plain = "{" + strconv.Itoa(minimum) + "," + strconv.Itoa(maximum) + "}"
			}
		}
		if width > 0 && pattern[at:at+width] != plain {
			return true
		}
	}
	return false
}
