package applets

import (
	"fmt"
	"strings"
)

// group reads what a ( opens: a group with a number or a name as well, one with neither, a look before or
// after, an atomic one, options, or a comment, which is nothing.
func (p *perlParser) group() (*perlNode, error) {
	p.at++
	rest := p.text[p.at:]
	if !strings.HasPrefix(rest, "?") {
		if strings.HasPrefix(rest, "*") {
			return nil, fmt.Errorf("the verb (%s is PCRE's, and this has none", rest[:min(len(rest), 8)])
		}
		return p.capture("")
	}
	for _, look := range []struct {
		opens   string
		kind    perlKind
		negated bool
	}{{"?=", perlAhead, false}, {"?!", perlAhead, true}, {"?<=", perlBehind, false}, {"?<!", perlBehind, true}, {"?>", perlAtomic, false}} {
		if !strings.HasPrefix(rest, look.opens) {
			continue
		}
		p.at += len(look.opens)
		inside, err := p.closed()
		if err != nil {
			return nil, err
		}
		node := &perlNode{kind: look.kind, negated: look.negated, subs: []*perlNode{inside}}
		if look.kind == perlBehind {
			if node.min, node.max = perlLengths(inside); node.max < 0 {
				return nil, fmt.Errorf("lookbehind assertion is not fixed length")
			}
		}
		return node, nil
	}
	for _, named := range []struct{ opens, closes string }{{"?<", ">"}, {"?P<", ">"}, {"?'", "'"}} {
		if name, found := strings.CutPrefix(rest, named.opens); found {
			end := strings.Index(name, named.closes)
			if end < 1 {
				return nil, fmt.Errorf("subpattern name expected")
			}
			p.at += len(named.opens) + end + len(named.closes)
			return p.capture(name[:end])
		}
	}
	if name, found := strings.CutPrefix(rest, "?P="); found {
		end := strings.IndexByte(name, ')')
		if end < 1 {
			return nil, fmt.Errorf("subpattern name expected")
		}
		p.at += len("?P=") + end + 1
		return &perlNode{kind: perlBackref, name: name[:end], fold: p.flags.fold}, nil
	}
	if strings.HasPrefix(rest, "?#") {
		end := strings.IndexByte(rest, ')')
		if end < 0 {
			return nil, fmt.Errorf("missing ) after (?# comment")
		}
		p.at += end + 1
		return nil, nil
	}
	return p.optioned(rest[1:])
}

// optioned is (?flags), for the rest of the group it is in, or (?flags:...), for its own.
func (p *perlParser) optioned(rest string) (*perlNode, error) {
	flags, on := p.flags, true
	for index := range len(rest) {
		switch rest[index] {
		case 'i':
			flags.fold = on
		case 'm':
			flags.multiline = on
		case 's':
			flags.dotAll = on
		case 'x':
			flags.spaced, flags.spacedClass = on, on && index > 0 && rest[index-1] == 'x'
		case '-':
			on = false
		case ')':
			p.at += index + 2
			p.flags = flags
			return nil, nil
		case ':':
			p.at += index + 2
			before := p.flags
			p.flags = flags
			inside, err := p.closed()
			p.flags = before
			return inside, err
		default:
			return nil, fmt.Errorf("(?%c is PCRE's, and this has not got it", rest[index])
		}
	}
	return nil, fmt.Errorf("missing closing parenthesis")
}

func (p *perlParser) capture(name string) (*perlNode, error) {
	p.regex.groups++
	number := p.regex.groups
	if name != "" {
		if isDecimalDigit(name[0]) {
			return nil, perlInvalid("subpattern name must start with a non-digit")
		}
		if p.regex.names[name] > p.before {
			return nil, perlInvalid("two named subpatterns have the same name")
		}
		p.regex.names[name] = number
	}
	inside, err := p.closed()
	if err != nil {
		return nil, err
	}
	return &perlNode{kind: perlGroup, group: number, subs: []*perlNode{inside}}, nil
}

// closed is what is up to the ) that closes a group.
func (p *perlParser) closed() (*perlNode, error) {
	inside, err := p.alternation()
	if err != nil {
		return nil, err
	}
	if p.at >= len(p.text) {
		return nil, fmt.Errorf("missing closing parenthesis")
	}
	p.at++
	return inside, nil
}

// perlLengths are the fewest and the most characters a node takes, the most -1 for no end.
func perlLengths(node *perlNode) (int, int) {
	switch node.kind {
	case perlChar, perlSet:
		return 1, 1
	case perlBackref:
		return 0, -1
	case perlGroup, perlAtomic:
		return perlLengths(node.subs[0])
	case perlConcat:
		fewest, most := 0, 0
		for _, sub := range node.subs {
			low, high := perlLengths(sub)
			fewest += low
			if most >= 0 {
				most += high
			}
			if high < 0 {
				most = -1
			}
		}
		return fewest, most
	case perlAlternate:
		fewest, most := perlLengths(node.subs[0])
		for _, sub := range node.subs[1:] {
			low, high := perlLengths(sub)
			fewest = min(fewest, low)
			if most >= 0 {
				most = max(most, high)
			}
			if high < 0 {
				most = -1
			}
		}
		return fewest, most
	case perlRepeat:
		low, high := perlLengths(node.subs[0])
		if node.max < 0 || high < 0 {
			return low * node.min, -1
		}
		return low * node.min, high * node.max
	}
	return 0, 0
}
