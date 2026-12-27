package applets

import (
	"strings"
	"unicode"
)

// sedReplacement is what s/// puts in a match's place, read once: text, groups of the match, and
// GNU's changes of case.
type sedReplacement []sedReplacementPart

type sedReplacementPart struct {
	text string
	// group is the group to put here, 0 the whole match, when text is empty and change is 0.
	group int
	// change is U, L, u, l or E.
	change byte
}

// parseSedReplacement reads a replacement.
//
//	&      the whole match, and \0 too, as busybox's do_subst_w_backrefs reads every \digit
//	\1     the first group
//	\&     a literal ampersand
//	\n \t  a newline, a tab
//
// With gnu set it has GNU sed's too: \U and \L put what follows in capitals or in small letters up to
// \E, \u and \l the next character alone, and \x41, \o101, \d065, \cA, \a, \f and \v are characters.
// busybox reads each as the letter, so `s/\w\+/\u&/` put a u before the word.
func parseSedReplacement(source string, gnu bool) sedReplacement {
	var parts sedReplacement
	var text strings.Builder
	part := func(next sedReplacementPart) {
		if text.Len() > 0 {
			parts = append(parts, sedReplacementPart{text: text.String()})
			text.Reset()
		}
		parts = append(parts, next)
	}
	for index := 0; index < len(source); index++ {
		char := source[index]
		if char == '&' {
			part(sedReplacementPart{group: 0})
			continue
		}
		if char != '\\' || index+1 == len(source) {
			text.WriteByte(char)
			continue
		}
		index++
		next := source[index]
		if isDecimalDigit(next) {
			part(sedReplacementPart{group: int(next - '0')})
			continue
		}
		if gnu && strings.IndexByte("ULulE", next) >= 0 {
			part(sedReplacementPart{change: next})
			continue
		}
		if next == 'n' || next == 't' {
			control, _ := sedControlEscapes(next)
			text.WriteString(control)
			continue
		}
		if gnu {
			if value, size := numberedEscape(source[index:], false); size > 0 {
				text.WriteByte(byte(value))
				index += size - 1
				continue
			}
		}
		text.WriteByte(next)
	}
	if text.Len() > 0 {
		parts = append(parts, sedReplacementPart{text: text.String()})
	}
	return parts
}

// wantsGroups says whether the replacement has a group of the match in it, and not the whole alone.
func (r sedReplacement) wantsGroups() bool {
	for _, part := range r {
		if part.group > 0 {
			return true
		}
	}
	return false
}

// expand writes the replacement for match, which is in line. A group that took no part, or that the
// pattern has not got, is nothing.
func (r sedReplacement) expand(out *strings.Builder, line string, match []int) {
	var held, once byte
	for _, part := range r {
		text := part.text
		switch part.change {
		case 'U', 'L':
			held = part.change
			continue
		case 'E':
			held = 0
			continue
		case 'u', 'l':
			once = part.change
			continue
		}
		if at := 2 * part.group; text == "" && at < len(match) && match[at] >= 0 {
			text = line[match[at]:match[at+1]]
		}
		if text != "" && (held != 0 || once != 0) {
			text = changeCase(text, held, once)
			once = 0
		}
		out.WriteString(text)
	}
}

// changeCase is text in capitals under held U or in small letters under L, its first character as
// once, u or l, says instead.
func changeCase(text string, held, once byte) string {
	first := true
	return strings.Map(func(char rune) rune {
		change := held
		if first && once != 0 {
			change = once
		}
		first = false
		switch change {
		case 'U', 'u':
			return unicode.ToUpper(char)
		case 'L', 'l':
			return unicode.ToLower(char)
		}
		return char
	}, text)
}
