package applets

import (
	"fmt"
	"strings"
)

// quantified is atom with the count after it: greedy, lazy with a ?, and possessive, which gives nothing
// back, with a +.
func (p *perlParser) quantified(atom *perlNode) (*perlNode, error) {
	for p.at < len(p.text) {
		minimum, maximum, width := 0, -1, 1
		switch p.text[p.at] {
		case '*':
		case '+':
			minimum = 1
		case '?':
			maximum = 1
		case '{':
			var ok bool
			if minimum, maximum, width, ok = perlInterval(p.text[p.at:]); !ok {
				return atom, nil
			}
			if maximum >= 0 && maximum < minimum {
				return nil, fmt.Errorf("numbers out of order in {} quantifier")
			}
		default:
			return atom, nil
		}
		p.at += width
		repeat := &perlNode{kind: perlRepeat, subs: []*perlNode{atom}, min: minimum, max: maximum}
		atom = repeat
		if p.at < len(p.text) && p.text[p.at] == '?' {
			repeat.lazy = true
			p.at++
		} else if p.at < len(p.text) && p.text[p.at] == '+' {
			atom = &perlNode{kind: perlAtomic, subs: []*perlNode{repeat}}
			p.at++
		} else if p.at < len(p.text) && p.text[p.at] == '*' {
			return nil, fmt.Errorf("quantifier does not follow a repeatable item")
		}
	}
	return atom, nil
}

// perlInterval is {n}, {n,}, {,m} or {n,m}; a brace that begins none is a brace.
func perlInterval(text string) (int, int, int, bool) {
	end := strings.IndexByte(text, '}')
	if end < 0 {
		return 0, 0, 0, false
	}
	low, high, ranged := strings.Cut(text[1:end], ",")
	minimum, maximum := 0, -1
	var err error
	if low != "" {
		if minimum, err = xatouRange(low, 0, 65535); err != nil {
			return 0, 0, 0, false
		}
	}
	if !ranged {
		return minimum, minimum, end + 1, low != ""
	}
	if high != "" {
		if maximum, err = xatouRange(high, 0, 65535); err != nil {
			return 0, 0, 0, false
		}
	}
	return minimum, maximum, end + 1, low != "" || high != ""
}
