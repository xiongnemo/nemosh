package runtime

import (
	"context"
	"errors"
	"maps"
)

func (r *Runtime) snapshot(ctx context.Context) (Runtime, error) {
	return r.clone(ctx, true)
}

// subshellSnapshot is a snapshot for a subshell: a `( )`, a command or process
// substitution, a background job. Each is one deeper in $BASH_SUBSHELL, as bash counts
// them; a pipeline's stages are snapshots too, and bash does not count those. Each is a
// fork to `set -x` in a pipeline's stage; see trace_turn.go.
func (r *Runtime) subshellSnapshot(ctx context.Context) (Runtime, error) {
	return r.subshellSnapshotTracing(ctx, r.traceTurn.fork())
}

// subshellSnapshotTracing is a subshellSnapshot whose trace lines take the turn given.
func (r *Runtime) subshellSnapshotTracing(ctx context.Context, turn *traceTurn) (Runtime, error) {
	child, err := r.snapshot(ctx)
	child.subshellDepth++
	child.traceTurn = turn
	return child, err
}

func (r *Runtime) snapshotShared() (Runtime, error) {
	return r.clone(context.Background(), false)
}

// runOwnExitTrap is a subshell's end: its EXIT trap runs if the subshell set one itself,
// and not if the one it has is only the parent's, which fires once, when the parent exits.
// Both references agree: `(trap 'echo bye' EXIT; ...)` says bye as the subshell ends, which
// here it never did. The parent's traps stay visible to the subshell all the same, so the
// save-and-restore idiom `saved=$(trap)` sees them -- a command substitution started with an
// empty table, and that idiom saved nothing. It answers the status the subshell ends with,
// which an `exit` in the trap decides; see runExitTrap.
func (r *Runtime) runOwnExitTrap(ctx context.Context, inherited string, status int) int {
	if own := r.traps[trapExit]; own != "" && own != inherited {
		return r.runExitTrap(context.WithoutCancel(ctx), status)
	}
	return status
}

// inheritedTraps are the traps a snapshot starts with: all of them, except ERR unless
// `set -E` asks for it. In both references `(false)` fires the trap once, in the parent,
// for the subshell's status -- not a second time inside it. Nor DEBUG unless `set -T`, as in
// bash; see debug_trap.go.
func (r *Runtime) inheritedTraps() map[trapName]string {
	traps := cloneMap(r.traps)
	if !r.options.errTrace {
		delete(traps, trapERR)
	}
	if !r.options.funcTrace {
		delete(traps, trapDEBUG)
	}
	return traps
}

func (r *Runtime) clone(ctx context.Context, privateJobs bool) (Runtime, error) {
	paths := *r.paths
	table, err := r.fds.clone()
	if err != nil {
		return Runtime{}, err
	}
	jobs, commands := r.jobScope, r.commands
	lifecycle := &shellLifecycle{}
	// A subshell has no inbox: a signal is addressed to the shell or the job, and one
	// that arrives while a subshell runs is the shell's to deliver once it has finished.
	var signals *signalInbox
	if privateJobs {
		jobs = newPrivateJobScope(ctx, r.jobScope.supervisor)
		jobs.outer = r.jobScope
		commands = r.commands.fork()
	} else {
		lifecycle, signals = r.lifecycle, r.signals
	}
	traps := r.inheritedTraps()
	state := &shellState{
		lineEditor:  r.lineEditor,
		traceDepth:  r.traceDepth,
		self:        r.self,
		initErr:     r.initErr,
		registry:    r.registry,
		functions:   cloneMap(r.functions),
		vars:        cloneMap(r.vars),
		traps:       traps,
		listedTraps: r.droppedTraps(traps),
		trapRunning: r.runningInSnapshot(),
		signals:     signals,
		options:     r.options.clone(),
		expansion:   r.snapshotExpansionState(),
		aliases:     cloneMap(r.aliases),
		childCPU:    r.childCPU,
		history:     r.history,
		completions: r.completions,
		bindings:    r.bindings,
		commands:    commands,
		// A subshell starts with no pending break: `(break)` inside a loop does
		// not break the loop outside it, because the loop is not in the subshell.
		// It knows it is inside one, though, as busybox's forked subshell does: a
		// break or continue there ends the subshell -- `(echo B; break; echo C)` and
		// `$(echo pre; break; echo in)` stop at it -- where it was ignored and the
		// rest ran. See executeCompoundCommand, which keeps it from the loop.
		loops: &loopLevels{depth: r.loops.depth},
		// Shared: $SECONDS in a subshell counts from when the shell started, not
		// from when the subshell did.
		special: r.special,
		// Cloned rather than shared, and never omitted: see shellArrays.clone.
		arrays: r.arrays.clone(),
		// Cloned for the same reason arrays are: `(pushd /tmp)` must leave the
		// parent's stack alone. $SECONDS and history are the deliberate exceptions
		// above; a directory stack is not one of them.
		dirStack:      r.dirStack.clone(),
		substitutions: r.substitutions,
		appletFrames:  r.appletFrames,
		readonly:      cloneMap(r.readonly),
		attributes:    cloneMap(r.attributes),
		mutatedVars:   cloneMap(r.mutatedVars),
		mask:          &fileModeMask{value: r.mask.value},
		paths:         &paths,
		env:           r.env.clone(),
		jobScope:      jobs,
		lifecycle:     lifecycle,
	}
	return Runtime{
		shellState: state,
		streams:    table.streams(),
		fds:        table,
		params:     &parameters{name: r.params.name, values: append([]string(nil), r.params.values...), function: r.params.function, getopts: r.params.getopts},
		aliasChain: r.aliasChain,
		aliasView:  r.aliasView, // the line's, as its other commands have; see alias_view.go
		// locals belongs to a function call, and a snapshot is not inside
		// one: a subshell or a background worker that returns has nothing
		// of the caller's to restore. Bash mode's is a copy, a bash subshell
		// being in its function still; see copyLocals.
		locals: r.copyLocals(),
		frames: r.frames,
		// Where `set -e` is ignored -- a condition, the left of `||` -- it is ignored in
		// a subshell there too, even one that sets -e itself: `(set -e; false; echo x) ||
		// y` prints x in both references. The snapshot started with it cleared, so the
		// subshell stopped at false.
		errExitSuppressed: r.errExitSuppressed,
		traceTurn:         r.traceTurn,
		pipeStage:         r.pipeStage,
		scriptFile:        r.scriptFile,
		sourceDepth:       r.sourceDepth,
		functionDepth:     r.functionDepth,
		subshellDepth:     r.subshellDepth,
		interactive:       r.interactive,
	}, nil
}

func (r Runtime) withFDTable(table *fdTable) Runtime {
	r.fds = table
	r.streams = table.streams()
	return r
}

func (r *Runtime) withStreams(streams Streams) (Runtime, error) {
	if err := r.fds.bindBorrowedReader(0, streams.Stdin); err != nil {
		return *r, errors.Join(err, r.fds.closeAll())
	}
	if err := r.fds.bindBorrowedWriter(1, streams.Stdout); err != nil {
		return *r, errors.Join(err, r.fds.closeAll())
	}
	if err := r.fds.bindBorrowedWriter(2, streams.Stderr); err != nil {
		return *r, errors.Join(err, r.fds.closeAll())
	}
	return r.withFDTable(r.fds), nil
}

func cloneMap[K comparable, V any](source map[K]V) map[K]V {
	cloned := make(map[K]V, len(source))
	maps.Copy(cloned, source)
	return cloned
}
