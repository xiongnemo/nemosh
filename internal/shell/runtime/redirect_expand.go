package runtime

import (
	"context"
	"fmt"
	"strings"
)

// expandRedirectOperations expands each redirection's word, answering false when one failed.
func (r *Runtime) expandRedirectOperations(ctx context.Context, operations []redirectOperation, savedStatus int) ([]redirectOperation, bool) {
	for index, operation := range operations {
		if operation.duplicate {
			resolved, err := r.resolveDuplication(ctx, operation, savedStatus)
			if err != nil {
				fmt.Fprintf(r.streams.Stderr, "%s%v\n", r.diagnosticPrefix(), err)
				return nil, false
			}
			operations[index] = resolved
			continue
		}
		if !operation.kind.takesPath() {
			if operation.kind == redirectHeredoc && operation.expand {
				operations[index].body, operations[index].bodyFailed = r.expandHeredocOperation(ctx, operation.body, savedStatus)
			}
			if operation.kind == redirectHereString {
				// One word, unsplit: `cat <<< $x` with x set to `a b` feeds `a b`,
				// not `a`. Same exemption an assignment's value gets, for the same
				// reason -- the operand is a value here, not a list of arguments.
				values := r.expandingAssignment().expandCommandWord(ctx, operation.operand, savedStatus)
				// The trailing newline is part of the form: `read v <<< "one two"`
				// has to see a complete line or it reports end of input.
				operations[index].body = strings.Join(values, " ") + "\n"
			}
			continue
		}
		if script := operation.streamedSubstitution(); script != nil {
			if !r.streamRedirect(ctx, &operations[index], *script, savedStatus) {
				return nil, false
			}
			continue
		}
		// The word is one path, expanded as busybox expands it, as POSIX has it: parameters,
		// command substitutions, arithmetic, a tilde and quote removal, and neither field
		// splitting nor pathname expansion -- nor brace expansion, which busybox has not got.
		// A word that came to more fields than one was bash's "ambiguous redirect" and the
		// command did not run: `> $x` with a blank in x, which on Windows is `C:/Program
		// Files`, and any Windows path once IFS held a colon. `"$@"` of two is joined, as
		// busybox joins it. Bash mode's is bash's, an argument's expansion; see bashRedirectPath.
		if r.BashMode() && !r.options.posix {
			path, ok := r.bashRedirectPath(ctx, operation.operand, savedStatus)
			if !ok {
				return nil, false
			}
			operations[index].path = path
			continue
		}
		fields := r.expandingAssignment().expandWord(ctx, operation.operand, savedStatus)
		operations[index].path = strings.Join(fields, " ")
	}
	return operations, true
}
