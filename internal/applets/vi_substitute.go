package applets

import (
	"strings"
	"unicode/utf8"
)

// :s/PATTERN/REPLACEMENT/FLAGS, busybox's: any character after the s is the delimiter, the pattern
// a basic regular expression as / takes one, an empty one the last search's, and \0 to \9 the
// match and its groups. vim's where they differ: & is the match and \& an ampersand, \r breaks
// the line there, the flags are g i and I -- busybox read only the first character, and its g
// matched ^ again wherever it resumed -- and a missing replacement is an empty one. The whole
// range is one change to undo.

// substitute is :s over lines first to last.
func (e *viEditor) substitute(first, last int, argument string) {
	delimiter, size := utf8.DecodeRuneInString(argument)
	if argument == "" || delimiter == '\\' || isViWord(delimiter) || delimiter == ' ' {
		e.say(true, ":s expression missing delimiters")
		return
	}
	pattern, rest := splitSearch(argument[size:], delimiter)
	replacement, flags := splitSearch(rest, delimiter)
	if pattern != "" {
		e.lastPattern, e.searchCompiled = pattern, nil
	}
	e.lastTo, e.lastFlags, e.substituted = replacement, flags, true
	e.replaceIn(first, last, replacement, flags)
}

// substituteAgain is & and :&, the last :s over again with the flags given, and with its own too when they
// begin with another &, :&&.
func (e *viEditor) substituteAgain(first, last int, flags string) {
	if !e.substituted {
		e.say(true, "No previous substitute")
		return
	}
	if rest, own := strings.CutPrefix(flags, "&"); own {
		flags = e.lastFlags + rest
	}
	e.lastFlags = flags
	e.replaceIn(first, last, e.lastTo, flags)
}

// replaceIn replaces what the last pattern matches in lines first to last.
func (e *viEditor) replaceIn(first, last int, replacement, flags string) {
	global, ignoreCase, confirm := false, e.ignoreCase, false
	for _, flag := range flags {
		switch flag {
		case 'g':
			global = true
		case 'i':
			ignoreCase = true
		case 'I':
			ignoreCase = false
		case 'c':
			confirm = true
		default:
			e.say(true, "Trailing characters: %s", flags)
			return
		}
	}
	if e.lastPattern == "" {
		e.say(true, "No previous search")
		return
	}
	re, err := compileSedPattern(e.lastPattern, false, rxOptions{fold: ignoreCase})
	if err != nil {
		e.say(true, ":s bad search pattern")
		return
	}
	if confirm && e.global.running {
		e.say(true, "the c flag is not implemented in :g")
		return
	}
	if confirm {
		e.startConfirm(re, replacement, global, first, last)
		return
	}
	count, changed, row := 0, 0, last-1
	for index := first - 1; index <= row; index++ {
		text, found := replaceMatches(re, string(e.lines[index]), replacement, global)
		if found == 0 {
			continue
		}
		pieces := strings.Split(text, "\n")
		lines := make([][]rune, len(pieces))
		for at, piece := range pieces {
			lines[at] = []rune(piece)
		}
		e.replaceLines(index, index+1, lines)
		index += len(lines) - 1
		row += len(lines) - 1
		count, changed = count+found, changed+1
		e.row = index
	}
	if e.global.running {
		// :g says what all of them came to.
		e.global.made, e.global.lines = e.global.made+count, e.global.lines+changed
		e.col = e.firstNonBlank(e.row)
		return
	}
	if count == 0 {
		e.say(true, "No match")
		return
	}
	e.col = e.firstNonBlank(e.row)
	if count > 1 {
		e.say(false, "%d substitutions on %d lines", count, changed)
	}
}

// replaceMatches is text with the first match of re, or each, replaced, and how many there were.
func replaceMatches(re *posixRegex, text, replacement string, global bool) (string, int) {
	limit := 1
	if global {
		limit = -1
	}
	matches := re.FindAllStringSubmatchIndex(text, limit)
	var out strings.Builder
	at := 0
	for _, match := range matches {
		out.WriteString(text[at:match[0]])
		expandReplacement(&out, replacement, text, match)
		at = match[1]
	}
	out.WriteString(text[at:])
	return out.String(), len(matches)
}

// expandReplacement writes replacement for one match: & and \0 the match, \1 to \9 its groups,
// \r and \n a line break, and a backslash before anything else that character.
func expandReplacement(out *strings.Builder, replacement, text string, match []int) {
	group := func(number int) {
		if 2*number+1 < len(match) && match[2*number] >= 0 {
			out.WriteString(text[match[2*number]:match[2*number+1]])
		}
	}
	for index := 0; index < len(replacement); index++ {
		switch char := replacement[index]; {
		case char == '&':
			group(0)
		case char == '\\' && index+1 < len(replacement):
			index++
			switch next := replacement[index]; {
			case next >= '0' && next <= '9':
				group(int(next - '0'))
			case next == 'r' || next == 'n':
				out.WriteByte('\n')
			default:
				out.WriteByte(next)
			}
		default:
			out.WriteByte(char)
		}
	}
}
