package applets

import (
	"slices"
	"strings"
)

// make's macros: where each came from, and $(NAME) with what can be done to it; see make.go.

// The levels a macro is defined at, a lower one winning: those make sets for each target, the
// command line's, MAKEFLAGS', a makefile's and the environment's, and make's own. -e puts a
// makefile's with make's own, below the environment.
const (
	makeInternal = iota
	makeFromCommandLine
	makeFromMakeflags
	makeFromFile
	makeBuiltin
)

type makeMacro struct {
	name, value string
	// immediate is one `:=` or `::=` defined, whose value was expanded then and is not again.
	immediate bool
	// expanding is set while the value is being expanded, which finds a macro of itself.
	expanding bool
	level     int
}

// setMacro defines name unless a lower level has.
func (m *maker) setMacro(name, value string, level int, immediate bool) {
	macro := m.macros[name]
	if macro == nil {
		macro = &makeMacro{name: name}
		m.macros[name] = macro
		m.macroOrder = append(m.macroOrder, macro)
	} else if level > macro.level {
		return
	}
	macro.value, macro.level, macro.immediate = value, level, immediate
}

// defineMacro is setMacro for a name from outside, which may not be one.
func (m *maker) defineMacro(name, value string, level int, immediate bool) error {
	if m.macros[name] == nil && !m.validMacro(name) {
		hint := ""
		if !m.pragma.macroName {
			m.pragma.macroName = true
			if m.validMacro(name) {
				hint = ": allow with pragma macro_name"
			}
			m.pragma.macroName = false
		}
		return m.failf("invalid macro name '%s'%s", name, hint)
	}
	m.setMacro(name, value, level, immediate)
	return nil
}

func (m *maker) validMacro(name string) bool {
	for index := 0; index < len(name); index++ {
		c := name[index]
		if m.posix && !makeNameByte(c) && (c != '-' || m.posix2017() && !m.pragma.macroName) {
			return false
		}
		if c == '=' || c == ' ' || c < 0x20 || c == 0x7f {
			return false
		}
	}
	return true
}

// skipMakeMacro is where text goes on after the macro expansions, side by side or nested, that
// begin at at.
func skipMakeMacro(text string, at int) int {
	for at+1 < len(text) && text[at] == '$' {
		at++
		closing := byte(')')
		switch text[at] {
		case '{':
			closing = '}'
			fallthrough
		case '(':
			for at < len(text) && text[at] != closing {
				at = skipMakeMacro(text, at+1)
			}
		}
		if at < len(text) {
			at++
		}
	}
	return at
}

// findMakeByte is where wanted first is in text outside a macro expansion, or -1, so the `:` and
// the `=` in $(SRC:.c=.o) separate nothing.
func findMakeByte(text string, wanted byte) int {
	for at := skipMakeMacro(text, 0); at < len(text); at = skipMakeMacro(text, at+1) {
		if text[at] == wanted {
			return at
		}
	}
	return -1
}

// makeWords splits at blanks, which a newline is not.
func makeWords(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return r == ' ' || r == '\t' })
}

// expand is text with its macros expanded; keepDollars leaves `$$` for later, as `:::=` does.
func (m *maker) expand(text string, keepDollars bool) (string, error) {
	if strings.IndexByte(text, '$') < 0 {
		return text, nil
	}
	var out strings.Builder
	for at := 0; at < len(text); at++ {
		if text[at] != '$' || at+1 == len(text) {
			out.WriteByte(text[at])
			continue
		}
		if keepDollars && text[at+1] == '$' {
			out.WriteString("$$")
			at++
			continue
		}
		end, reference := at+1, text[at+1:at+2]
		if reference == "(" || reference == "{" {
			closing := byte(')')
			if reference == "{" {
				closing = '}'
			}
			length := findMakeByte(text[at+1:], closing)
			if length < 0 {
				return "", m.failf("unterminated variable '%s'", strings.TrimSuffix(text[at:], "\n"))
			}
			end = at + 1 + length
			reference = text[at+2 : end]
		}
		value, err := m.expandReference(reference)
		if err != nil {
			return "", err
		}
		out.WriteString(value)
		at = end
	}
	return out.String(), nil
}

// expandReference is what $(reference) is: NAME, itself perhaps with macros in it, then `:a=b`,
// and D or F after an internal macro's name.
func (m *maker) expandReference(reference string) (string, error) {
	if err := m.refuseFunction(reference); err != nil {
		return "", err
	}
	var edit makeEdit
	if colon := findMakeByte(reference, ':'); colon >= 0 {
		substitution, err := m.expand(reference[colon+1:], false)
		if err != nil {
			return "", err
		}
		reference = reference[:colon]
		if equals := findMakeByte(substitution, '='); equals >= 0 {
			if edit, err = m.substitution(substitution[:equals], substitution[equals+1:]); err != nil {
				return "", err
			}
		}
	}
	name, err := m.expand(reference, false)
	if err != nil {
		return "", err
	}
	if len(name) == 2 && (name[1] == 'D' || name[1] == 'F') &&
		(strings.IndexByte("@%?<*", name[0]) >= 0 || !m.posix2017() && strings.IndexByte("^+", name[0]) >= 0) {
		edit.part, name = name[1], name[:1]
	}
	macro := m.macros[name]
	if macro == nil {
		return "", nil
	}
	if macro.expanding {
		return "", m.failf("recursive macro %s", name)
	}
	if name == "MAKE" {
		m.recursive = true
	}
	value := macro.value
	if !macro.immediate {
		macro.expanding = true
		value, err = m.expand(value, false)
		macro.expanding = false
		if err != nil {
			return "", err
		}
	}
	return edit.apply(value), nil
}

// makeFunctions are GNU make's, `$(wildcard *.c)`. busybox's reads each as a macro of that whole
// name, which nothing defined, and makes what the makefile meant out of nothing; it is refused.
var makeFunctions = []string{"abspath", "addprefix", "addsuffix", "and", "basename", "call", "dir", "error", "eval",
	"file", "filter", "filter-out", "findstring", "firstword", "flavor", "foreach", "guile", "if", "info", "intcmp",
	"join", "lastword", "let", "notdir", "or", "origin", "patsubst", "realpath", "shell", "sort", "strip", "subst",
	"suffix", "value", "warning", "wildcard", "word", "wordlist", "words"}

func (m *maker) refuseFunction(reference string) error {
	blank := strings.IndexAny(reference, " \t")
	if blank < 0 || !slices.Contains(makeFunctions, reference[:blank]) {
		return nil
	}
	hint := ""
	if reference[:blank] == "shell" {
		hint = ": V != COMMAND runs one"
	}
	return m.failf("$(%s) is a function of GNU make's, which this make has not%s", reference[:blank], hint)
}

// makeEdit is what a reference does to each word of a value: D's directory or F's file name, and
// `:a=b`, which changes an ending, or with a % what is on either side of it.
type makeEdit struct {
	part                         byte
	change, pattern, whole       bool
	prefix, suffix               string
	replacePrefix, replaceSuffix string
}

func (m *maker) substitution(find, replace string) (makeEdit, error) {
	if before, after, found := strings.Cut(find, "%"); found && !m.posix2017() {
		edit := makeEdit{change: true, pattern: true, prefix: before, suffix: after}
		edit.replacePrefix, edit.replaceSuffix, found = strings.Cut(replace, "%")
		edit.whole = !found
		return edit, nil
	}
	if find == "" && m.posix && !m.pragma.emptySuffix {
		return makeEdit{}, m.failf("empty suffix: allow with pragma empty_suffix")
	}
	return makeEdit{change: find != "" || replace != "", suffix: find, replaceSuffix: replace}, nil
}

// apply edits value a word at a time, or gives back a value nothing is done to as it is, its
// blanks too.
func (e makeEdit) apply(value string) string {
	if e.part == 0 && !e.change {
		return value
	}
	words := makeWords(value)
	for index, word := range words {
		slash := strings.LastIndexByte(word, '/')
		switch {
		case e.part == 'F':
			word = word[slash+1:]
		case e.part == 'D' && slash < 0:
			word = "."
		case e.part == 'D':
			word = word[:max(slash, 1)]
		}
		if e.change && len(word) >= len(e.prefix)+len(e.suffix) &&
			strings.HasPrefix(word, e.prefix) && strings.HasSuffix(word, e.suffix) {
			if e.whole {
				word = e.replacePrefix
			} else {
				word = e.replacePrefix + word[len(e.prefix):len(word)-len(e.suffix)] + e.replaceSuffix
			}
		}
		words[index] = word
	}
	return strings.Join(words, " ")
}
