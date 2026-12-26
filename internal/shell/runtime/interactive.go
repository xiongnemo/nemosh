package runtime

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

type InteractiveResult struct {
	Status int
	Exited bool
}

type interactiveState struct {
	status int
	closed bool
	// session marks a shell that is talking to a person rather than running a script,
	// which is what decides whether backgrounding a command announces the job. Copied
	// along with the rest of this struct into every snapshot, which is what a background
	// launch deeper in an expansion needs -- and read-only after RunInteractive sets it,
	// so the copying that cost `$?` its status cannot cost this anything.
	session bool
	// stage marks a pipeline stage's shell, which is not the session's own; see announcesJobs.
	stage bool
	// keyCommand marks a bind -x command running, which no line of its own in the history
	// stands for; see fcNewest.
	keyCommand bool
	// escapesHinted is whether the input running had a hint said of a backslash outside quotes,
	// which cd does not say again; see sayHints. Beside the other flags, where it costs a Runtime
	// nothing it is copied with.
	escapesHinted bool
	// linesRead is how many lines the session has parsed, which its $LINENO counts on from.
	linesRead int
	// refused is the input whose parse failed last, which the report of it says more of; see
	// sayAliasSyntax.
	refused string
}

// ParseSessionInput parses what a session has read so far, numbering it on from the lines
// before it: busybox's $LINENO counts a session's lines, and a function defined at a
// prompt reports the lines it was typed on. Input still waiting for more lines is not
// counted yet, because it comes back whole with them. It carries the hints the prompt says
// of it before it runs; see escape_hint.go.
func (r *Runtime) ParseSessionInput(source string) (Script, error) {
	budget := &parseBudget{numbering: lineNumbering{first: r.interactive.linesRead + 1}, session: true, aliases: r.readingAliases(), bash: r.BashMode(), hintEscapes: true}
	script, err := parseBudgeted(source, budget)
	if err == nil {
		script.hints = budget.hints
		if r.options.verbose {
			r.echoLines([]string{source})
		}
	}
	if !errors.Is(err, ErrIncompleteScript) {
		r.interactive.linesRead += strings.Count(strings.TrimSuffix(source, "\n"), "\n") + 1
	}
	r.interactive.refused = ""
	if err != nil {
		r.interactive.refused = source
	}
	return script, err
}

// IgnoresEOF is `set -o ignoreeof`: an end of input at the prompt is refused rather than
// taken as `exit`.
func (r Runtime) IgnoresEOF() bool { return r.options.ignoreEOF }

func (r *Runtime) RunInteractive(ctx context.Context, script Script) InteractiveResult {
	if r.initErr != nil {
		fmt.Fprintf(r.streams.Stderr, "%s%v\n", r.diagnosticPrefix(), r.initErr)
		r.interactive.status = 1
		return InteractiveResult{Status: 1, Exited: r.interactive.closed}
	}
	r.interactive.session = true
	r.sayHints(script)
	status := r.interactive.status
	control := flowNone
	if len(script.program) > 0 {
		r.countCommand()
		whilePinned(ctx, func() { status, control = r.executeRead(ctx, script.program, status) })
		if status == 130 && isShellInterrupt(ctx) {
			r.runInterruptTrap(context.WithoutCancel(ctx), status)
		}
		r.interactive.status = status
	}
	status = r.endSession(ctx, control, status)
	return InteractiveResult{Status: status, Exited: r.interactive.closed}
}

func (r *Runtime) ReportInteractiveParseError(err error) {
	fmt.Fprintf(r.streams.Stderr, "%s: %v\n", r.diagnosticName(), err)
	r.sayAliasSyntax(r.interactive.refused)
	r.interactive.status = 2
}

func (r *Runtime) CloseInteractive(ctx context.Context) int {
	status := r.interactive.status
	if !r.interactive.closed {
		r.interactive.closed = true
		if !r.lifecycle.exitSuppressed {
			status = r.runExitTrap(context.WithoutCancel(ctx), status)
		}
		r.jobScope.seal()
	}
	return status
}
