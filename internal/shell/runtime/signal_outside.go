package runtime

import (
	"context"
	"os"

	"github.com/xiongnemo/nemosh/internal/proc"
)

// Signals another process sends, a job's `kill $$` among them, since a job is a process:
// `(sleep 5; kill -ALRM $$) &` is how a script gives itself a time limit, and `kill $(cat pid)` how
// one is told to stop. Both ended the shell with no trap run, as busybox-w32's do. What is caught
// is announced to other processes, and their kill hands the signal over; see proc.SignalEvents.

// outsideSignals is the shell's own end of that. A subshell has none, having no pid.
type outsideSignals struct {
	events *proc.SignalEvents
	// end ends the shell by a signal it has no trap for but whose EXIT trap must run. Nil at a
	// prompt, which such a signal ends as it always has.
	end func(signal int)
}

// listen has signals from other processes arrive until the function it answers is called.
func (b *signalInbox) listen(end func(signal int)) func() {
	if b == nil {
		return func() {}
	}
	outside := &outsideSignals{end: end}
	outside.events = proc.NewSignalEvents(os.Getpid(), func(signal int) {
		if !b.offer(signal) && end != nil {
			end(signal)
		}
	})
	b.mu.Lock()
	defer b.mu.Unlock()
	b.outside = outside
	b.catchOutside()
	return func() {
		b.mu.Lock()
		b.outside = nil
		b.mu.Unlock()
		outside.events.Close()
	}
}

// catchOutside announces what is caught now. HUP, INT, QUIT and TERM are too when there is an EXIT
// trap and nothing else for them: bash runs it when one of them ends a script, `trap 'rm -f $tmp'
// EXIT` being how most scripts clean up, and ended at once it would not run. It is under b.mu.
func (b *signalInbox) catchOutside() {
	if b.outside == nil {
		return
	}
	var signals []int
	for signal := range b.caught {
		signals = append(signals, signal)
	}
	if b.exits && b.outside.end != nil {
		for _, signal := range [...]int{1, 2, 3, 15} {
			if _, caught := b.caught[signal]; !caught {
				signals = append(signals, signal)
			}
		}
	}
	b.outside.events.Catch(signals)
}

// ReceiveAtPrompt has a session's traps run for signals other processes send, until the function it
// answers is called. One that arrives while the prompt waits for a line runs after that line.
func (r Runtime) ReceiveAtPrompt() func() { return r.signals.listen(nil) }

// endedBy ends ctx by a signal.
func endedBy(end context.CancelCauseFunc) func(int) {
	return func(signal int) { end(jobSignal(signal)) }
}
