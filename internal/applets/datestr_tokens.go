package applets

import (
	"strings"
	"time"
)

// The words of a GNU date, as parse-datetime.y's yylex and its tables read them.

type dateKind byte

const (
	dateEnd dateKind = iota
	// A number, one with a sign, and either with a fraction. The four stand first: see epoch.
	dateNumber
	dateSigned
	dateDecimal
	dateSignedDecimal
	dateMeridian
	dateMonth
	dateWeekday
	dateZone
	dateDayZone
	dateDST
	// dateUnit's value is y, m, d or s, and its digits how many of those it is: a week is 7 of d.
	dateUnit
	dateOrdinal
	dateShift
	dateAgo
	dateChar
)

// dateToken is a word or a number: digits is how many it was written with, and negative that a sign
// said so, which -0 does not show.
type dateToken struct {
	kind         dateKind
	value, nanos int64
	digits       int
	negative     bool
}

func (t dateToken) negated() dateToken {
	t.value = -t.value
	return t
}

// dateTokens reads the text whole. What is in parentheses is a comment, closed or not, a sign with no number after it
// is passed over, `17-Jun-1992`, and blanks may stand between a sign and its number.
func dateTokens(text string, now time.Time) ([]dateToken, bool) {
	var tokens []dateToken
	for index := 0; index < len(text); {
		switch char := text[index]; {
		case char == ' ' || char >= '\t' && char <= '\r':
			index++
		case char == '-' || char == '+' || isDecimalDigit(char):
			token, used, ok := dateNumeral(text[index:])
			if !ok {
				return nil, false
			}
			if index += used; token.kind != dateEnd {
				tokens = append(tokens, token)
			}
		case isASCIILetter(char):
			end := index
			for end < len(text) && (isASCIILetter(text[end]) || text[end] == '.') {
				end++
			}
			token, ok := dateWord(strings.ToLower(text[index:end]), now)
			if !ok {
				return nil, false
			}
			tokens, index = append(tokens, token), end
		case char == '(':
			depth := 0
			for ; index < len(text); index++ {
				if text[index] == '(' {
					depth++
				} else if text[index] == ')' {
					if depth--; depth == 0 {
						break
					}
				}
			}
			index++
		default:
			tokens = append(tokens, dateToken{kind: dateChar, value: int64(char)})
			index++
		}
	}
	return tokens, true
}

// dateNumeral reads a number and its sign, and answers with how much of the text they were.
func dateNumeral(text string) (dateToken, int, bool) {
	token, index := dateToken{kind: dateNumber}, 0
	if text[0] == '-' || text[0] == '+' {
		token.kind, token.negative = dateSigned, text[0] == '-'
		for index = 1; index < len(text) && (text[index] == ' ' || text[index] == '\t'); index++ {
		}
		if index == len(text) || !isDecimalDigit(text[index]) {
			return dateToken{}, index, true
		}
	}
	for ; index < len(text) && isDecimalDigit(text[index]); index++ {
		if token.digits++; token.digits > 18 {
			return token, 0, false
		}
		token.value = token.value*10 + int64(text[index]-'0')
	}
	if index+1 < len(text) && (text[index] == '.' || text[index] == ',') && isDecimalDigit(text[index+1]) {
		token.kind += dateDecimal - dateNumber
		scale := int64(100_000_000)
		for index++; index < len(text) && isDecimalDigit(text[index]); index++ {
			token.nanos += int64(text[index]-'0') * scale
			scale /= 10
		}
	}
	if token.negative {
		token.value, token.nanos = -token.value, -token.nanos
	}
	return token, index, true
}

func isASCIILetter(char byte) bool { return char|0x20 >= 'a' && char|0x20 <= 'z' }

// dateWord reads a word, in lower case.
func dateWord(word string, now time.Time) (dateToken, bool) {
	switch word {
	case "am", "a.m.":
		return dateToken{kind: dateMeridian}, true
	case "pm", "p.m.":
		return dateToken{kind: dateMeridian, value: 1}, true
	case "dst":
		return dateToken{kind: dateDST}, true
	case "tomorrow":
		return dateToken{kind: dateShift, value: 1}, true
	case "yesterday":
		return dateToken{kind: dateShift, value: -1}, true
	case "today", "now":
		return dateToken{kind: dateShift}, true
	case "ago":
		return dateToken{kind: dateAgo}, true
	case "last":
		return dateToken{kind: dateOrdinal, value: -1}, true
	case "this":
		return dateToken{kind: dateOrdinal}, true
	case "t":
		return dateToken{kind: dateChar, value: 'T'}, true
	}
	if token, ok := dateName(word); ok {
		return token, true
	}
	if token, ok := dateZoneNamed(word, now); ok {
		return token, true
	}
	if token, ok := dateUnitNamed(word); ok {
		return token, true
	}
	for index, ordinal := range [...]string{"next", "", "third", "fourth", "fifth", "sixth", "seventh", "eighth", "ninth", "tenth", "eleventh", "twelfth"} {
		if word == ordinal || index == 0 && word == "first" {
			return dateToken{kind: dateOrdinal, value: int64(index + 1)}, true
		}
	}
	return dateToken{}, false
}

// dateName is a month's name or a day's, or its first three letters, with a full stop or without.
func dateName(word string) (dateToken, bool) {
	short := ""
	if len(word) == 3 || len(word) == 4 && word[3] == '.' {
		short = word[:3]
	}
	switch word {
	case "sept":
		short = "sep"
	case "tues":
		short = "tue"
	case "wednes":
		short = "wed"
	case "thur", "thurs":
		short = "thu"
	}
	for index, name := range [...]string{"january", "february", "march", "april", "may", "june", "july", "august", "september", "october", "november", "december"} {
		if word == name || short == name[:3] {
			return dateToken{kind: dateMonth, value: int64(index + 1)}, true
		}
	}
	for index, name := range [...]string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"} {
		if word == name || short == name[:3] {
			return dateToken{kind: dateWeekday, value: int64(index)}, true
		}
	}
	return dateToken{}, false
}
