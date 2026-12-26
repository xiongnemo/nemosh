package runtime

import "strings"

// shopt patsub_replacement, bash 5.2's: in the replacement of `${name/pattern/replacement}` a & is
// the text that matched, `${s/world/[&]}`. What is quoted there, and what follows a backslash, is
// itself, and reaches here with a backslash before each & and backslash (matchedLiteral); an
// unquoted expansion's text is read as the word's own is, so r='\&' is a & too.

// matchedLiteral is quoted text as a replacement that stands for itself.
func matchedLiteral(text string) string {
	if !strings.ContainsAny(text, `&\`) {
		return text
	}
	return strings.NewReplacer(`\`, `\\`, `&`, `\&`).Replace(text)
}

// patternReplacement is a replacement as a function of what matched. between is the text around
// each & in it, one more than there are of them.
type patternReplacement struct{ between []string }

// newPatternReplacement reads a replacement, whose & is what matched when matched is set.
func newPatternReplacement(text string, matched bool) patternReplacement {
	if !matched || !strings.ContainsAny(text, `&\`) {
		return patternReplacement{between: []string{text}}
	}
	var between []string
	var piece strings.Builder
	for index := 0; index < len(text); index++ {
		switch char := text[index]; {
		case char == '\\' && index+1 < len(text) && (text[index+1] == '&' || text[index+1] == '\\'):
			index++
			piece.WriteByte(text[index])
		case char == '&':
			between = append(between, piece.String())
			piece.Reset()
		default:
			piece.WriteByte(char)
		}
	}
	return patternReplacement{between: append(between, piece.String())}
}

func (p patternReplacement) of(match string) string {
	if len(p.between) == 1 {
		return p.between[0]
	}
	return strings.Join(p.between, match)
}
