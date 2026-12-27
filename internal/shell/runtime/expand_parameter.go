package runtime

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Parameter expansion and command substitution, split from expand.go for the
// file-size ceiling. The field-splitting half stays there; this is the half that
// turns one reference into a value.

// positionalList is `${@}` and `${*}` spelled the short way: the same two references, which
// the braced spelling reached by the scalar lookup instead -- so `"${@}"` was one word.
func positionalList(text string) string {
	switch text {
	case "${@}":
		return "$@"
	case "${*}":
		return "$*"
	}
	return text
}

func (r Runtime) expandParameterPart(ctx context.Context, part wordPart, savedStatus int) []string {
	text := r.namerefText(positionalList(part.text))
	switch text {
	case "$0":
		return []string{r.params.name}
	case "$?":
		return []string{strconv.Itoa(savedStatus)}
	case "$#":
		return []string{strconv.Itoa(len(r.params.values))}
	case "$@":
		return append([]string(nil), r.params.values...)
	case "$*":
		// Unquoted it is a field per parameter, like `$@`, each split in turn; only
		// quoted is it one word, joined by IFS's first character.
		if part.quote == quoteUnquoted {
			return append([]string(nil), r.params.values...)
		}
		return []string{strings.Join(r.params.values, r.starSeparator())}
	case "$-":
		return []string{r.options.letters()}
	}
	if len(text) == 2 && '1' <= text[1] && text[1] <= '9' {
		index := int(text[1] - '1')
		if index < len(r.params.values) {
			return []string{r.params.values[index]}
		}
		r.reportUnsetParameter(text[1:])
		return []string{""}
	}
	if strings.HasPrefix(text, "${") && strings.HasSuffix(text, "}") {
		// An array reference produces fields rather than a string, so it is
		// answered here: expandBracedParameter returns one value and cannot say
		// "three words".
		if values, ok := r.expandArrayParameter(ctx, text[2:len(text)-1]); ok {
			return values
		}
		// An operator applied to a list produces fields too, and means something
		// different from the same operator applied to a joined string: `${@:2:2}` is
		// two parameters, not a substring of them. See parameter_list.go.
		r.operandQuoted = part.quote == quoteDouble
		if values, ok := r.expandListOperator(ctx, text[2:len(text)-1], savedStatus); ok {
			return values
		}
		expanded, err := r.expandBracedParameter(ctx, text[2:len(text)-1], savedStatus)
		if err != nil {
			r.reportExpansionError(err)
			return []string{""}
		}
		return []string{expanded}
	}
	name := strings.TrimPrefix(text, "$")
	value, set := r.scalarVariable(name)
	if !set {
		// The computed names -- $RANDOM, $SECONDS, $PPID -- are not stored, so a
		// bare `$RANDOM` has to ask for them here as well as through the braced
		// path. See special_vars.go.
		if computed, ok := r.dynamicParameter(name); ok {
			return []string{computed}
		}
		r.reportUnsetParameter(name)
	}
	return []string{value}
}

func (r *Runtime) commandSubstitutionScript(ctx context.Context, script Script, savedStatus int) string {
	var stdout bytes.Buffer
	child, err := r.subshellSnapshot(ctx)
	if err != nil {
		fmt.Fprintf(r.streams.Stderr, "%s%v\n", r.diagnosticPrefix(), err)
		return ""
	}
	// `set -e` does not reach inside, in either reference: `x=$(false; echo hi)` is hi, and
	// $- there has no e. It reached inside, and under the `set -e` heading a script that
	// substitution ended the whole script. What the substitution returns still counts, and
	// bash's `shopt -s inherit_errexit` asks for it inside as well.
	if !child.options.inheritErrExit {
		child.options.errExit = false
	}
	table := child.fds
	if err := table.bindBorrowedWriter(1, &stdout); err != nil {
		child.jobScope.cancelAndDrain()
		fmt.Fprintf(r.streams.Stderr, "%s%v\n", r.diagnosticPrefix(), errors.Join(err, table.closeAll()))
		return ""
	}
	child = child.withFDTable(table)
	outer := ctx
	ctx, end := context.WithCancelCause(ctx)
	child.traceDepth++
	child, forget := child.asSubshell(end)
	defer func() {
		forget()
		end(nil)
	}()
	// One that runs nothing, `` or $( ), exits 0, as in both references: `false; a=$()` leaves
	// 0. It left the status before it, which the empty script began with.
	var status int
	if redirect, isFileRead := fileReadSubstitution(script); isFileRead {
		status = child.readRedirectedFile(ctx, redirect, savedStatus)
	} else if len(script.program) > 0 {
		status, _ = child.executeTypedScriptFrom(ctx, script, savedStatus)
	}
	status = abandonedStatus(outer, ctx, status)
	status = child.runOwnExitTrap(ctx, r.traps[trapExit], status)
	// The status was discarded here, which is where `out=$(false) || handler` lost its failure.
	// The child runs with its own expansion state, so it is recorded on the parent's.
	r.expansion.recordSubstitution(status)
	defer r.childrenEnded(1)
	child.jobScope.cancelAndDrain()
	if err := table.closeAll(); err != nil {
		fmt.Fprintf(r.streams.Stderr, "%s%v\n", r.diagnosticPrefix(), err)
		return ""
	}
	// Without its NUL bytes, as both references take it -- a shell string holds none -- and
	// then without its trailing newlines, a CRLF's with them on Windows; see crlf_lines.go.
	// bash warns of the NULs; busybox does not.
	return trimSubstitutionNewlines(strings.ReplaceAll(stdout.String(), "\x00", ""))
}

func isAssignment(arg string) bool {
	target, _, ok := cutAssignment(arg)
	name, _ := splitAssignmentTarget(target)
	if !ok || name == "" {
		return false
	}
	// `a[0]=value` is an assignment too. applyArrayAssignments takes the ones whose
	// value is a plain literal, before expansion; one whose value comes from an
	// expansion -- `a[0]=$(cmd)` -- reaches here instead, and used to be run as a
	// command called `a[0]=p q`.
	if isArrayElementTarget(name) {
		return true
	}
	for i := 0; i < len(name); i++ {
		if !isNameByte(name[i]) {
			return false
		}
	}
	return true
}

func isNameByte(b byte) bool {
	return ('a' <= b && b <= 'z') || ('A' <= b && b <= 'Z') || ('0' <= b && b <= '9') || b == '_'
}
