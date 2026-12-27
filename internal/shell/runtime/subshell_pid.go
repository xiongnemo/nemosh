package runtime

import (
	"context"
	"os"
	"sync"
	"sync/atomic"
)

// $BASHPID in a subshell. bash forks one, so it is a process with a pid; here it runs in the
// shell's process, and the variable said the shell's own pid, which `( kill $BASHPID )` then ended.
// Each gets a number of its own the first time it asks, and kill knows whose it is.
//
// Windows' pids are multiples of four, so a number that is not is no process's, and none can become
// one while a script holds it. It means nothing outside this shell: Windows ignores a pid's low two
// bits, and taskkill given one would take the process four divides it to.

// subshellSelf is a subshell, a substitution or a pipeline's stage as a signal sees it: how it is
// ended, where a signal it has a trap for goes, and its number once it has asked for one.
type subshellSelf struct {
	pid     int
	end     context.CancelCauseFunc
	signals atomic.Pointer[signalInbox]
}

// subshellPIDs is which number is which subshell's, for the shell and all its subshells.
type subshellPIDs struct {
	mu   sync.Mutex
	last int
	live map[int]*subshellSelf
}

// of is self's number, given it now if it has none.
func (s *subshellPIDs) of(self *subshellSelf) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if self.pid != 0 {
		return self.pid
	}
	if s.live == nil {
		s.live, s.last = map[int]*subshellSelf{}, os.Getpid()
	}
	s.last++
	if s.last%4 == 0 {
		s.last++
	}
	self.pid = s.last
	s.live[self.pid] = self
	return self.pid
}

// forget is self's end: its number is nothing's any more.
func (s *subshellPIDs) forget(self *subshellSelf) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if self.pid != 0 {
		delete(s.live, self.pid)
	}
}

// signal sends the subshell whose number is pid a signal, as kill sends a job one: its trap runs
// if it has set one, and it ends by the signal if not. It answers whether pid is a subshell's.
func (s *subshellPIDs) signal(pid, signal int) bool {
	s.mu.Lock()
	self := s.live[pid]
	s.mu.Unlock()
	if self == nil {
		return false
	}
	if signal == 0 || signal != 9 && self.signals.Load().offer(signal) {
		return true
	}
	self.end(jobSignal(signal))
	return true
}

// asSubshell gives r the identity of a subshell that end ends, until release.
func (r Runtime) asSubshell(end context.CancelCauseFunc) (Runtime, func()) {
	self := &subshellSelf{end: end}
	r.self = self
	return r, func() {
		if r.special != nil {
			r.special.subshells.forget(self)
		}
	}
}

// processID is $BASHPID: the process's, but in a subshell the subshell's own number.
func (r *Runtime) processID() int {
	if r.self == nil || r.special == nil {
		return os.Getpid()
	}
	return r.special.subshells.of(r.self)
}

// ownSignals gives a subshell that sets a trap somewhere for the signal to be sent to. One that
// sets none has nothing to catch with, a trap its parent set being the parent's.
func (r *Runtime) ownSignals() {
	if r.signals == nil && r.self != nil {
		r.signals = newSignalInbox()
		r.self.signals.Store(r.signals)
	}
}
