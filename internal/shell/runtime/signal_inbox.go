package runtime

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"syscall"

	"github.com/xiongnemo/nemosh/internal/applets"
	"github.com/xiongnemo/nemosh/internal/proc"
)

// A signal `kill` sends a background job, step three of docs/design/background-processes.md.
// The job's trap for it runs when the command in progress has finished. That is when bash
// runs one: `(trap 'echo got' TERM; sleep 1; echo after) & kill $!` prints got, then after.
// A `trap ''` makes the job ignore it. Anything else ends the job, and its EXIT trap still
// runs; the status is 128+n. busybox-w32 cannot run a trap for a signal at all, since
// every kill there ends the target, so here bash is the reference.
//
// The inbox holds a signal until the job reaches a boundary, which the job's own goroutine
// does. The sender is another goroutine, and the job's trap table is not safe to read from
// there, so the inbox keeps its own copy of the one thing the sender needs to know: whether
// the signal has a trap or is ignored. When it has neither, offer refuses it, because the
// default action is the sender's to take.

type signalInbox struct {
	mu sync.Mutex
	// caught is the signals with a trap: true for one that runs something, false for `trap ''`.
	caught  map[int]bool
	pending []int
	waiting atomic.Bool
	// children and window are whether CHLD's trap and WINCH's run something, asked after every
	// command.
	children, window atomic.Bool
	// interrupt ends the `wait` or `read` in progress; see interrupted.
	interrupt context.CancelCauseFunc
	// outside is where the signals other processes send arrive, and exits whether there is an EXIT
	// trap, which a signal nothing catches is then caught to run; see signal_outside.go.
	outside *outsideSignals
	exits   bool
	// owed is how a trap run inside a builtin ended the script; see runArrived.
	owed lineResult
	// size is the console's size when it was last looked at.
	size windowSize
}

func newSignalInbox() *signalInbox {
	return &signalInbox{caught: map[int]bool{}}
}

// offer holds signal for the next boundary if a trap catches it, and reports whether it was
// answered: one that an empty trap ignores, or that does nothing by default, is, and needs nothing
// more. A nil inbox belongs to a subshell, which a signal is never addressed to.
func (b *signalInbox) offer(signal int) bool {
	if b == nil {
		return proc.Ignored(signal)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	runs, caught := b.caught[signal]
	if !caught {
		return proc.Ignored(signal)
	}
	if runs {
		b.hold(signal)
	}
	return true
}

// raise holds signal for the next boundary whether or not anything catches it: the shell has
// sent it to itself, and the default action is its own to take there. It reports whether
// there was an inbox to hold it.
func (b *signalInbox) raise(signal int) bool {
	if b.offer(signal) {
		return true
	}
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.hold(signal)
	return true
}

// hold is under b.mu.
func (b *signalInbox) hold(signal int) {
	b.pending = append(b.pending, signal)
	b.waiting.Store(true)
	if b.interrupt != nil {
		b.interrupt(jobSignal(signal))
	}
}

// catch records whether name's signal is caught, as `trap` arms or resets it.
func (b *signalInbox) catch(name trapName, action string) {
	signal := signalNumber(name)
	if b == nil || signal == 0 && name != trapExit {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	set, runs := action != "-", action != "-" && action != ""
	switch signal {
	case 0:
		b.exits = runs
	case childSignal:
		b.children.Store(runs)
	case windowSignal:
		b.window.Store(runs)
		if runs {
			b.size, _ = consoleWindowSize()
		}
	}
	if signal != 0 {
		if set {
			b.caught[signal] = runs
		} else {
			delete(b.caught, signal)
		}
	}
	b.catchOutside()
}

func (b *signalInbox) take() []int {
	if b == nil || !b.waiting.Load() {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	pending := b.pending
	b.pending = nil
	b.waiting.Store(false)
	return pending
}

// setTrap arms or resets a trap. An action of "-" resets it.
func (r *Runtime) setTrap(name trapName, action string) {
	// A trap set or reset here is this shell's own from now on, and no longer the one a
	// subshell lists for its parent; see trap_listed.go.
	delete(r.listedTraps, name)
	if action == "-" {
		delete(r.traps, name)
	} else {
		r.traps[name] = action
	}
	if action != "-" {
		r.ownSignals()
	}
	r.signals.catch(name, action)
	if name == trapPIPE {
		r.pipeStage.dispose(dispositionOf(action))
	}
}

// deliverSignals runs the traps of the signals that arrived during the command that has
// just finished. The command's status is what `$?` is inside each trap and after them all,
// unless a trap ends the shell: `trap 'exit 3' TERM` is how a job says it was stopped.
func (r *Runtime) deliverSignals(ctx context.Context, result lineResult) lineResult {
	// SIGPIPE comes from the shell's own write, not from outside: see pipe_trap.go.
	if r.pipeStage.takeCaught() {
		if trapped := r.runTrap(ctx, trapPIPE, result.status); trapped.control != flowNone {
			return trapped
		}
	}
	if r.signals == nil {
		return result
	}
	if owed := r.signals.owed; owed.control != flowNone {
		r.signals.owed = lineResult{}
		return owed
	}
	r.signals.noteWindow()
	for _, signal := range r.signals.take() {
		name, _ := signalTraps(signal)
		action, set := r.traps[name]
		if !set && proc.Ignored(signal) {
			continue
		}
		if !set {
			// Reset between the send and now, so the default after all.
			return lineResult{status: 128 + signal, control: flowExit}
		}
		if action == "" {
			continue
		}
		trapped := r.runTrap(ctx, name, result.status)
		if trapped.control != flowNone {
			return trapped
		}
	}
	return result
}

// jobSignal is the cause a job's context ends with when a signal it does not catch ends it.
type jobSignal int

func (s jobSignal) Error() string { return fmt.Sprintf("signal %d", int(s)) }

// Is makes SIGINT sent to a job applets.ErrInterrupt, as the shell's own ^C is.
func (s jobSignal) Is(target error) bool {
	return target == applets.ErrInterrupt && s == jobSignal(syscall.SIGINT)
}
