package runtime

// A for or a select with its body in braces, `for ((i=0;i<3;i++)) { echo $i; }`, which is bash's
// grammar's and older than do: busybox has not got it. The parser reads a loop's lines from a do
// to a done, so the group is given one on either side here, where a logical line is cut into the
// lines the parser reads, and what follows the brace, a redirection or a pipe, follows the done.

// parserLine is a line for the parser. given is one that is in no source, a do or a done.
type parserLine struct {
	text  string
	given bool
}

// loopLines is line as the parser's: itself, but where it is the braces a loop's header, the line
// before it or its own beginning, is waiting for.
func (scanner *syntaxScanner) loopLines(line string) []parserLine {
	waiting := scanner.loopWaits
	scanner.loopWaits = false
	if waiting {
		if body := loopBraceBody(line); body != nil {
			return body
		}
	}
	header, isLoop := loopHeaderIn(line)
	if !isLoop {
		return []parserLine{{text: line}}
	}
	if end := arithmeticHeaderEnd(header); end >= 0 {
		// `for ((...)) {`, where no separator stands before the brace.
		start := len(line) - len(header)
		if body := loopBraceBody(trimLogicalSegment(header[end:])); body != nil {
			return append([]parserLine{{text: trimLogicalSegment(line[:start+end])}}, body...)
		}
	}
	scanner.loopWaits = true
	return []parserLine{{text: line}}
}

// loopHeaderIn is what follows the for or the select that begins line, or begins after a pipe or
// another operator in it.
func loopHeaderIn(line string) (string, bool) {
	for _, keyword := range [...]string{"for", "select"} {
		if header, ok := compoundHeader(line, keyword); ok {
			return header, true
		}
	}
	if _, _, rest, ok := splitCompoundAfterPrefix(line); ok && rest != line {
		return loopHeaderIn(rest)
	}
	return "", false
}

// arithmeticHeaderEnd is where a `((init; condition; step))` that begins header ends, or -1.
func arithmeticHeaderEnd(header string) int {
	start := 0
	for start < len(header) && (header[start] == ' ' || header[start] == '\t') {
		start++
	}
	if start+1 >= len(header) || header[start] != '(' || header[start+1] != '(' {
		return -1
	}
	end := skipBalancedParens(header, start)
	if end > len(header) {
		return -1
	}
	return end
}

// loopBraceBody is a brace group as a loop's body, or nothing for a line that is not one.
func loopBraceBody(line string) []parserLine {
	if line == "" || !braceDelimiterAt(line, 0, '{') {
		return nil
	}
	end, err := matchingGroupEnd(line, 0, '{', false)
	if err != nil {
		return nil
	}
	closer := "done"
	if rest := trimLogicalSegment(line[end+1:]); rest != "" {
		closer += " " + rest
	}
	return []parserLine{{text: "do", given: true}, {text: line[:end+1]}, {text: closer, given: true}}
}
