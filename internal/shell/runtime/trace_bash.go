package runtime

import (
	"context"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// `set -x` in bash mode writes its lines as bash does. busybox quotes a word where its own reading
// would split it, and bash wherever a character in it could mean something, in its own spellings;
// bash writes a line for each assignment, for a loop's turn and for a case; and it repeats PS4's
// first character for each eval, source, trap and substitution it is inside.

// traceQuoted is a word of the trace: bash's in bash mode, and busybox's otherwise.
func (r *Runtime) traceQuoted(word string) string {
	if r.BashMode() {
		return bashTraceWord(word)
	}
	return traceWord(word)
}

// bashTraceWord is a word as bash 5.2's trace writes it, the bash $BASH_VERSION says this is: single
// quotes where the shell would do something with a character of it, and otherwise $'...' for one
// that does not print, or the word as it is. 5.3's asks the second first, and a tab is $'\t' there.
func bashTraceWord(word string) string {
	switch {
	case word == "":
		return "''"
	case bashQuotes(word):
		return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
	case !printsWhole(word):
		return ansiQuoted(word)
	}
	return word
}

// printsWhole is whether every character of word prints.
func printsWhole(word string) bool {
	for index, char := range word {
		if char == utf8.RuneError {
			if _, size := utf8.DecodeRuneInString(word[index:]); size == 1 {
				return false
			}
		}
		if !unicode.IsPrint(char) {
			return false
		}
	}
	return true
}

// bashQuotes is bash's sh_contains_shell_metas: ~ and # count where a word begins, and ~ after the
// = or the : of an assignment too.
func bashQuotes(word string) bool {
	for index := 0; index < len(word); index++ {
		switch word[index] {
		case ' ', '\t', '\n', '\'', '"', '\\', '|', '&', ';', '(', ')', '<', '>', '!', '{', '}', '*', '[', '?', ']', '^', '$', '`':
			return true
		case '~':
			if index == 0 || word[index-1] == '=' || word[index-1] == ':' {
				return true
			}
		case '#':
			if index == 0 {
				return true
			}
		}
	}
	return false
}

// ansiQuoted is word in $'...', with the escapes bash writes, and octal for what has none.
func ansiQuoted(word string) string {
	var out strings.Builder
	out.WriteString("$'")
	for index := 0; index < len(word); {
		char, size := utf8.DecodeRuneInString(word[index:])
		if escape := strings.IndexByte("\a\b\x1b\f\n\r\t\v\\'", word[index]); size == 1 && escape >= 0 {
			out.WriteString(`\` + `abEfnrtv\'`[escape:escape+1])
		} else if char == utf8.RuneError && size == 1 || !unicode.IsPrint(char) {
			for _, piece := range []byte(word[index : index+size]) {
				fmt.Fprintf(&out, `\%03o`, piece)
			}
		} else {
			out.WriteString(word[index : index+size])
		}
		index += size
	}
	return out.String() + "'"
}

// traceSimpleAsBash is a simple command: each assignment before it on a line of its own, then the
// command, and for export and readonly the assignments they make, which bash makes after.
func (r *Runtime) traceSimpleAsBash(ctx context.Context, args []string, savedStatus int) {
	assignments, _ := leadingAssignments(args)
	for index := range assignments {
		r.traceLine(ctx, bashTraceAssignment(args[index]), savedStatus)
	}
	command := args[len(assignments):]
	if len(command) == 0 {
		return
	}
	quoted := make([]string, len(command))
	for index, arg := range command {
		quoted[index] = bashTraceWord(arg)
	}
	r.traceLine(ctx, strings.Join(quoted, " "), savedStatus)
	if command[0] != "export" && command[0] != "readonly" {
		return
	}
	for _, arg := range command[1:] {
		if isAssignment(arg) {
			r.traceLine(ctx, bashTraceAssignment(arg), savedStatus)
		}
	}
}

func bashTraceAssignment(arg string) string {
	name, value, _ := cutAssignment(arg)
	if value == "" {
		return arg
	}
	return name + "=" + bashTraceWord(value)
}

// traceHead is a loop's turn or a case, as it is written.
func (r *Runtime) traceHead(ctx context.Context, head func() string, savedStatus int) {
	if r.options.xtrace && r.BashMode() {
		r.traceLine(ctx, strings.TrimRight(head(), " "), savedStatus)
	}
}

// bashConditionOperands are a test's two sides as bash's trace has them, bare, an empty one two quotes, and
// what was quoted on the right of a match with a backslash before each of its characters.
func bashConditionOperands(operator string, left string, right conditionTerm) []string {
	shown := right.text
	switch {
	case right.hasRegex:
		shown = right.regex
	case right.hasPattern:
		shown = right.written
	}
	return []string{orEmptyQuotes(left), orEmptyQuotes(shown)}
}

// backslashed is text with a backslash before each character.
func backslashed(text string) string {
	var out strings.Builder
	for _, char := range text {
		out.WriteByte('\\')
		out.WriteRune(char)
	}
	return out.String()
}

func orEmptyQuotes(text string) string {
	if text == "" {
		return "''"
	}
	return text
}

// tracingDeeper is what is run by an eval, a source, a trap or a substitution, one deeper to the
// trace until the func it returns is called.
func (r Runtime) tracingDeeper() func() {
	r.traceDepth++
	return func() { r.traceDepth-- }
}

// deepenedPrefix is PS4 with its first character once more for each level it is inside.
func (r *Runtime) deepenedPrefix(ps4 string) string {
	if ps4 == "" || r.traceDepth == 0 || !r.BashMode() {
		return ps4
	}
	_, size := utf8.DecodeRuneInString(ps4)
	return strings.Repeat(ps4[:size], r.traceDepth) + ps4
}
