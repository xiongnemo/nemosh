package markdown

import "strings"

// The parts of a link that an inline link and a link reference definition share: its label,
// its destination and its title.

type reference struct{ destination, title string }

// scanLinkLabel is the length of the label s starts with at at -- [, up to 999 characters
// with no unescaped bracket, ] -- or 0.
func scanLinkLabel(s string, at int) int {
	if at >= len(s) || s[at] != '[' {
		return 0
	}
	for i := at + 1; i < len(s) && i-at <= 1000; i++ {
		switch s[i] {
		case '\\':
			if i+1 < len(s) {
				i++
			}
		case '[':
			return 0
		case ']':
			return i + 1 - at
		}
	}
	return 0
}

// scanLinkDestination is the destination at at, unescaped, and where it ends: <...> with no
// line ending or unescaped < or > in it, or a run with no space or control character whose
// parentheses balance unless escaped.
func scanLinkDestination(s string, at int) (string, int, bool) {
	if at < len(s) && s[at] == '<' {
		for i := at + 1; i < len(s); i++ {
			switch s[i] {
			case '\\':
				if i+1 < len(s) && isASCIIPunctuation(s[i+1]) {
					i++
				}
			case '\n', '<':
				return "", at, false
			case '>':
				return unescapeString(s[at+1 : i]), i + 1, true
			}
		}
		return "", at, false
	}
	depth, i := 0, at
	for ; i < len(s); i++ {
		c := s[i]
		if c == '\\' && i+1 < len(s) && isASCIIPunctuation(s[i+1]) {
			i++
			continue
		}
		if c == '(' {
			depth++
		} else if c == ')' {
			if depth == 0 {
				break
			}
			depth--
		} else if c <= ' ' || c == 0x7f {
			break
		}
	}
	if i == at && (i >= len(s) || s[i] != ')') || depth != 0 {
		return "", at, false
	}
	return unescapeString(s[at:i]), i, true
}

// scanLinkTitle is the title at at, unescaped, in double quotes, single quotes or
// parentheses, and where it ends.
func scanLinkTitle(s string, at int) (string, int, bool) {
	if at >= len(s) {
		return "", at, false
	}
	closing := s[at]
	switch closing {
	case '"', '\'':
	case '(':
		closing = ')'
	default:
		return "", at, false
	}
	for i := at + 1; i < len(s); i++ {
		switch {
		case s[i] == '\\' && i+1 < len(s):
			i++
		case s[i] == closing:
			return unescapeString(s[at+1 : i]), i + 1, true
		case closing == ')' && s[i] == '(':
			return "", at, false
		}
	}
	return "", at, false
}

// skipSpaceAndNewline passes spaces and tabs, at most one line ending among them.
func skipSpaceAndNewline(s string, at int) int {
	newline := false
	for at < len(s) {
		switch s[at] {
		case ' ', '\t':
		case '\n':
			if newline {
				return at
			}
			newline = true
		default:
			return at
		}
		at++
	}
	return at
}

// parseReference reads the link reference definition s starts with into refs, the first of a
// label kept, and answers how much of s it was, or 0.
func parseReference(s string, refs map[string]reference) int {
	label := scanLinkLabel(s, 0)
	if label == 0 || label >= len(s) || s[label] != ':' {
		return 0
	}
	destination, at, ok := scanLinkDestination(s, skipSpaceAndNewline(s, label+1))
	if !ok {
		return 0
	}
	beforeTitle := at
	at = skipSpaceAndNewline(s, at)
	title, afterTitle, hasTitle := "", at, false
	if at != beforeTitle {
		title, afterTitle, hasTitle = scanLinkTitle(s, at)
	}
	end, atEnd := lineEnd(s, afterTitle)
	if hasTitle && !atEnd {
		title, hasTitle = "", false
		end, atEnd = lineEnd(s, beforeTitle)
	} else if !hasTitle {
		end, atEnd = lineEnd(s, beforeTitle)
	}
	if !atEnd {
		return 0
	}
	key := normalizeLabel(s[:label])
	if key == "" {
		return 0
	}
	if _, defined := refs[key]; !defined {
		refs[key] = reference{destination: destination, title: title}
	}
	return end
}

// lineEnd is the end of the line at at, past its ending, if nothing but spaces and tabs is
// left on it.
func lineEnd(s string, at int) (int, bool) {
	for at < len(s) && (s[at] == ' ' || s[at] == '\t') {
		at++
	}
	if at == len(s) {
		return at, true
	}
	return at + 1, s[at] == '\n'
}

// normalizeLabel is the key a label is matched by: its brackets and outer space gone, its
// inner runs of space one, and its case folded, ß and ẞ to ss as Unicode folds them.
func normalizeLabel(label string) string {
	inner := strings.Join(strings.Fields(label[1:len(label)-1]), " ")
	return strings.ToUpper(strings.ReplaceAll(strings.ToLower(inner), "ß", "ss"))
}

func isASCIIPunctuation(c byte) bool {
	return c >= '!' && c <= '/' || c >= ':' && c <= '@' || c >= '[' && c <= '`' || c >= '{' && c <= '~'
}

// unescapeString is s with its backslash escapes and entities decoded, as a destination, a
// title and an info string are.
func unescapeString(s string) string {
	if strings.IndexByte(s, '\\') < 0 && strings.IndexByte(s, '&') < 0 {
		return s
	}
	var out strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && isASCIIPunctuation(s[i+1]) {
			out.WriteByte(s[i+1])
			i++
			continue
		}
		if s[i] == '&' {
			if decoded, length := decodeEntity(s, i); length > 0 {
				out.WriteString(decoded)
				i += length - 1
				continue
			}
		}
		out.WriteByte(s[i])
	}
	return out.String()
}
