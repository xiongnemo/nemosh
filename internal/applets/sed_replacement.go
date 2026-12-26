package applets

import "strings"

// sedReplacement is what s/// puts in a match's place, read once: text, and groups of the match.
type sedReplacement []sedReplacementPart

type sedReplacementPart struct {
	text string
	// group is the group to put here, 0 the whole match, when text is empty.
	group int
}

// parseSedReplacement reads a replacement.
//
//	&      the whole match, and \0 too, as busybox's do_subst_w_backrefs reads every \digit
//	\1     the first group
//	\&     a literal ampersand
//	\n \t  a newline, a tab
func parseSedReplacement(source string) sedReplacement {
	var parts sedReplacement
	var text strings.Builder
	group := func(number int) {
		if text.Len() > 0 {
			parts = append(parts, sedReplacementPart{text: text.String()})
			text.Reset()
		}
		parts = append(parts, sedReplacementPart{group: number})
	}
	for index := 0; index < len(source); index++ {
		char := source[index]
		switch {
		case char == '&':
			group(0)
		case char == '\\' && index+1 < len(source):
			index++
			switch next := source[index]; {
			case next >= '0' && next <= '9':
				group(int(next - '0'))
			case next == 'n':
				text.WriteByte('\n')
			case next == 't':
				text.WriteByte('\t')
			default:
				text.WriteByte(next)
			}
		default:
			text.WriteByte(char)
		}
	}
	if text.Len() > 0 {
		parts = append(parts, sedReplacementPart{text: text.String()})
	}
	return parts
}

// expand writes the replacement for match, which is in line. A group that took no part, or that the
// pattern has not got, is nothing.
func (r sedReplacement) expand(out *strings.Builder, line string, match []int) {
	for _, part := range r {
		if part.text != "" {
			out.WriteString(part.text)
			continue
		}
		if at := 2 * part.group; at < len(match) && match[at] >= 0 {
			out.WriteString(line[match[at]:match[at+1]])
		}
	}
}
