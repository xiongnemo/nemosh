package applets

import (
	"errors"
	"regexp"
	"regexp/syntax"
	"strings"
)

// compileGrepPerl is -P's patterns, by RE2 for what it reads of Perl's syntax and by perl_regex.go for the
// rest: a look before or after, \K, a back-reference, an atomic group. Those were refused, and
// `grep -oP '(?<=id=)\d+'` and `grep -oP 'id=\K\d+'` are how a script takes a value out of a line.
//
// RE2 reads a line once whatever the pattern, so it is the one that matches wherever both can: in a line
// that is all ASCII, a letter being a letter to either there. -w is the other's alone, whose edges take
// no room.
func compileGrepPerl(patterns []string, options rxOptions) (*posixRegex, error) {
	perl, perlErr := compilePerl(patterns, options)
	parts := make([]string, len(patterns))
	// Each is read by itself first: in brackets of its own `a)|(b`, which is no pattern, is one.
	var alone error
	zeroed := false
	for index, pattern := range patterns {
		if _, err := syntax.Parse(pattern, syntax.Perl); err != nil {
			alone = err
		}
		zeroed = zeroed || hasZeroedCount(pattern)
		parts[index] = "(?:" + pattern + ")"
	}
	joined := strings.Join(parts, "|")
	if options.line {
		joined = "^(?:" + joined + ")$"
	}
	if options.fold {
		joined = "(?i)" + joined
	}
	re, err := regexp.Compile(joined)
	if err != nil || alone != nil || zeroed || options.word {
		re = nil
	}
	// What only RE2 reads, \C say, is not RE2's own to be read here: a refusal is PCRE's word for it.
	if perlErr != nil && (re == nil || options.word) {
		return nil, perlErr
	}
	if perlErr != nil {
		perl = nil
	}
	return &posixRegex{re: re, perl: perl}, nil
}

// hasZeroedCount is whether a pattern may have a count with a zero before it, `\d{02}`, which RE2 reads as
// the text it is and PCRE as 2.
func hasZeroedCount(pattern string) bool {
	for at := range max(len(pattern)-2, 0) {
		if (pattern[at] == '{' || pattern[at] == ',') && pattern[at+1] == '0' && isASCIIDigit(pattern[at+2]) {
			return true
		}
	}
	return false
}

// gaveUp is the failure to say of a -P pattern that went back over a line too often to answer for it.
func (p *posixRegex) gaveUp() error {
	if p.perl != nil && p.perl.stopped {
		return errors.New("exceeded the backtracking limit of a -P pattern")
	}
	return nil
}
