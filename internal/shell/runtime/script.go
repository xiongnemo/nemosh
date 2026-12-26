package runtime

import (
	"context"
	"fmt"
)

func (r Runtime) RunScript(ctx context.Context, script string) int {
	if r.initErr != nil {
		fmt.Fprintf(r.streams.Stderr, "%s%v\n", r.diagnosticPrefix(), r.initErr)
		return 1
	}
	// The shell ends when a write of its own finds no reader; see pipe_stage.go.
	ctx, r, release := r.ownStage(ctx, true)
	defer release()
	// The synchronous guard. In an interactive session this is per command, which
	// is what lets the session outlive a defect instead of dying with it.
	return r.guardedStatus("running a command", func() int {
		return r.runScript(ctx, script, true)
	})
}

func (r Runtime) runScript(ctx context.Context, script string, runExitTrap bool) int {
	status, _ := r.runScriptFrom(ctx, script, 1, runExitTrap, 0, r.scriptFile != "")
	return status
}

// runScriptResult is runScriptFrom for a text that is not a file's.
func (r Runtime) runScriptResult(ctx context.Context, script string, first int, runExitTrap bool, savedStatus int) (int, flowControl) {
	return r.runScriptFrom(ctx, script, first, runExitTrap, savedStatus, false)
}

// runScriptFrom parses script as beginning on source line first, for $LINENO: 1 for a
// script of its own, the running command's line for eval. savedStatus is `$?` as the text
// begins: eval's and a sourced file's is the status before them, as both references have it.
// It was 0, so `false; eval 'echo $?'` said 0. Text that runs nothing answers 0, as there. file is
// whether it is a script's or a sourced file's, whose lines set -v writes; see script_echo.go.
func (r Runtime) runScriptFrom(ctx context.Context, script string, first int, runExitTrap bool, savedStatus int, file bool) (int, flowControl) {
	var prepared Script
	var parseErr error
	if !r.BashMode() {
		prepared, parseErr = parseScriptAt(script, first)
		r.sayParseWarnings(prepared)
	}
	status := 0
	control := flowNone
	switch {
	// In bash mode a script is read as bash reads one, a command at a time with the aliases then
	// in force, and so are eval's text and a sourced file; see script_chunks.go.
	case r.BashMode() && runExitTrap:
		whilePinned(ctx, func() { status, control, parseErr = r.runChunks(ctx, script, first, 0, true) })
	case r.BashMode():
		status, control, parseErr = r.runChunks(ctx, script, first, savedStatus, false)
	case parseErr == nil && file && r.echoingScript(script):
		lines := splitLines(script)
		text := &readText{lines: lines, first: first, end: len(lines), print: r.aliasReading()}
		whilePinned(ctx, func() { status, control, _ = r.runRead(ctx, prepared.program, savedStatus, runExitTrap, text) })
	// The script's own run, the one with an EXIT trap to run, is the top level; eval and
	// `.` are not.
	case parseErr == nil && runExitTrap:
		whilePinned(ctx, func() { status, control = r.executeTopLevel(ctx, prepared.program) })
	case parseErr == nil && len(prepared.program) > 0:
		status, control = r.executeRead(ctx, prepared.program, savedStatus)
	}
	if parseErr != nil && control == flowNone {
		fmt.Fprintf(r.streams.Stderr, "%s: %v\n", r.diagnosticName(), parseErr)
		r.sayAliasSyntax(script)
		status = 2
		if runExitTrap {
			return r.runExitTrap(context.WithoutCancel(ctx), status), flowNone
		}
		// Text eval or . reads that does not parse is a syntax error, which ends a script, `||
		// echo handled` or not, as busybox ends it and POSIX 2.8.1 has it, and only the line at
		// a prompt; see flowAbort. It went on with 2, as bash goes on outside its POSIX mode,
		// which bash mode takes. Under command it ends only the eval; see plainResult.
		if r.BashMode() {
			return status, flowNone
		}
		return status, flowAbort
	}
	if runExitTrap && control != flowExec {
		if status == 130 && isShellInterrupt(ctx) {
			r.runInterruptTrap(context.WithoutCancel(ctx), status)
		}
		// A signal that ended the script with a trap set for it: a final one (see
		// ReceiveSignals). One nothing caught has no trap to run.
		if signal, ok := ExitSignal(ctx); ok {
			trap, _ := signalTraps(signal)
			r.runTrap(context.WithoutCancel(ctx), trap, status)
		}
		status = r.runExitTrap(context.WithoutCancel(ctx), status)
	}
	if control == flowExec {
		r.lifecycle.exitSuppressed = true
	}
	return status, control
}

// CloseBatch ends a shell that ran a script or a command, and answers the status it ends with,
// which an `exit` in its EXIT trap decides when there is one.
func (r Runtime) CloseBatch(savedStatus int) int {
	status := savedStatus
	if !r.lifecycle.exitSuppressed {
		status = r.runExitTrap(context.Background(), savedStatus)
	}
	r.jobScope.seal()
	// A descriptor an `exec` redirect opened belongs to the shell and outlives
	// every command that ran under it, so closing the shell is the only place
	// it can be released. Everything else in the table is borrowed and closing
	// it is a no-op. Reported before the table goes, since the report itself
	// needs a descriptor to come out of.
	if err := r.fds.closeAll(); err != nil {
		fmt.Fprintf(r.streams.Stderr, "%s%v\n", r.diagnosticPrefix(), err)
	}
	// After the descriptors, whose closing is the end of input a `>(cmd)` reading from an
	// `exec` redirect waits for: `exec > >(tee log)` has all of its log once this returns.
	if r.substitutions != nil {
		r.substitutions.Wait()
	}
	return status
}

func (r Runtime) executePrepared(ctx context.Context, script Script) (int, flowControl) {
	return r.executeTypedScript(ctx, script)
}

// runExitTrap runs the EXIT trap and answers the status the shell ends with: the one it had,
// or the one an `exit` in the trap gave, as both references end -- a script, a subshell and a
// command substitution alike. `trap 'exit 42' EXIT` ended with the status before the trap.
func (r Runtime) runExitTrap(ctx context.Context, savedStatus int) int {
	if result := r.runTrap(ctx, trapExit, savedStatus); result.control == flowExit {
		return result.status
	}
	return savedStatus
}

func (r Runtime) runInterruptTrap(ctx context.Context, savedStatus int) {
	r.runTrap(ctx, trapINT, savedStatus)
}

func (r Runtime) runTrap(ctx context.Context, name trapName, savedStatus int) lineResult {
	command := r.traps[name]
	if command == "" || r.trapRunning[name] {
		return lineResult{status: savedStatus}
	}
	if name == trapExit {
		delete(r.traps, name)
	}
	r.trapRunning[name] = true
	defer delete(r.trapRunning, name)
	if name != trapExit {
		defer r.tracingDeeper()()
	}
	defer r.savePipeStatus()()
	prepared, err := r.parseHere(command)
	if err != nil {
		fmt.Fprintf(r.streams.Stderr, "trap %s: %v\n", name, err)
		return lineResult{status: savedStatus}
	}
	// An `exit` in the action with no status ends with the one the trap was entered with, as
	// POSIX has it and both references do: `trap 'echo bye; exit' EXIT; false` ends with 1, not
	// with the echo's 0.
	entered := savedStatus
	r.trapStatus = &entered
	status, control := r.executeRead(ctx, prepared.program, savedStatus)
	return lineResult{status: status, control: control}
}

// sayParseWarnings says what the parse of a script it accepted had to say of it, before any
// of it runs, as bash says it while reading: a heredoc the end of the script closed.
func (r Runtime) sayParseWarnings(script Script) {
	for _, warning := range script.warnings {
		fmt.Fprintln(r.streams.Stderr, r.diagnosticName()+": "+warning)
	}
}
