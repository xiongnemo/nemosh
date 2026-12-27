package runtime

import "context"

func (r *Runtime) executeTypedIf(ctx context.Context, node ifNode, savedStatus int) lineResult {
	// A failing condition is the question, not an error, so `set -e` does not
	// act on it (POSIX 2.9.1).
	condition := r.suppressingErrExit().executeTypedList(ctx, node.condition, savedStatus)
	if condition.control != flowNone {
		return condition
	}
	body := node.thenBody
	if condition.status != 0 {
		body = node.elseBody
	}
	if len(body) == 0 {
		return lineResult{status: 0}
	}
	status, control := r.executeProgram(ctx, body, condition.status)
	return lineResult{status: status, control: control}
}

func (r *Runtime) executeTypedLoop(ctx context.Context, node loopNode, savedStatus int) lineResult {
	r.enterLine(node.line)
	// A variable that is no name, read in bash mode, is refused before the list is expanded, as
	// bash refuses it; see parser_bash.go.
	if node.refusedName != "" {
		return r.refuseIdentifier(node.refusedName)
	}
	if node.kind == loopFor {
		return r.executeTypedFor(ctx, node, savedStatus)
	}
	if node.kind == loopArithmetic {
		return r.executeArithmeticFor(ctx, node, savedStatus)
	}
	if node.kind == loopSelect {
		return r.executeSelect(ctx, node, savedStatus)
	}
	r.loops.enter()
	defer r.loops.leave()
	status := 0
	for {
		condition := r.suppressingErrExit().executeTypedList(ctx, node.condition, savedStatus)
		if ctx.Err() != nil {
			return lineResult{status: contextStatus(ctx)}
		}
		// A break or continue in the condition is this loop's, as one in the body is, in both
		// references: `while break; do ...; done` ends the loop. It went on up, so a nested
		// one ended the loop outside and a lone one the script.
		switch condition.control {
		case flowNone:
		case flowBreak, flowContinue:
			carried := 0
			if condition.control == flowBreak {
				carried = condition.status
			}
			if !r.loops.consume() {
				return lineResult{status: carried, control: condition.control}
			}
			if condition.control == flowBreak {
				return lineResult{status: carried}
			}
			continue
		default:
			return condition
		}
		if node.kind == loopWhile && condition.status != 0 || node.kind == loopUntil && condition.status == 0 {
			return lineResult{status: status}
		}
		bodyStatus, control := r.executeProgram(ctx, node.body, condition.status)
		status, savedStatus = bodyStatus, bodyStatus
		if ctx.Err() != nil {
			return lineResult{status: contextStatus(ctx)}
		}
		switch control {
		case flowNone:
		case flowContinue:
			// `continue 2` has to leave this loop and resume the one outside it,
			// so a level that is not ours is passed up as-is: the parent loop
			// sees flowContinue and continues, which is exactly the meaning.
			if !r.loops.consume() {
				return lineResult{status: 0, control: flowContinue}
			}
			status, savedStatus = 0, 0
		case flowBreak:
			// The break's own status: 0, but for bash mode's count out of range, 1.
			if !r.loops.consume() {
				return lineResult{status: status, control: flowBreak}
			}
			return lineResult{status: status}
		default:
			return lineResult{status: status, control: control}
		}
	}
}

func (r *Runtime) executeTypedFor(ctx context.Context, node loopNode, savedStatus int) lineResult {
	r.loops.enter()
	defer r.loops.leave()
	// A `<(command)` in the list lasts the whole loop; see heldSubstitutions.
	defer r.releaseSubstitutions(r.expansion.held())
	status := 0
	if node.overArguments {
		return r.executeForOverArguments(ctx, node, savedStatus)
	}
	// The list is expanded whole before the first turn, as POSIX 2.9.4.2 has it and both
	// references do. Each word was expanded as the loop reached it, after the turns before
	// had assigned the variable, so `a=a; for a in u $a` gave u twice, and a later word that
	// failed to expand did so after the turns before it had run.
	var values []string
	for _, item := range node.values {
		if ctx.Err() != nil {
			return lineResult{status: contextStatus(ctx)}
		}
		values = append(values, r.expandCommandWord(ctx, item, savedStatus)...)
		if r.shellErrorRaised() {
			return r.shellErrorResult()
		}
	}
	for _, value := range values {
		// Each turn is a command of its own to the DEBUG trap, on the loop's line.
		if result, ended := r.debugTrapHead(ctx, node.line, loopHead(node), savedStatus); ended {
			if result.control == flowNone {
				// A turn passed over; see extdebug.go.
				continue
			}
			return result
		}
		r.traceHead(ctx, loopHead(node), savedStatus)
		if r.assignVar(node.name, value) != 0 {
			return r.loopVariableRefused()
		}
		bodyStatus, control := r.executeProgram(ctx, node.body, savedStatus)
		status, savedStatus = bodyStatus, bodyStatus
		if ctx.Err() != nil {
			return lineResult{status: contextStatus(ctx)}
		}
		switch control {
		case flowNone:
		case flowContinue:
			if !r.loops.consume() {
				return lineResult{status: 0, control: flowContinue}
			}
			status, savedStatus = 0, 0
		case flowBreak:
			// The break's own status: 0, but for bash mode's count out of range, 1.
			if !r.loops.consume() {
				return lineResult{status: status, control: flowBreak}
			}
			return lineResult{status: status}
		default:
			return lineResult{status: status, control: control}
		}
	}
	return lineResult{status: status}
}

func (r *Runtime) executeTypedCase(ctx context.Context, node caseNode, savedStatus int) lineResult {
	r.enterLine(node.line)
	// A `<(command)` in the word or a pattern lasts until the case is done; see heldSubstitutions.
	defer r.releaseSubstitutions(r.expansion.held())
	// Not split, and neither is a pattern (caseArmMatches): POSIX 2.9.4.3 gives the word
	// and the patterns every expansion but field splitting. Both were split and cut to the
	// first field, so `x="a b"; case $x in "a b")` matched nothing, where it matches in
	// busybox-w32 and bash 5.3 alike, and `case $@ in` saw only "$1".
	if result, ended := r.debugTrapHead(ctx, node.line, caseHead(node), savedStatus); ended {
		return result
	}
	r.traceHead(ctx, caseHead(node), savedStatus)
	values := r.expandingAssignment().expandWord(ctx, node.word, savedStatus)
	if r.shellErrorRaised() {
		return r.shellErrorResult()
	}
	value := ""
	if len(values) > 0 {
		value = values[0]
	}
	status := 0
	// runNext is set by a `;&` terminator: the arm below runs without its pattern
	// being tested at all, which is the whole difference between `;&` and `;;&`.
	runNext := false
	for _, arm := range node.arms {
		matched := runNext || r.caseArmMatches(ctx, arm, value, savedStatus)
		// A pattern's expansion error is the case command's: it was left raised, and the next
		// command, on another line, was the one abandoned for it.
		if r.shellErrorRaised() {
			return r.shellErrorResult()
		}
		if !matched {
			continue
		}
		bodyStatus, control := r.executeProgram(ctx, arm.body, savedStatus)
		status = bodyStatus
		if control != flowNone {
			return lineResult{status: status, control: control}
		}
		switch arm.terminator {
		case ";;&":
			// Keep testing the patterns below. Measured: `case a in a) one ;;& a) two ;;`
			// prints both.
			runNext = false
		case ";&":
			runNext = true
		default:
			return lineResult{status: status}
		}
	}
	return lineResult{status: status}
}

// An arm matches when any one of its `|`-separated patterns does. The pattern
// is matched rather than compared, so `*`, `?`, and bracket expressions mean
// what POSIX 2.13.1 says they mean and not just the two literals -- an exact
// string and a lone `*` -- that used to be recognised here.
func (r *Runtime) caseArmMatches(ctx context.Context, arm caseArmNode, value string, savedStatus int) bool {
	for _, candidate := range arm.patterns {
		if r.matchWordPattern(r.casePattern(ctx, candidate, savedStatus), value) {
			return true
		}
	}
	return false
}

// executeForOverArguments is `for name; do ... done`, whose list is the positional
// parameters. Written separately from the word-list loop because the values need no
// expansion -- they are already the parameters, and expanding them again would split
// one holding a blank.
// loopVariableRefused ends a loop whose variable would not take the next value: a
// readonly name, which assignVar has reported and made a shell error. The loops
// used to write the variable themselves, past the readonly check and past the
// environment -- `export x; for x in 5` left a child seeing the old value.
func (r *Runtime) loopVariableRefused() lineResult {
	if r.shellErrorRaised() {
		return r.shellErrorResult()
	}
	return lineResult{status: 1}
}

func (r *Runtime) executeForOverArguments(ctx context.Context, node loopNode, savedStatus int) lineResult {
	status := 0
	// The parameters as they are now, whatever a turn makes of them: `set --` in the body
	// wrote over the list the loop was walking, so `for a; do set -- q r s; done` went on
	// with r and s where both references go on with the arguments it began with.
	for _, value := range append([]string(nil), r.params.values...) {
		if ctx.Err() != nil {
			return lineResult{status: contextStatus(ctx)}
		}
		if result, ended := r.debugTrapHead(ctx, node.line, loopHead(node), savedStatus); ended {
			if result.control == flowNone {
				// A turn passed over; see extdebug.go.
				continue
			}
			return result
		}
		r.traceHead(ctx, loopHead(node), savedStatus)
		if r.assignVar(node.name, value) != 0 {
			return r.loopVariableRefused()
		}
		bodyStatus, control := r.executeProgram(ctx, node.body, savedStatus)
		status, savedStatus = bodyStatus, bodyStatus
		switch control {
		case flowNone:
		case flowContinue:
			if !r.loops.consume() {
				return lineResult{status: 0, control: flowContinue}
			}
			status, savedStatus = 0, 0
		case flowBreak:
			// The break's own status: 0, but for bash mode's count out of range, 1.
			if !r.loops.consume() {
				return lineResult{status: status, control: flowBreak}
			}
			return lineResult{status: status}
		default:
			return lineResult{status: status, control: control}
		}
	}
	return lineResult{status: status}
}
