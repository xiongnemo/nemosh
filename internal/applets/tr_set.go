package applets

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// trRepeat is SET2's [c*n]: a character n times, or for [c*] as many as make SET2 as long as SET1.
type trRepeat struct {
	character rune
	count     int64
	// used is how much of the set the construct is.
	used int
}

// expandTrSet turns a set as written into the characters it names: characters, ranges, the POSIX
// classes, [=c=] for c, and in SET2, whose fill is how long SET1 is, [c*n] and [c*]. fill is -1 in
// SET1.
//
// A class was refused by name, which at least said so, but `tr '[:upper:]' '[:lower:]'` is how a
// script lowercases a string, and busybox has it. [=c=] was read as the characters it is made of,
// where busybox reads it, and [c*n] as busybox reads it, literally: `tr -cs A-Za-z '[\n*]'`, one word
// a line as it has been written since 1978, put a ] between the words. That one is POSIX's rather
// than busybox's.
func expandTrSet(set string, fill int) ([]rune, error) {
	var expanded []rune
	plain, filled, filler := 0, -1, rune(0)
	take := func(end int) {
		expanded = append(expanded, expandTrRanges(set[plain:end])...)
	}
	for at := 0; at < len(set); {
		if set[at] == '\\' {
			at += 2
			continue
		}
		if set[at] != '[' {
			at++
			continue
		}
		members, used, err := trBracket(set[at:])
		if err != nil {
			return nil, err
		}
		if used > 0 {
			take(at)
			expanded = append(expanded, members...)
			at += used
			plain = at
			continue
		}
		repeat, ok := trRepeated(set[at:])
		if !ok || fill < 0 {
			at++
			continue
		}
		take(at)
		at += repeat.used
		plain = at
		if repeat.count == 0 {
			if filled >= 0 {
				return nil, fmt.Errorf("only one [c*] repeat construct may appear in SET2")
			}
			filled, filler = len(expanded), repeat.character
			continue
		}
		for range min(repeat.count, int64(max(fill, 1))) {
			expanded = append(expanded, repeat.character)
		}
	}
	take(len(set))
	if filled < 0 {
		return expanded, nil
	}
	// One at least, for a SET1 that -c turned round is longer than it is written.
	middle := []rune(strings.Repeat(string(filler), max(fill-len(expanded), 1)))
	return append(append(append([]rune(nil), expanded[:filled]...), middle...), expanded[filled:]...), nil
}

// trBracket is the class or equivalence class set begins with, and how long it is, 0 for none.
func trBracket(set string) ([]rune, int, error) {
	if strings.HasPrefix(set, "[:") {
		end := strings.Index(set[2:], ":]")
		if end < 0 {
			return nil, 0, nil
		}
		name := set[2 : 2+end]
		class, ok := trClass(name)
		if !ok {
			return nil, 0, fmt.Errorf("unsupported tr class [:%s:]; it takes alnum alpha blank cntrl digit graph lower print punct space upper xdigit", name)
		}
		return class, end + 4, nil
	}
	if strings.HasPrefix(set, "[=") {
		character, size := utf8.DecodeRuneInString(set[2:])
		if size > 0 && strings.HasPrefix(set[2+size:], "=]") {
			return []rune{character}, size + 4, nil
		}
	}
	return nil, 0, nil
}

// trRepeated is the [c*n] set begins with: c a character or an escape, n decimal, or octal after a
// 0, and 0 or nothing for as many as are needed.
func trRepeated(set string) (trRepeat, bool) {
	at := 1
	if at < len(set) && set[at] == '\\' && at+1 < len(set) {
		at++
		if _, digits := trOctal(set[at:]); digits > 0 {
			at += digits
		} else {
			at++
		}
	} else {
		_, size := utf8.DecodeRuneInString(set[at:])
		at += size
	}
	if at >= len(set) || set[at] != '*' {
		return trRepeat{}, false
	}
	character, _ := utf8.DecodeRuneInString(unescapeTrSet(set[1:at]))
	end := strings.IndexByte(set[at:], ']')
	if end < 0 {
		return trRepeat{}, false
	}
	digits, base := set[at+1:at+end], 10
	if strings.HasPrefix(digits, "0") {
		base = 8
	}
	count := int64(0)
	if digits != "" {
		parsed, err := strconv.ParseInt(digits, base, 64)
		if err != nil || parsed < 0 {
			return trRepeat{}, false
		}
		count = parsed
	}
	return trRepeat{character: character, count: count, used: at + end + 1}, true
}
