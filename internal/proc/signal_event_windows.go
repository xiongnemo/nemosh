package proc

import (
	"fmt"
	"slices"
	"sync"

	"golang.org/x/sys/windows"
)

// A signal from another process. Windows has none, so a shell with a trap for one keeps a named
// event for it, `Global\nemosh-signal-PID-N`, and Terminate sets that event instead of ending the
// process: the event being there is what says the signal is caught. A shell that catches nothing
// has no events, no thread waiting on any, and is ended as before.
//
// An event and not a pipe or a window message, since it is what a pending signal is: set or not,
// set twice the same as once, and gone with the process, so a pid used again finds none. Global,
// so that a service or an ssh session reaches a shell on the desktop; naming an event there takes
// no privilege. Its access is the token's default, the user's own and the system's.

func signalEventName(pid, signal int) (*uint16, error) {
	return windows.UTF16PtrFromString(fmt.Sprintf(`Global\nemosh-signal-%d-%d`, pid, signal))
}

// raiseSignalEvent hands signal to pid if pid catches it, and reports whether it did.
func raiseSignalEvent(pid, signal int) bool {
	name, err := signalEventName(pid, signal)
	if err != nil {
		return false
	}
	event, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, name)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(event)
	return windows.SetEvent(event) == nil
}

// SignalEvents are the signals this process catches, and what is done with each that comes.
type SignalEvents struct {
	pid     int
	deliver func(signal int)

	mu     sync.Mutex
	events map[int]windows.Handle
	// dropped are the events of signals no longer caught, which only the waiting goroutine may
	// close: closing a handle another thread waits on is undefined.
	dropped []windows.Handle
	changed windows.Handle
	closed  bool
}

// NewSignalEvents catches nothing until Catch says what. deliver runs on a goroutine of its own.
func NewSignalEvents(pid int, deliver func(signal int)) *SignalEvents {
	return &SignalEvents{pid: pid, deliver: deliver, events: map[int]windows.Handle{}}
}

// Catch makes signals the ones that are caught. An event that cannot be made -- a sandbox that
// may not name one, or a name somebody else holds -- leaves that signal ending the process, as it
// would have.
func (s *SignalEvents) Catch(signals []int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	altered := false
	for signal, event := range s.events {
		if !slices.Contains(signals, signal) {
			delete(s.events, signal)
			s.dropped = append(s.dropped, event)
			altered = true
		}
	}
	for _, signal := range signals {
		if _, held := s.events[signal]; held {
			continue
		}
		name, err := signalEventName(s.pid, signal)
		if err != nil {
			continue
		}
		event, err := windows.CreateEvent(nil, 0, 0, name)
		if err != nil {
			// ERROR_ALREADY_EXISTS comes with a handle to an event that is not this one's.
			if event != 0 {
				_ = windows.CloseHandle(event)
			}
			continue
		}
		s.events[signal] = event
		altered = true
	}
	if !altered {
		return
	}
	if s.changed == 0 {
		changed, err := windows.CreateEvent(nil, 0, 0, nil)
		if err != nil {
			return
		}
		s.changed = changed
		go s.wait()
		return
	}
	_ = windows.SetEvent(s.changed)
}

// Close catches nothing more.
func (s *SignalEvents) Close() {
	s.Catch(nil)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if s.changed != 0 {
		_ = windows.SetEvent(s.changed)
	}
}

// watched is what to wait on now, the change event first, and the signal each of the rest is.
func (s *SignalEvents) watched() ([]windows.Handle, []int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, event := range s.dropped {
		_ = windows.CloseHandle(event)
	}
	s.dropped = nil
	if s.closed {
		_ = windows.CloseHandle(s.changed)
		return nil, nil
	}
	handles, signals := []windows.Handle{s.changed}, []int{0}
	for signal, event := range s.events {
		handles, signals = append(handles, event), append(signals, signal)
	}
	return handles, signals
}

func (s *SignalEvents) wait() {
	for {
		handles, signals := s.watched()
		if handles == nil {
			return
		}
		index, err := windows.WaitForMultipleObjects(handles, false, windows.INFINITE)
		if err != nil || int(index) >= len(handles) {
			return
		}
		if index > 0 {
			s.deliver(signals[index])
		}
	}
}
