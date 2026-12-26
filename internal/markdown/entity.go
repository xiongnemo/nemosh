package markdown

import (
	"strings"
	"unicode/utf8"
)

//go:generate go run ../../tools/entitytable

// entityEnd ends each record of entityTable. It is a byte UTF-8 never has, so no characters an
// entity stands for can hold it: &semi; stands for a semicolon and &NewLine; for a line feed.
const entityEnd = 0xFF

// decodeEntity is the character the entity reference at i names, and the reference's length,
// or 0: &#N; of up to seven digits, &#xH; of up to six, or &NAME; for a name HTML5 has. A
// number that is no character, 0 among them, is U+FFFD.
//
// A name is looked up in entityTable, generated from HTML's own list. Until 2026-12-26 it went
// through html.UnescapeString, whose table is built as a map, and the binary was 50 KB larger
// for it than for this one. That function also read a name without its semicolon, and the
// longest such name a longer one begins with, which CommonMark does not (`&notit;` is `&not`
// and "it;" to it), and it lacked &nLt; and &nGt;, whose characters are longer than their names.
func decodeEntity(s string, i int) (string, int) {
	end := i + 1
	if end < len(s) && s[end] == '#' {
		end++
		hex := end < len(s) && (s[end] == 'x' || s[end] == 'X')
		if hex {
			end++
		}
		digits, value := end, 0
		for end < len(s) && end-digits < 8 {
			digit := hexDigit(s[end])
			if digit < 0 || !hex && digit > 9 {
				break
			}
			if hex {
				value = value*16 + digit
			} else {
				value = value*10 + digit
			}
			end++
		}
		count := end - digits
		if count == 0 || hex && count > 6 || !hex && count > 7 || end >= len(s) || s[end] != ';' {
			return "", 0
		}
		r := rune(value)
		if value == 0 || !utf8.ValidRune(r) {
			r = utf8.RuneError
		}
		return string(r), end + 1 - i
	}
	// The longest name is 31 letters, CounterClockwiseContourIntegral.
	for end < len(s) && end-i <= 32 && (isASCIILetter(s[end]) || end > i+1 && s[end] >= '0' && s[end] <= '9') {
		end++
	}
	if end >= len(s) || s[end] != ';' {
		return "", 0
	}
	decoded, found := entityNamed(s[i+1 : end])
	if !found {
		return "", 0
	}
	return decoded, end + 1 - i
}

// entityNamed is what &name; stands for, found by halving entityTable's bytes: the record a cut
// falls in, which starts after the entityEnd before the cut, says which half the name is in.
func entityNamed(name string) (string, bool) {
	low, high := 0, len(entityTable)
	for low < high {
		start := strings.LastIndexByte(entityTable[:low+(high-low)/2], entityEnd) + 1
		end := start + strings.IndexByte(entityTable[start:], entityEnd)
		key, value, _ := strings.Cut(entityTable[start:end], ";")
		switch {
		case name < key:
			high = start
		case name > key:
			low = end + 1
		default:
			return value, true
		}
	}
	return "", false
}

func hexDigit(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}
