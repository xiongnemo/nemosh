package markdown

import "strings"

// Raw HTML: where an HTML block starts and ends, the spec's seven conditions, and the tags,
// comments, instructions, declarations and CDATA an inline can be. By hand rather than by the
// spec's regular expressions, which would be compiled before the first use or on it.

// blockTagNames is condition 6's list, CommonMark 0.31.2's.
const blockTagNames = " address article aside base basefont blockquote body caption center col colgroup dd details dialog dir div dl dt fieldset figcaption figure footer form frame frameset h1 h2 h3 h4 h5 h6 head header hr html iframe legend li link main menu menuitem nav noframes ol optgroup option p param search section summary table tbody td tfoot th thead title tr track ul "

// htmlBlockStart is the condition, 1 to 7, an HTML block starting line meets, or 0.
func htmlBlockStart(line string) int {
	lower := strings.ToLower(line)
	for _, name := range [...]string{"script", "pre", "textarea", "style"} {
		if strings.HasPrefix(lower, "<"+name) && endsTagName(line, len(name)+1) {
			return 1
		}
	}
	switch {
	case strings.HasPrefix(line, "<!--"):
		return 2
	case strings.HasPrefix(line, "<?"):
		return 3
	case len(line) > 2 && line[1] == '!' && isASCIILetter(line[2]):
		return 4
	case strings.HasPrefix(line, "<![CDATA["):
		return 5
	}
	name := strings.TrimPrefix(lower[1:], "/")
	length := 0
	for length < len(name) && (isASCIILetter(name[length]) || name[length] >= '0' && name[length] <= '9') {
		length++
	}
	if length > 0 && strings.Contains(blockTagNames, " "+name[:length]+" ") {
		after := name[length:]
		if after == "" || after[0] == ' ' || after[0] == '\t' || after[0] == '>' || strings.HasPrefix(after, "/>") {
			return 6
		}
	}
	if end := scanTag(line, 0); end > 0 && strings.Trim(line[end:], " \t") == "" {
		return 7
	}
	return 0
}

// endsTagName is condition 1's: the name ends the line, or is followed by a space, a tab or >.
func endsTagName(line string, at int) bool {
	return at >= len(line) || line[at] == ' ' || line[at] == '\t' || line[at] == '>'
}

// htmlBlockEnds is whether line holds the end of a block of condition 1 to 5.
func htmlBlockEnds(kind int, line string) bool {
	switch kind {
	case 1:
		lower := strings.ToLower(line)
		return strings.Contains(lower, "</script>") || strings.Contains(lower, "</pre>") ||
			strings.Contains(lower, "</textarea>") || strings.Contains(lower, "</style>")
	case 2:
		return strings.Contains(line, "-->")
	case 3:
		return strings.Contains(line, "?>")
	case 4:
		return strings.Contains(line, ">")
	}
	return strings.Contains(line, "]]>")
}

// scanTag is the length of the open or closing tag s starts with at at, or 0.
func scanTag(s string, at int) int {
	i := at + 1
	if i < len(s) && s[i] == '/' {
		end := scanTagName(s, i+1)
		if end == 0 {
			return 0
		}
		end = skipSpace(s, end)
		if end < len(s) && s[end] == '>' {
			return end + 1 - at
		}
		return 0
	}
	i = scanTagName(s, i)
	if i == 0 {
		return 0
	}
	for {
		spaced := skipSpace(s, i)
		if spaced == i {
			break
		}
		next := scanAttribute(s, spaced)
		if next == 0 {
			i = spaced
			break
		}
		i = next
	}
	if strings.HasPrefix(s[i:], "/>") {
		return i + 2 - at
	}
	if i < len(s) && s[i] == '>' {
		return i + 1 - at
	}
	return 0
}

func scanTagName(s string, i int) int {
	if i >= len(s) || !isASCIILetter(s[i]) {
		return 0
	}
	for i < len(s) && (isASCIILetter(s[i]) || s[i] >= '0' && s[i] <= '9' || s[i] == '-') {
		i++
	}
	return i
}

// scanAttribute is the end of the attribute at i, a name and maybe = and a value, or 0.
func scanAttribute(s string, i int) int {
	if i >= len(s) || !(isASCIILetter(s[i]) || s[i] == '_' || s[i] == ':') {
		return 0
	}
	for i < len(s) && (isASCIILetter(s[i]) || s[i] >= '0' && s[i] <= '9' || strings.IndexByte(":._-", s[i]) >= 0) {
		i++
	}
	equals := skipSpace(s, i)
	if equals >= len(s) || s[equals] != '=' {
		return i
	}
	value := skipSpace(s, equals+1)
	if value >= len(s) {
		return 0
	}
	if quote := s[value]; quote == '"' || quote == '\'' {
		end := strings.IndexByte(s[value+1:], quote)
		if end < 0 {
			return 0
		}
		return value + end + 2
	}
	end := value
	for end < len(s) && s[end] > ' ' && strings.IndexByte("\"'=<>`", s[end]) < 0 {
		end++
	}
	if end == value {
		return 0
	}
	return end
}

func skipSpace(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n') {
		i++
	}
	return i
}

// scanInlineHTML is the length of the raw HTML s starts with at at: a tag, a comment, a
// processing instruction, a declaration or a CDATA section; or 0.
func scanInlineHTML(s string, at int) int {
	rest := s[at:]
	switch {
	case strings.HasPrefix(rest, "<!-->"):
		return 5
	case strings.HasPrefix(rest, "<!--->"):
		return 6
	case strings.HasPrefix(rest, "<!--"):
		return scanUntil(rest, 4, "-->")
	case strings.HasPrefix(rest, "<?"):
		return scanUntil(rest, 2, "?>")
	case strings.HasPrefix(rest, "<![CDATA["):
		return scanUntil(rest, 9, "]]>")
	case len(rest) > 2 && rest[1] == '!' && isASCIILetter(rest[2]):
		return scanUntil(rest, 2, ">")
	}
	return scanTag(s, at)
}

func scanUntil(s string, from int, end string) int {
	index := strings.Index(s[from:], end)
	if index < 0 {
		return 0
	}
	return from + index + len(end)
}

func isASCIILetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
