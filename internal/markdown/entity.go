package markdown

import (
	"html"
	"strings"
	"unicode/utf8"
)

// decodeEntity is the character the entity reference at i names, and the reference's length,
// or 0: &#N; of up to seven digits, &#xH; of up to six, or &NAME; for a name HTML5 has. A
// number that is no character, 0 among them, is U+FFFD.
//
// A name is looked up through html.UnescapeString, whose table of 2231 is built the first time
// it is asked, rather than through a copy of it here. That function also reads a name without
// its semicolon, and the longest such name a longer one begins with -- `&notin;` is one name,
// `&notit;` is `&not` and "it;" -- which CommonMark does not, so an answer ending with the
// semicolon was a shorter name's.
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
	for end < len(s) && end-i <= 32 && (isASCIILetter(s[end]) || end > i+1 && s[end] >= '0' && s[end] <= '9') {
		end++
	}
	if end-i-1 < 2 || end-i > 32 || end >= len(s) || s[end] != ';' {
		return "", 0
	}
	reference := s[i : end+1]
	decoded := html.UnescapeString(reference)
	if decoded == reference || strings.HasSuffix(decoded, ";") && reference != "&semi;" {
		return "", 0
	}
	return decoded, len(reference)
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
