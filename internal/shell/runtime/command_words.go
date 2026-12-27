package runtime

import (
	"context"
)

// A simple command's words expand in POSIX 2.9.1's order: the command name and its arguments
// first, then the assignments in front of them, one at a time, each bound while the ones after
// it expand. Its redirections are made between the two; see runSimpleWords.
//
// They were expanded together and in the order written, and every assignment was made after
// all of them had expanded, so no assignment saw another: `a=1 b=$a` left b empty, `x=6 y=$x`
// gave y the old x, and `p=1 q=$p cmd` handed cmd an empty q. busybox-w32 and bash give the
// value the assignment before it made in each case. The arguments see none of them, in both
// references: `p=7 f "$p"` passes the p there was.
//
// Leading assignments are expanded unsplit. Recognised on the word rather than on its
// expansion, which is the only place the distinction still exists: see assignment_expand.go
// for what `d=$(date)` did without this.

// assignmentPrefix is how many of a command's words are the assignments in front of it.
func assignmentPrefix(command []word) int {
	prefix := 0
	for prefix < len(command) && isAssignmentWord(command[prefix]) {
		prefix++
	}
	return prefix
}

// expandCommandArguments expands the command name and its arguments, the words after the
// assignments in front of them: a declaration utility's assignment operands unsplit. With them is
// which of those operands were written as array literals; see arrayOperands.
func (r *Runtime) expandCommandArguments(ctx context.Context, words []word, savedStatus int) ([]string, map[string]bool) {
	// A word to an argument, as nearly every word is, so the list is made once.
	arguments := make([]string, 0, len(words))
	var literals map[string]bool
	declaration := false
	for index, item := range words {
		if declaration && isAssignmentWord(item) {
			values := r.expandAssignmentWord(ctx, item, true, savedStatus)
			if assignsArrayLiteral(item) {
				literals = withArrayLiterals(literals, values)
			}
			arguments = append(arguments, values...)
			continue
		}
		// bash's tildes in an argument like an assignment; see argument_tilde_bash.go.
		item = r.bashArgumentTilde(item)
		declaration = declaration || index == 0 && isDeclarationUtility(item)
		// A plain word is its own argument, with no list of one field made to carry it there.
		if text, ok := plainWord(item); ok {
			arguments = append(arguments, text)
			continue
		}
		arguments = append(arguments, r.expandCommandWord(ctx, item, savedStatus)...)
	}
	return arguments, literals
}

// withArrayLiterals adds operands written as array literals, `x=(a b)`, to those there are, by
// their text. The builtin sees only text, and a quoted `x='(a b)'` is the same text, where bash
// makes a string of it; see declareName.
func withArrayLiterals(literals map[string]bool, operands []string) map[string]bool {
	if literals == nil {
		literals = make(map[string]bool)
	}
	for _, operand := range operands {
		literals[operand] = true
	}
	return literals
}

// expandLeadingAssignments expands the assignments in front of a command in order, binding
// each one while the rest expand, and undoes the bindings before it returns: the caller
// makes the assignments for real, or hands them to the command for its environment.
func (r Runtime) expandLeadingAssignments(ctx context.Context, assignments []word, savedStatus int) []string {
	type binding struct {
		name, value string
		set         bool
	}
	var bound []binding
	defer func() {
		for index := len(bound) - 1; index >= 0; index-- {
			if bound[index].set {
				r.vars[bound[index].name] = bound[index].value
			} else {
				delete(r.vars, bound[index].name)
			}
		}
	}()
	var expanded []string
	for _, item := range assignments {
		values := r.expandAssignmentWord(ctx, item, false, savedStatus)
		expanded = append(expanded, values...)
		for _, value := range values {
			target, text, found := cutAssignment(value)
			name, appended := splitAssignmentTarget(target)
			if !found || !isValidVariableName(name) {
				continue
			}
			previous, set := r.vars[name]
			bound = append(bound, binding{name: name, value: previous, set: set})
			if appended {
				text = previous + text
			}
			r.vars[name] = text
		}
	}
	return expanded
}
