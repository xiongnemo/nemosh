package runtime

import (
	"fmt"
	"slices"
	"strings"
)

// A backslash outside quotes is an escape, in busybox-w32 and bash as in every shell: `.\日志` is
// `.日志` once it is read, and `C:\x\y` is `C:xy`. Typed at a prompt on Windows it is nearly
// always a path written as cmd and PowerShell write one, and the command it reaches says only
// that `.日志` is not there -- scp says it in octal. So the prompt says it, before the command
// runs: for each word in which a backslash escaped what needed no escape, a letter, a digit, `.`,
// `_` or a character past ASCII, what the word is and how to write the path or keep the
// backslash. One that does something is left alone: before a character the shell would read
// otherwise, in quotes, in the regular expression of a `[[ =~ ]]`, which it makes literal, and
// first in a word, which `\ls` writes to keep an alias from a command. At a prompt only, in every
// mode, as the prompt's other hints are: busybox-w32 and bash say nothing, and a script's
// diagnostics stay its own.

// noteDroppedEscape adds at, where a backslash is that escapes char in the word beginning at
// start, to dropped, when the parse is a prompt's and the escape does nothing but go. quoted is a
// backslash in double quotes or in a `[[ ]]`.
func (budget *parseBudget) noteDroppedEscape(dropped []int, at, start int, char byte, quoted bool) []int {
	if !budget.hintEscapes || quoted || at == start || !escapesNothing(char) {
		return dropped
	}
	return append(dropped, at)
}

// escapesNothing reports a character that is what it was with an escape before it or without:
// a letter, a digit, `.`, `_`, or a byte of a character past ASCII.
func escapesNothing(char byte) bool {
	return char >= 0x80 || char == '.' || char == '_' || '0' <= char && char <= '9' || 'a' <= char && char <= 'z' || 'A' <= char && char <= 'Z'
}

// hintDroppedEscapes adds the hint for raw, the word as written beginning at start, when dropped
// holds any of its backslashes, once for a word however often it is read; and answers dropped
// emptied for the next word.
func (budget *parseBudget) hintDroppedEscapes(raw string, start int, dropped []int) []int {
	if len(dropped) == 0 {
		return dropped
	}
	var is, path, kept strings.Builder
	from := 0
	for _, at := range dropped {
		at -= start
		is.WriteString(raw[from:at])
		path.WriteString(raw[from:at] + "/")
		kept.WriteString(raw[from:at] + `\\`)
		from = at + 1
	}
	which := "backslash"
	if len(dropped) > 1 {
		which = "backslashes"
	}
	rest := raw[from:]
	hint := fmt.Sprintf("hint: a backslash outside quotes is an escape, so %s is %s; write %s for a path, or %s to keep the %s",
		raw, is.String()+rest, path.String()+rest, kept.String()+rest, which)
	if !slices.Contains(budget.hints, hint) {
		budget.hints = append(budget.hints, hint)
	}
	return dropped[:0]
}

// sayHints says the hints of a prompt's input before it runs, and notes whether it said any, which
// cd's own hint of an eaten backslash does not repeat.
func (r *Runtime) sayHints(script Script) {
	r.interactive.escapesHinted = len(script.hints) > 0
	for _, hint := range script.hints {
		fmt.Fprintln(r.streams.Stderr, hint)
	}
}
