package runtime

import (
	"context"
	"errors"
)

// A signal that comes while the shell itself waits, in `wait` or `read`, does not wait for it to
// end, as it waits for a command: its trap runs at once, as bash runs it. `wait` then answers 128
// and the signal, which is what makes `trap cleanup TERM; while :; do sleep 60 & wait $!; done` end
// when it is told to; `read`, and `wait` when the signal is CHLD, go on waiting.

// interrupted is ctx until a signal with a trap that runs something arrives, which ends it with
// that signal as the cause. One already waiting ends it now. The second result stops the watch.
func (b *signalInbox) interrupted(ctx context.Context) (context.Context, func()) {
	if !b.running() {
		return ctx, func() {}
	}
	ctx, end := context.WithCancelCause(ctx)
	b.mu.Lock()
	b.interrupt = end
	if len(b.pending) > 0 {
		end(jobSignal(b.pending[0]))
	}
	b.mu.Unlock()
	if b.window.Load() {
		go b.watchWindow(ctx)
	}
	return ctx, func() {
		b.mu.Lock()
		b.interrupt = nil
		b.mu.Unlock()
		end(context.Canceled)
	}
}

// running is whether any signal has a trap that runs something.
func (b *signalInbox) running() bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, runs := range b.caught {
		if runs {
			return true
		}
	}
	return false
}

// errTrapEnded is a wait that a trap run in the middle of it ended, with the script.
var errTrapEnded = errors.New("a trap ended the script")

// throughSignals runs wait, which returns ctx's error if ctx ends. A CHLD's trap runs and wait goes
// on; any other signal's ends it, and is the error, and the trap runs once the builtin has answered.
func (r *Runtime) throughSignals(ctx context.Context, wait func(context.Context) error) error {
	for {
		waiting, stop := r.signals.interrupted(ctx)
		err := wait(waiting)
		signal, signalled := ExitSignal(waiting)
		stop()
		if err == nil || ctx.Err() != nil || !signalled {
			return err
		}
		if signal != childSignal {
			return jobSignal(signal)
		}
		if r.runArrived(ctx) {
			return errTrapEnded
		}
	}
}

// waitStatus is what a wait that err ended answers.
func waitStatus(ctx context.Context, err error) int {
	if signal, ok := errors.AsType[jobSignal](err); ok && ctx.Err() == nil {
		return 128 + int(signal)
	}
	if errors.Is(err, errTrapEnded) {
		return 0
	}
	return contextStatus(ctx)
}

// runArrived runs, in the middle of a builtin, the traps of the signals that have arrived. It
// reports whether one ended the script, or left the loop or function around the builtin: the
// builtin then answers 0 at once and the boundary after it takes that ending.
func (r *Runtime) runArrived(ctx context.Context) bool {
	result := r.deliverSignals(ctx, lineResult{})
	if result.control == flowNone {
		return false
	}
	r.signals.owed = result
	return true
}
