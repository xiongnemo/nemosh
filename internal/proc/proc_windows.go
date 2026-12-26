//go:build windows

package proc

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// AbortSignal is ABRT's number: 22 on Windows, as MinGW's signal.h has it and busybox-w32
// lists it, where Go's syscall package says 6.
const AbortSignal = 22

// stillActive is STILL_ACTIVE, what GetExitCodeProcess reports for a process that
// has not exited.
const stillActive = 259

// Terminate stops a process.
//
// Windows has no signals, so busybox does what this does: open the process and
// call TerminateProcess, with a comment saying plainly that it is not gentle --
// the target gets no chance to close handles or remove lock files
// (win32/process.c:900-910). Every signal therefore lands the same way, and that
// comment is the honest description of what `kill -TERM` means here. The
// exceptions are zero, below; a signal the target has a trap for, which is a shell
// of ours and gets it (signal_event_windows.go); and a Message to anything else.
// The stop-and-continue signals never get this far: ParseSignal refuses them.
//
// A pid that is not running is refused rather than reported as killed, which is
// the GetExitCodeProcess check busybox makes first. Telling a script that a
// signal reached a process which had already exited is the one answer worse than
// an error.
//
// **Signal 0 only asks.** `kill -0 $pid` is how a script tests whether a process
// is still there, and it used to reach TerminateProcess like everything else --
// so the question ended the thing it was asking about. It now stops at the same
// still-running check, and busybox's kill_signal_by_handle does exactly that for
// zero (win32/process.c:876): no thread injected, nothing ended.
func Terminate(pid, signal int) error {
	if pid <= 0 {
		// Zero and negative address process groups, which Windows has not got in
		// the POSIX sense. Refusing beats guessing which processes were meant.
		return killFailure(pid, errors.New("this build signals a single process id"))
	}
	access := uint32(windows.PROCESS_TERMINATE | windows.PROCESS_QUERY_LIMITED_INFORMATION)
	if signal == 0 {
		// Asking needs no right to terminate, so a process this session could not
		// kill can still be found alive.
		access = windows.PROCESS_QUERY_LIMITED_INFORMATION
	}
	handle, err := openProcess(access, pid)
	if err != nil {
		return killFailure(pid, err)
	}
	defer windows.CloseHandle(handle)

	var code uint32
	if err := windows.GetExitCodeProcess(handle, &code); err != nil {
		return killFailure(pid, err)
	}
	if code != stillActive {
		return killFailure(pid, ErrNoSuchProcess)
	}
	if signal == 0 {
		return nil
	}
	// A shell with a trap for it is handed it instead. KILL is never caught.
	if signal != 9 && raiseSignalEvent(pid, signal) {
		return nil
	}
	if Message(signal) {
		return killFailure(pid, ErrNotCaught)
	}
	// The exit code busybox leaves behind, so a wrapper reading it sees the same
	// number under either shell.
	if err := windows.TerminateProcess(handle, uint32(signal)<<24); err != nil {
		return killFailure(pid, err)
	}
	return nil
}

// openProcess is OpenProcess of the process pid names, and of no other. **Windows ignores a pid's
// low two bits**, so OpenProcess of 13 opens 12, and `kill 13` ended whatever ran as 12; a pid
// above 2^32 was cut to 32 bits on the way in. The process opened is checked against the pid, and
// one that is not it is ERROR_INVALID_PARAMETER, which is what OpenProcess says of a pid naming
// nothing. Asking its id needs the right to query, which is added to access.
func openProcess(access uint32, pid int) (windows.Handle, error) {
	handle, err := windows.OpenProcess(access|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0, err
	}
	if opened, err := windows.GetProcessId(handle); err != nil || int64(opened) != int64(pid) {
		windows.CloseHandle(handle)
		return 0, windows.ERROR_INVALID_PARAMETER
	}
	return handle, nil
}

// killCause words what OpenProcess answers as strerror would. A pid that names no process is
// ERROR_INVALID_PARAMETER, which busybox-w32 turns into "Invalid argument"; it is ESRCH's "No
// such process" here, which is what happened and what busybox says of it on Linux. One this
// session may not touch is busybox-w32's EACCES.
func killCause(err error) error {
	switch {
	case errors.Is(err, windows.ERROR_INVALID_PARAMETER):
		return ErrNoSuchProcess
	case errors.Is(err, windows.ERROR_ACCESS_DENIED):
		return errors.New("Permission denied")
	}
	return err
}

// List reports every process this session can see, excluding the caller.
//
// Excluding self is what busybox's pgrep does, and it is not tidiness: `pkill nemosh` that
// matched the shell running it would kill the thing being asked for the favour, and a pattern
// broad enough to match a shell is broad enough to be typed by accident.
//
// A projection of the system table now, rather than its own CreateToolhelp32Snapshot. That is
// what this package exists for -- one lookup, not one per caller -- and the table costs no more
// than the snapshot did while answering a great deal more. `top` does not come through here: it
// wants every process including this one, and it wants two samples to compare.
func List() ([]Process, error) {
	snapshot, err := NewSampler().Sample(false)
	if err != nil {
		return nil, err
	}
	self := os.Getpid()
	processes := make([]Process, 0, len(snapshot.Processes))
	for _, process := range snapshot.Processes {
		if process.PID == self || process.PID == 0 {
			continue
		}
		processes = append(processes, process)
	}
	return processes, nil
}
