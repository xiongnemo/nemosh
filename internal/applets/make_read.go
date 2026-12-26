package applets

import (
	"strings"
)

// Reading a makefile's lines: joined where a newline is escaped, comments and the lines a
// conditional skips left out; see make.go.

// makeSource is a makefile being read. line counts the lines read, and shown is the one a message
// names, which while a rule's commands are read stays the rule's.
type makeSource struct {
	name, rest  string
	builtin     bool
	line, shown int
}

// logicalLine is the next line with the ones its escaped newlines join to it, which keep them,
// and a newline at its end whether the file has it or not.
func (s *makeSource) logicalLine() (string, bool) {
	if s.rest == "" {
		return "", false
	}
	var line strings.Builder
	for s.rest != "" {
		text, rest, _ := strings.Cut(s.rest, "\n")
		s.rest = rest
		s.line++
		text = strings.TrimSuffix(text, "\r")
		line.WriteString(text)
		line.WriteByte('\n')
		if !strings.HasSuffix(text, `\`) {
			break
		}
	}
	s.shown = s.line
	return line.String(), true
}

// readLine is the next line that says something. With command set, one that starts with a tab is
// a command, whose # is the shell's.
func (m *maker) readLine(source *makeSource, command bool) (string, bool, error) {
	for {
		line, more := source.logicalLine()
		if !more {
			return "", false, nil
		}
		if !m.posix {
			skipped, err := m.conditional(line)
			if err != nil {
				return "", false, err
			}
			if skipped {
				continue
			}
		}
		if command && line[0] == '\t' {
			return line, true, nil
		}
		text := strings.TrimLeft(line, " \t")
		if text == "\n" || line[0] == '#' || !m.posix && text[0] == '#' {
			continue
		}
		return line, true, nil
	}
}

// plainLine is a line that is no command's without its comment, each escaped newline and the
// blanks after it made one blank. A # in a macro expansion is no comment, nor one after a
// backslash, which goes.
func (m *maker) plainLine(line string) string {
	if m.posix {
		line, _, _ = strings.Cut(line, "#")
	}
	for from := 0; !m.posix; {
		at := findMakeByte(line[from:], '#')
		if at < 0 {
			break
		}
		at += from
		if at == from || line[at-1] != '\\' {
			line = line[:at]
			break
		}
		line = line[:at-1] + line[at:]
		from = at
	}
	return joinMakeLines(line, func(int) bool { return false })
}

// joinMakeLines ends line at its first newline that is not escaped. An escaped one becomes a
// blank, with the blanks after it; or where keep says so is kept, with its backslash, for the
// shell to read, the tab after it alone going.
func joinMakeLines(line string, keep func(at int) bool) string {
	var out strings.Builder
	for at := 0; at < len(line) && line[at] != '\n'; at++ {
		if line[at] != '\\' || at+1 == len(line) || line[at+1] != '\n' {
			out.WriteByte(line[at])
			continue
		}
		at++
		if keep(at - 1) {
			out.WriteString("\\\n")
			if at+1 < len(line) && line[at+1] == '\t' {
				at++
			}
			continue
		}
		out.WriteByte(' ')
		for at+1 < len(line) && strings.IndexByte(" \t\n\v\f\r", line[at+1]) >= 0 {
			at++
		}
	}
	return out.String()
}

// commandLine is a command's text as the shell gets it: an escaped newline is the shell's, except
// inside a macro expansion. POSIX has a # begin a comment here too.
func (m *maker) commandLine(line string) string {
	if at := strings.IndexByte(line, '#'); at >= 0 && m.posix && !m.pragma.commandComment {
		line = line[:at]
		m.warnf("comment in command removed: keep with pragma command_comment")
	}
	outside := make([]bool, len(line))
	for at := skipMakeMacro(line, 0); at < len(line); at = skipMakeMacro(line, at+1) {
		outside[at] = true
	}
	joined := joinMakeLines(line, func(at int) bool { return m.posix2017() || outside[at] })
	return strings.TrimLeft(joined, " \t\n\v\f\r")
}

// makeCondition is one ifdef's or ifeq's state: whether its lines are skipped now, whether one of
// its branches has been taken, and whether an else may still come.
type makeCondition struct{ skip, matched, awaitsElse bool }

const makeConditionDepth = 10

// conditional reads line as ifdef, ifndef, ifeq, ifneq, else or endif, and answers whether it is
// to be passed over: as one of those, or by one.
func (m *maker) conditional(line string) (bool, error) {
	skip := len(m.conditions) > 0 && m.conditions[len(m.conditions)-1].skip
	word, rest := makeFirstWord(m.plainLine(line))
	inner := true
	switch word {
	case "endif":
		if rest != "" {
			return false, m.failf("unexpected text")
		}
		if len(m.conditions) == 0 {
			return false, m.failf("unexpected endif")
		}
		m.conditions = m.conditions[:len(m.conditions)-1]
		return true, nil
	case "else":
		if len(m.conditions) == 0 || !m.conditions[len(m.conditions)-1].awaitsElse {
			return false, m.failf("unexpected else")
		}
		current := &m.conditions[len(m.conditions)-1]
		current.skip = current.matched
		if rest == "" {
			current.awaitsElse = false
			return true, nil
		}
		// `else ifeq`, which carries this one on.
		inner = false
		word, rest = makeFirstWord(rest)
	}
	var match bool
	var err error
	switch word {
	case "ifdef", "ifndef":
		match, err = m.macroHasValue(rest)
	case "ifeq", "ifneq":
		match, err = m.sameStrings(rest)
	default:
		if !inner {
			return false, m.failf("missing conditional")
		}
		return skip, nil
	}
	if err != nil {
		return false, err
	}
	if inner {
		if len(m.conditions) == makeConditionDepth {
			return false, m.failf("nesting too deep")
		}
		// Inside lines that are skipped, every branch is: it is as if one had been taken.
		m.conditions = append(m.conditions, makeCondition{skip: true, awaitsElse: true, matched: skip})
	}
	if current := &m.conditions[len(m.conditions)-1]; !current.matched {
		// busybox's reads on after an `else ifeq` that is false, whose lines are then taken.
		current.matched = match != strings.HasPrefix(word, "ifn")
		current.skip = !current.matched
	}
	return true, nil
}

// makeFirstWord is text's first word, and what follows it and the blanks after it.
func makeFirstWord(text string) (word, rest string) {
	text = strings.Trim(text, " \t")
	end := strings.IndexAny(text, " \t")
	if end < 0 {
		return text, ""
	}
	return text[:end], strings.TrimLeft(text[end:], " \t")
}

// macroHasValue is ifdef's question: a macro defined as nothing is not defined.
func (m *maker) macroHasValue(text string) (bool, error) {
	if text == "" || strings.ContainsAny(text, " \t") {
		return false, m.failf("invalid condition")
	}
	name, err := m.expand(text, false)
	if err != nil {
		return false, err
	}
	macro := m.macros[name]
	return macro != nil && macro.value != "", nil
}

// sameStrings is ifeq's: `(a,b)`, or two strings each in either quotes. The blanks around the
// comma are not compared, as GNU's, whose construct this is, does not compare them: `ifeq
// ($(OS), Windows_NT)` is how it is written.
func (m *maker) sameStrings(text string) (bool, error) {
	invalid := m.failf("invalid condition")
	if text == "" || strings.IndexByte("(\"'", text[0]) < 0 {
		return false, invalid
	}
	bracketed := text[0] == '('
	closing := text[0]
	if bracketed {
		closing = ','
	}
	end := findMakeByte(text[1:], closing)
	if end < 0 {
		return false, invalid
	}
	first, second := text[1:1+end], strings.TrimLeft(text[end+2:], " \t")
	if bracketed {
		first, closing = strings.TrimRight(first, " \t"), ')'
	} else {
		if second == "" || second[0] != '"' && second[0] != '\'' {
			return false, invalid
		}
		closing, second = second[0], second[1:]
	}
	if end = findMakeByte(second, closing); end < 0 {
		return false, invalid
	}
	if strings.Trim(second[end+1:], " \t") != "" {
		m.warnf("unexpected text")
	}
	left, err := m.expand(first, false)
	if err != nil {
		return false, err
	}
	right, err := m.expand(second[:end], false)
	return left == right, err
}
