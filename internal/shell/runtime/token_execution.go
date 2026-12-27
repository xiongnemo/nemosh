package runtime

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

var (
	errPipelineMissingCommand = errors.New("missing command after pipeline")
	errPipelineEmptyCommand   = errors.New("empty command in pipeline")
)

type tokenListSegment struct {
	tokens   []shellToken
	operator tokenKind
}

func splitTokenList(tokens []shellToken) []tokenListSegment {
	segments := []tokenListSegment{{}}
	for _, token := range tokens {
		if token.kind == tokenAndIf || token.kind == tokenOrIf {
			segments = append(segments, tokenListSegment{operator: token.kind}, tokenListSegment{})
			continue
		}
		last := len(segments) - 1
		segments[last].tokens = append(segments[last].tokens, token)
	}
	return segments
}

func splitTokenPipeline(tokens []shellToken) ([][]shellToken, error) {
	commands := [][]shellToken{{}}
	for _, token := range tokens {
		if token.kind == tokenPipe {
			if len(commands[len(commands)-1]) == 0 {
				return nil, errPipelineEmptyCommand
			}
			commands = append(commands, []shellToken{})
			continue
		}
		commands[len(commands)-1] = append(commands[len(commands)-1], token)
	}
	if len(commands[len(commands)-1]) == 0 {
		return nil, errPipelineMissingCommand
	}
	return commands, nil
}

func (r Runtime) runTokenLine(ctx context.Context, tokens []shellToken, savedStatus int) lineResult {
	status := savedStatus
	operator := tokenWord
	for _, segment := range splitTokenList(tokens) {
		if len(segment.tokens) == 0 {
			operator = segment.operator
			continue
		}
		if operator == tokenAndIf && status != 0 || operator == tokenOrIf && status == 0 {
			continue
		}
		result := r.runTokenPipeline(ctx, segment.tokens, status)
		status = result.status
		if result.control != flowNone {
			return result
		}
	}
	return lineResult{status: status}
}

func (r Runtime) runTokenPipeline(ctx context.Context, tokens []shellToken, savedStatus int) lineResult {
	commands, err := splitTokenPipeline(tokens)
	if err != nil {
		fmt.Fprintf(r.streams.Stderr, "%s%v\n", r.diagnosticPrefix(), err)
		return lineResult{status: 2}
	}
	if len(commands) == 1 {
		// A one-element $PIPESTATUS, as bash gives, so a read after a plain command
		// does not find the previous pipeline's leftovers.
		result := r.runTokenCommand(ctx, commands[0], savedStatus)
		r.recordPipeStatus(result.status)
		return result
	}
	pipeline, err := r.prepareTokenPipeline(ctx, commands)
	if err != nil {
		fmt.Fprintf(r.streams.Stderr, "%s%v\n", r.diagnosticPrefix(), err)
		return lineResult{status: 1}
	}
	return r.executeTokenPipeline(ctx, pipeline, savedStatus)
}

func (r Runtime) runTokenCommand(ctx context.Context, tokens []shellToken, savedStatus int) lineResult {
	command, operations, err := parseRedirects(tokens)
	if err != nil {
		fmt.Fprintf(r.streams.Stderr, "%s%v\n", r.diagnosticPrefix(), err)
		return lineResult{status: 1}
	}
	words := make([]word, len(command))
	for index, token := range command {
		words[index] = parseTypedWord(*token.parsed)
	}
	return r.runParsedWords(ctx, words, operations, savedStatus)
}

func (r Runtime) runParsedWords(ctx context.Context, command []word, operations []redirectOperation, savedStatus int) lineResult {
	// `<(command)` left a temporary file behind, and this is the point that knows the
	// consumer has finished reading it. Deferred from here rather than from the expansion
	// so `cat <(echo hi)` still has a file to open; a snapshot carries its own expansion
	// state, so a background job or a subshell removes its own and not another's. Only this
	// command's own: see heldSubstitutions.
	defer r.releaseSubstitutions(r.expansion.held())
	// `[[ ]]` is handled here, before expansion, because that is the whole of
	// what makes it different: inside it a word is not split and not globbed, and
	// whether the right-hand side was quoted still matters. See double_bracket.go.
	// One the parse read has its expression already, and does not come this way.
	if isDoubleBracket(command) {
		return r.runDoubleBracket(ctx, command, operations, savedStatus)
	}
	// Array assignments are also settled before expansion, and for the same
	// reason: `a=(one "two words" three)` is three elements, and after expansion
	// the quotes are gone. See array_assign.go.
	if remaining, applied := r.applyArrayAssignments(ctx, command, savedStatus); applied {
		if r.shellErrorRaised() {
			return r.shellErrorResult()
		}
		if len(remaining) == 0 {
			// Assignments alone empty `$_`, arrays among them, as in bash.
			r.vars["_"] = ""
			return lineResult{}
		}
		command = remaining
	}
	// Where this command's own substitutions begin, so an assignment-only command can exit
	// with the status of the last one *it* performed rather than one from an earlier line.
	mark := r.expansion.substitutionMark()
	return r.runSimpleWords(ctx, command, operations, mark, savedStatus)
}

// runExpandedWords runs a simple command once its words are expanded: its redirections are
// made here unless the caller made them already and passes none. tracer is the shell that
// writes the trace, to the standard error the command had before its redirections, as
// busybox's preverrout_fd keeps it.
func (r Runtime) runExpandedWords(ctx context.Context, tracer Runtime, command []word, expanded []shellToken, assigned int, operations []redirectOperation, mark, savedStatus int) lineResult {
	if r.shellErrorRaised() {
		return r.shellErrorResult()
	}
	args := tokenValues(expanded)
	if len(args) == 0 {
		status, _ := r.expansion.substitutionStatusSince(mark)
		return r.redirectionsOnly(operations, lineResult{status: status})
	}
	assignments, commandArgs := splitAssignments(args, assigned)
	if len(assignments) > 0 && len(commandArgs) == 0 {
		tracer.traceCommand(ctx, args, savedStatus)
		if failed := r.redirectionsOnly(operations, lineResult{}); failed.status != 0 {
			return failed
		}
		status := r.assignmentStatus(assignments, mark)
		r.vars["_"] = ""
		return r.abortOnShellError(lineResult{status: status})
	}
	if command[0].arithmetic && len(args) == 2 {
		tracer.traceArithmetic(ctx, args[1], savedStatus)
		r.arithmeticCommand = true
	} else {
		tracer.traceCommand(ctx, args, savedStatus)
	}
	result := r.dispatchCommand(ctx, commandArgs, assignments, expanded, operations, savedStatus)
	// `$_` is the last argument of the command that just finished, or its name when
	// it had none, and it is set after the command -- so a function's own `$_` is its
	// last argument once it returns, whatever its body did. It was whatever the
	// environment brought in, for the whole session. bash's rule; busybox has no `$_`.
	// An arithmetic command leaves it, as a conditional does.
	if !command[0].arithmetic {
		r.vars["_"] = lastArgument(commandArgs)
	}
	return r.abortOnShellError(result)
}

// lastArgument is what `$_` becomes after a command: its last argument, except that a
// declaration's `name=(...)` leaves the name, as bash has it -- `declare a=(1 2)` is a, where
// `declare s=bar` is s=bar.
func lastArgument(commandArgs []string) string {
	last := commandArgs[len(commandArgs)-1]
	if len(commandArgs) < 2 || !isDeclarationName(commandArgs[0]) {
		return last
	}
	target, value, found := cutAssignment(last)
	if name, _ := splitAssignmentTarget(target); found && strings.HasPrefix(value, "(") && isValidVariableName(name) {
		return name
	}
	return last
}

// dispatchCommand runs a simple command once it is expanded. On the command, not on
// args[0]: with a leading assignment those are different words, and reading the first
// one turned `V=x break` into a lookup for a command named `break`. In a `while true`
// loop that never ended.
func (r Runtime) dispatchCommand(ctx context.Context, commandArgs []string, assignments []assignment, expanded []shellToken, operations []redirectOperation, savedStatus int) lineResult {
	if result, handled := r.functionCommand(ctx, commandArgs, assignments, operations, savedStatus); handled {
		return result
	}
	if result, handled := r.controlFlowBuiltin(ctx, commandArgs, assignments, operations, savedStatus); handled {
		return result
	}
	return lineResult{status: r.runTokensWithAssignments(ctx, assignments, expanded[len(expanded)-len(commandArgs):], commandArgs, operations)}
}

// assignmentStatus is what a command consisting only of assignments exits with.
//
// POSIX: "If there is no command name, but the command contains a command substitution, the command
// shall complete with the exit status of the last command substitution performed." So `out=$(false)`
// is a failure, and that is what makes the commonest error check in shell work:
//
//	out=$(command) || die "command failed"
//
// This returned the assignment's own status, which is zero unless the *variable* refused the write,
// so that line never fired. bash, dash, ash and busybox-w32 all report the substitution's status;
// measured against bash while fixing it.
//
// A failed assignment still wins: `readonly x; x=$(true)` is an error about x, not a success.
// redirectionsOnly performs the redirections of a command with no command name, and
// answers result when they all succeed. POSIX 2.9.1 performs them, as both references do:
// `> file` creates or empties the file, `< missing` fails with status 1. They were dropped,
// so `> file` did nothing. When assignments come with them, a failure here leaves the
// assignments undone, as busybox-w32 has it; bash assigns first.
func (r Runtime) redirectionsOnly(operations []redirectOperation, result lineResult) lineResult {
	if len(operations) == 0 {
		return result
	}
	return r.withAppliedRedirects(operations, func(Runtime) lineResult { return result })
}

func (r Runtime) assignmentStatus(assignments []assignment, mark int) int {
	if status := r.assignVars(assignments); status != 0 {
		return status
	}
	if status, performed := r.expansion.substitutionStatusSince(mark); performed {
		return status
	}
	return 0
}

func (r Runtime) expandRedirectOperations(ctx context.Context, operations []redirectOperation, savedStatus int) ([]redirectOperation, bool) {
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

func (r Runtime) runCommandWithTokenAssignments(ctx context.Context, assignments []assignment, commandTokens []shellToken, operations []redirectOperation) int {
	return r.runTokensWithAssignments(ctx, assignments, commandTokens, tokenValues(commandTokens), operations)
}

// runTokensWithAssignments is runCommandWithTokenAssignments given the command's words as text
// too, which runExpandedWords has made already: a list a command, three for a loop's turn.
func (r Runtime) runTokensWithAssignments(ctx context.Context, assignments []assignment, commandTokens []shellToken, args []string, operations []redirectOperation) int {
	if len(commandTokens) == 0 {
		return r.assignVars(assignments)
	}
	if len(assignments) == 0 {
		return r.runTokensWithRedirectOperations(ctx, commandTokens, args, operations)
	}
	if isSpecialBuiltin(commandTokens[0].value) && !r.bashTemporaryPrefix() {
		if status := r.assignSpecialPrefix(assignments); status != 0 {
			return status
		}
		return r.runTokensWithRedirectOperations(ctx, commandTokens, args, operations)
	}
	// unset's in a layer, so `x=t unset x` takes away its own x and leaves the one it hid, as
	// bash's does; see tempenv_scope.go.
	if commandTokens[0].value == "unset" && r.bashTemporaryPrefix() {
		layered, layer, ok := r.pushTempenv(assignments)
		if !ok {
			return 1
		}
		status := layered.runTokensWithRedirectOperations(ctx, commandTokens, args, operations)
		r.popTempenv(layer)
		return status
	}
	commandRuntime := r.withProgramPATH(commandTokens[0].value, assignments).withLocalAssignments(assignments)
	if commandRuntime == nil {
		return 1
	}
	status := commandRuntime.runTokensWithRedirectOperations(ctx, commandTokens, args, operations)
	r.mergeBuiltinMutations(*commandRuntime)
	return status
}
