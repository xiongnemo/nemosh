package runtime

import (
	"context"
	"fmt"
	"strings"
)

func (r *Runtime) execBuiltin(ctx context.Context, args []string) int {
	if len(args) == 0 {
		return 0
	}
	return r.runCommand(ctx, args)
}

// execRedirect is `exec` with redirections and no command: POSIX 2.14 says the
// redirections apply to the shell itself and stay in force for the rest of the
// script. Nemosh dropped them on the floor, so `exec > log` reported success,
// created no file, and left output going where it always had.
//
// The shell's own table is rebound in place rather than cloned, because the
// streams are descriptor views that read the table at write time -- rebinding
// fd 1 here is exactly what makes every later command follow it.
func (r *Runtime) execRedirect(operations []redirectOperation) int {
	if len(operations) == 0 {
		return 0
	}
	// A special builtin's failed redirection ends the script, as busybox has it: `exec >log`
	// with no such directory went on writing where it had been. See withAppliedRedirectsFor; bash
	// mode's goes on, status 1, as bash's outside its POSIX mode.
	if err := r.applyRedirectOperations(r.fds, operations); err != nil {
		r.reportFailedRedirection(err)
		if r.specialErrorsEndScript() {
			r.raiseShellErrorWith(1)
		}
		return 1
	}
	return 0
}

// execCommand is exec with a command, once its redirections are made, which `exec prog >log 2>&1` had
// none of: they were passed over, and the program wrote where the shell did.
//
// A command that is not there ends a script, with its EXIT trap run, as both references end one, but
// not a session, nor under bash's execfail a script.
func (r *Runtime) execCommand(ctx context.Context, command []string, request execRequest, assignments []assignment) lineResult {
	missing := len(r.commandKinds(command[0])) == 0
	// A prefix assignment is in the environment of the command exec runs, as it is for
	// any command: `pre=x exec printenv pre` says x in both references. It was made in
	// the shell alone, and the command never saw it.
	runner := *r
	if temporary := r.withLocalAssignments(assignments); temporary != nil {
		runner = *temporary
	}
	if request.clearEnv {
		// An applet asks the shell for its environment, and reads this one.
		runner.detach()
		runner.env = NewEnvironment(nil)
	}
	status := 127
	if missing && !strings.ContainsAny(command[0], `/\`) {
		fmt.Fprintf(r.streams.Stderr, "%sexec: %s: not found\n", r.diagnosticPrefix(), command[0])
	} else {
		status = runner.execBuiltin(runner.execContext(ctx, command, request), command)
	}
	// An exec that failed leaves the shell running, with its arrays as they were.
	r.restoreShadowed(runner)
	switch {
	case !missing:
		return lineResult{status: status, control: flowExec}
	case r.options.execFail || r.interactive.session && r.subshellDepth == 0:
		return lineResult{status: status}
	}
	return lineResult{status: status, control: flowExit}
}
