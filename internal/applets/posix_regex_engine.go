package applets

import "unicode/utf8"

// rxEngine is one of the matchers here, where Go's will not do.
type rxEngine interface {
	find(text string, from int) []int
	findAll(text string, count int) [][]int
}

// engine is what matches text, or nil for re.
func (p *posixRegex) engine(text string) rxEngine {
	switch {
	case p.program != nil:
		return p.program
	case p.perl != nil && (p.re == nil || !isASCIIText(text)):
		return p.perl
	}
	return nil
}

func isASCIIText(text string) bool {
	for index := range len(text) {
		if text[index] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}
