package applets

import (
	"errors"
	"io/fs"
	"strings"
)

// A makefile's lines as macros, rules and includes; see make.go.

const makeIncludeDepth = 16

// parse reads a makefile into names, rules and macros.
func (m *maker) parse(source *makeSource, depth int) error {
	outer := m.source
	m.source = source
	defer func() { m.source = outer }()
	conditions := len(m.conditions)
	line, more, err := m.readLine(source, false)
	for ; more && err == nil; source.shown = source.line {
		var next string
		if next, more, err = m.parseLine(source, line, depth); err != nil {
			return err
		}
		if next == "" {
			next, more, err = m.readLine(source, false)
		}
		line = next
		if !m.seenFirst && !source.builtin {
			// .POSIX first in the first makefile is what asks for POSIX's rules alone.
			if m.names[".POSIX"] != nil {
				m.environ["PDPMAKE_POSIXLY_CORRECT"] = ""
				m.posix = true
			}
			m.seenFirst = true
		}
	}
	if err == nil && len(m.conditions) != conditions {
		err = m.failf("invalid conditional")
	}
	return err
}

// parseLine takes one line, and gives back the next when reading a rule's commands has read it.
func (m *maker) parseLine(source *makeSource, raw string, depth int) (next string, more bool, err error) {
	line := m.plainLine(raw)
	start := line
	if !m.posix {
		start = strings.TrimLeft(line, " \t")
	}
	optional := !m.posix2017() && strings.HasPrefix(start, "-")
	if optional {
		start = start[1:]
	}
	if files, found := strings.CutPrefix(start, "include"); found && files != "" && (files[0] == ' ' || files[0] == '\t') {
		return "", true, m.include(files, optional, depth)
	}
	if m.posix2017() && strings.HasPrefix(line, "\t") {
		return "", true, m.failf("command not allowed here")
	}
	if findMakeByte(line, '=') >= 0 {
		if defined, err := m.parseMacro(source, line); defined || err != nil {
			return "", true, err
		}
	}
	return m.parseRule(source, line, raw)
}

// include reads the makefiles named, making each first if there is a rule for it.
func (m *maker) include(text string, optional bool, depth int) error {
	if depth > makeIncludeDepth {
		return m.failf("too many includes")
	}
	text, err := m.expand(text, false)
	if err != nil {
		return err
	}
	names := makeWords(text)
	if m.posix2017() && len(names) != 1 {
		return m.failf("one include file per line")
	}
	if m.posix && len(names) == 0 {
		return m.failf("no include file")
	}
	for _, name := range names {
		if !m.posix2017() {
			wanted, err := m.intern(name)
			if err != nil {
				return err
			}
			m.including = true
			_, err = m.make(wanted, 1)
			m.including = false
			if err != nil {
				return err
			}
		}
		data, err := m.readFile(name)
		if err != nil {
			if optional && errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return m.failf("can't open include file '%s'", name)
		}
		if err := m.parse(&makeSource{name: name, rest: data}, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// makeAssignment is how `=` is written, `:=` with one to three colons and `+=`, `?=`, `!=`, taken
// off the end of the name before it. POSIX 2017 has `=` alone, and POSIX no `:=`.
func (m *maker) makeAssignment(name string) (string, string) {
	if m.posix2017() || len(name) < 2 {
		return name, "="
	}
	for _, operator := range []string{":::", "::", ":", "+", "?", "!"} {
		if operator == ":" && m.posix {
			continue
		}
		if rest, found := strings.CutSuffix(name, operator); found && rest != "" {
			return rest, operator + "="
		}
	}
	return name, "="
}

// parseMacro reads line as a macro's definition, or says it is none: a target rule may have a `=`
// in the command after its `;`.
func (m *maker) parseMacro(source *makeSource, line string) (bool, error) {
	equals := findMakeByte(line, '=')
	left, operator := m.makeAssignment(line[:equals])
	value := strings.TrimLeft(line[equals+1:], " \t")
	left, err := m.expand(left, false)
	if err != nil {
		return false, err
	}
	names := makeWords(left)
	if len(names) > 0 {
		if colon := strings.IndexByte(names[0], ':'); colon >= 0 && strings.Contains(names[0][colon:], ";") {
			return false, nil
		}
	}
	if len(names) != 1 {
		return false, m.failf("invalid macro assignment")
	}
	name := names[0]
	macro := m.macros[name]
	immediate := false
	switch operator {
	case ":=", "::=":
		value, err = m.expand(value, false)
		immediate = true
	case ":::=":
		value, err = m.expand(value, true)
	case "?=":
		if macro != nil {
			return true, nil
		}
	case "+=":
		if macro != nil && macro.immediate {
			value, err = m.expand(value, false)
			immediate = true
		}
		if macro != nil && macro.value != "" {
			value = macro.value + " " + value
		}
	case "!=":
		if value, err = m.expand(value, false); err == nil {
			value, err = m.commandOutput(value)
		}
	}
	if err != nil {
		return true, err
	}
	level := makeFromFile
	if m.environmentWins || source.builtin {
		level = makeBuiltin
	}
	return true, m.defineMacro(name, value, level, immediate)
}

// findMakeColon is where a rule's colon is: the first that is no drive's, `C:/dir`.
func (m *maker) findMakeColon(text string) int {
	for from := 0; ; {
		at := strings.IndexByte(text[from:], ':')
		if at < 0 {
			return -1
		}
		at += from
		drive := at > 0 && makeLetter(text[at-1]) && at+1 < len(text) && text[at+1] == '/'
		if !drive || m.posix && !m.pragma.windows {
			return at
		}
		from = at + 1
	}
}

// parseRule reads `target: prerequisites`, with a command after a `;` or on the lines that begin
// with a tab.
func (m *maker) parseRule(source *makeSource, line, raw string) (next string, more bool, err error) {
	if strings.HasPrefix(line, "\t") {
		return "", true, m.failf("command not allowed here")
	}
	expanded, err := m.expand(line, false)
	if err != nil {
		return "", true, err
	}
	colon := m.findMakeColon(expanded)
	if colon < 0 {
		return "", true, m.failf("expected separator")
	}
	targets, needed := expanded[:colon], expanded[colon+1:]
	double := !m.posix && strings.HasPrefix(needed, ":")
	needed = strings.TrimPrefix(needed, ":")
	var commands []makeCommand
	needed, _, inline := strings.Cut(needed, ";")
	if inline {
		text, found := makeInlineCommand(raw)
		if !found {
			// The `;` came out of a macro.
			if raw, err = m.expand(raw, false); err != nil {
				return "", true, err
			}
			text, found = makeInlineCommand(raw)
		}
		if found {
			commands = append(commands, makeCommand{text: m.commandLine(text), makefile: source.name, line: source.shown})
		}
	}
	inline = len(commands) > 0 && commands[0].text != ""
	needs, err := m.prerequisites(needed)
	if err != nil {
		return "", true, err
	}
	started := source.shown
	for {
		if next, more, err = m.readLine(source, true); err != nil {
			return "", true, err
		}
		if !more || next[0] != '\t' {
			break
		}
		commands = append(commands, makeCommand{text: m.commandLine(next), makefile: source.name, line: source.shown})
	}
	source.shown = started
	return next, more, m.addTargets(makeWords(targets), needs, commands, double, inline)
}

// makeInlineCommand is what follows the `;` of `target: prerequisites; command`.
func makeInlineCommand(line string) (string, bool) {
	colon := findMakeByte(line, ':')
	if colon < 0 {
		return "", false
	}
	_, command, found := strings.Cut(line[colon:], ";")
	return command, found
}
