package applets

import (
	"unicode/utf8"
	"unsafe"
)

func (p *posixRegex) MatchString(text string) bool {
	if engine := p.engine(text); engine != nil {
		return engine.find(text, 0) != nil
	}
	if p.table.ready(p.re, text) {
		end := p.table.search(text, 0)
		p.table.busy.Unlock()
		if end != rxUnsaid {
			return end >= 0
		}
	}
	return p.re.MatchString(text)
}

func (p *posixRegex) Match(text []byte) bool {
	if len(text) == 0 {
		return p.MatchString("")
	}
	if p.program == nil && p.table == nil && (p.perl == nil || p.re != nil && isASCII(text)) {
		return p.re.Match(text)
	}
	// None of the matchers keeps what it is given.
	return p.MatchString(unsafe.String(&text[0], len(text)))
}

func (p *posixRegex) FindStringSubmatchIndex(text string) []int {
	if engine := p.engine(text); engine != nil {
		return engine.find(text, 0)
	}
	if found, said := p.tableFirst(text, true); said {
		return found
	}
	return p.re.FindStringSubmatchIndex(text)
}

func (p *posixRegex) FindStringIndex(text string) []int {
	if engine := p.engine(text); engine != nil {
		if found := engine.find(text, 0); found != nil {
			return found[:2]
		}
		return nil
	}
	if found, said := p.tableFirst(text, false); said {
		return found
	}
	return p.re.FindStringIndex(text)
}

func (p *posixRegex) FindAllStringSubmatchIndex(text string, count int) [][]int {
	if engine := p.engine(text); engine != nil {
		return engine.findAll(text, count)
	}
	if found, said := p.tableAll(text, count, true); said {
		return found
	}
	return p.re.FindAllStringSubmatchIndex(text, count)
}

func (p *posixRegex) FindAllStringIndex(text string, count int) [][]int {
	engine := p.engine(text)
	if engine == nil {
		if found, said := p.tableAll(text, count, false); said {
			return found
		}
		return p.re.FindAllStringIndex(text, count)
	}
	found := engine.findAll(text, count)
	for index := range found {
		found[index] = found[index][:2]
	}
	return found
}

// tableFirst is the first match as the table has it, its groups with it if they are wanted, and
// false where the table does not say.
func (p *posixRegex) tableFirst(text string, groups bool) ([]int, bool) {
	if !p.table.ready(p.re, text) {
		return nil, false
	}
	defer p.table.busy.Unlock()
	start, end := p.table.find(text, 0)
	if start < 0 {
		return nil, start == rxNowhere
	}
	if groups {
		return p.grouped(text, start, end)
	}
	return []int{start, end}, true
}

// tableAll is every match, or the first count of them, as regexp's All methods find them: an empty
// one right after another is none, and the next is looked for a character on.
func (p *posixRegex) tableAll(text string, count int, groups bool) ([][]int, bool) {
	if !p.table.ready(p.re, text) {
		return nil, false
	}
	defer p.table.busy.Unlock()
	var found [][]int
	var ends []int
	for at, last := 0, -1; at <= len(text) && (count < 0 || len(found) < count); {
		start, end := p.table.find(text, at)
		if start < 0 {
			if start == rxNowhere {
				break
			}
			return nil, false
		}
		counts := end != at || start != last
		if end == at {
			_, size := utf8.DecodeRuneInString(text[at:])
			at += max(size, 1)
		} else {
			at = end
		}
		last = end
		if found == nil && counts {
			found = make([][]int, 0, 8)
			if !groups {
				ends = make([]int, 0, 16)
			}
		}
		switch {
		case !counts:
		case groups:
			match, said := p.grouped(text, start, end)
			if !said {
				return nil, false
			}
			found = append(found, match)
		default:
			ends = append(ends, start, end)
			found = append(found, ends[len(ends)-2:len(ends):len(ends)])
		}
	}
	return found, true
}

// grouped is the match from start to end with its groups, which Go's is asked of the match alone:
// what is past it is left on where the pattern asks for the text's end, and a match past the
// beginning of a pattern that asks for that is not said.
func (p *posixRegex) grouped(text string, start, end int) ([]int, bool) {
	if p.re.NumSubexp() == 0 {
		return []int{start, end}, true
	}
	if p.table.begins && start > 0 {
		return nil, false
	}
	rest := text[start:end]
	if p.table.ends {
		rest = text[start:]
	}
	found := p.re.FindStringSubmatchIndex(rest)
	if found == nil || found[0] != 0 || found[1] != end-start {
		return nil, false
	}
	for index := range found {
		if found[index] >= 0 {
			found[index] += start
		}
	}
	return found, true
}
