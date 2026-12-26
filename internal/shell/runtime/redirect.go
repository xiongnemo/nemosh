package runtime

import (
	"context"
	"errors"
	"fmt"
)

func (r Runtime) applyRedirects(args []string) ([]string, Streams, func() error, error) {
	tokens := make([]shellToken, len(args))
	for index, arg := range args {
		kind := tokenWord
		if isRedirectToken(arg) {
			kind = tokenRedirect
		}
		parsed := &word{parts: []wordPart{{kind: wordPartLiteral, text: arg}}}
		tokens[index] = shellToken{kind: kind, value: arg, parsed: parsed}
	}
	command, operations, err := parseRedirects(tokens)
	if err != nil {
		return nil, Streams{}, func() error { return nil }, err
	}
	table, err := r.fds.clone()
	if err != nil {
		return nil, Streams{}, func() error { return nil }, err
	}
	if err := r.applyRedirectOperations(table, operations); err != nil {
		return nil, Streams{}, func() error { return nil }, errors.Join(err, table.closeAll())
	}
	return tokenValues(command), table.streams(), table.closeAll, nil
}

func (r Runtime) runCommandWithRedirectOperations(ctx context.Context, command []shellToken, operations []redirectOperation) int {
	return r.runTokensWithRedirectOperations(ctx, command, tokenValues(command), operations)
}

// runTokensWithRedirectOperations is runCommandWithRedirectOperations given the command's words
// as text too, which its caller has made already.
func (r Runtime) runTokensWithRedirectOperations(ctx context.Context, command []shellToken, args []string, operations []redirectOperation) int {
	r.arrayOperands = arrayLiteralOperands(command)
	return r.withAppliedRedirectsFor(len(args) > 0 && isSpecialBuiltin(args[0]), operations, func(redirected Runtime) lineResult {
		return lineResult{status: redirected.runCommand(ctx, args)}
	}).status
}

// arrayLiteralOperands is which of a declaration utility's operands were written as array
// literals, `x=(a b)`, by their text. The builtin sees only text, and a quoted `x='(a b)'` is
// the same text, where bash makes a string of it; see declareName.
func arrayLiteralOperands(command []shellToken) map[string]bool {
	var operands map[string]bool
	for _, token := range command {
		if token.arrayLiteral {
			if operands == nil {
				operands = make(map[string]bool)
			}
			operands[token.value] = true
		}
	}
	return operands
}

// reportFailedRedirection says why a redirection failed, but for a heredoc whose body did not
// expand, which said so as it failed.
func (r Runtime) reportFailedRedirection(err error) {
	if !errors.Is(err, errHeredocBody) {
		fmt.Fprintf(r.streams.Stderr, "%s%v\n", r.diagnosticPrefix(), err)
	}
}

// withAppliedRedirects runs a command with its redirections, already expanded, in force for
// its duration and no longer. The control a command answers with -- `. ./lib.sh 2>/dev/null`
// that exits -- passes through untouched.
func (r Runtime) withAppliedRedirects(operations []redirectOperation, run func(Runtime) lineResult) lineResult {
	return r.withAppliedRedirectsFor(false, operations, run)
}

// withAppliedRedirectsFor is withAppliedRedirects for a command that may be a special builtin,
// whose failed redirection ends the script, status 1, as POSIX 2.8.1 has it and busybox does
// -- under `||` too, and in an if. It was said and the script went on.
//
// A command with no redirections runs in the shell's own descriptors rather than a copy of
// them. The copy was made for every command, closed when it ended, and two things went with
// it: whatever `exec` did inside a function, eval or `.` -- `f() { exec 3>log; }; f` left no
// fd 3, where busybox-w32 keeps it -- and every command's streams being the same streams, so
// a loop's applets were never handed the frame they had last time (applet_frame.go). A
// command with redirections still runs in a copy, which is busybox's behaviour for those
// descriptors and not for others: `f 2>/dev/null` keeps f's own `exec 3>log` there and not
// here, a divergence that would need busybox's save-and-restore of the redirected
// descriptors alone.
func (r Runtime) withAppliedRedirectsFor(special bool, operations []redirectOperation, run func(Runtime) lineResult) lineResult {
	if len(operations) == 0 {
		return run(r)
	}
	table, err := r.fds.clone()
	if err != nil {
		fmt.Fprintf(r.streams.Stderr, "%s%v\n", r.diagnosticPrefix(), err)
		return lineResult{status: 1}
	}
	if err := r.applyRedirectOperations(table, operations); err != nil {
		cleanupErr := table.closeAll()
		r.reportFailedRedirection(errors.Join(err, cleanupErr))
		if special && r.specialErrorsEndScript() {
			r.raiseShellErrorWith(1)
		}
		return lineResult{status: 1}
	}
	r.takeJobRedirects(table)
	result := run(r.withFDTable(table))
	if err := table.closeAll(); err != nil && result.status == 0 {
		fmt.Fprintf(r.streams.Stderr, "%s%v\n", r.diagnosticPrefix(), err)
		result.status = 1
	}
	return result
}
