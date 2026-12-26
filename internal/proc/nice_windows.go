package proc

import (
	"errors"

	"golang.org/x/sys/windows"
)

// POSIX's nice value over Windows' priority classes, as Cygwin maps the one onto the other: a value
// from -20 to 19 is one of six classes, and a class reads back as the middle of the values it is.
//
//	12 to 19    idle             reads 16
//	4 to 11     below normal           8
//	-4 to 3     normal                 0
//	-12 to -5   above normal          -8
//	-19 to -13  high                 -16
//	-20         realtime             -20

// PriorityClass is the class of a nice value, which one past either end is taken to.
func PriorityClass(nice int) uint32 {
	switch {
	case nice >= 12:
		return windows.IDLE_PRIORITY_CLASS
	case nice >= 4:
		return windows.BELOW_NORMAL_PRIORITY_CLASS
	case nice >= -4:
		return windows.NORMAL_PRIORITY_CLASS
	case nice >= -12:
		return windows.ABOVE_NORMAL_PRIORITY_CLASS
	case nice >= -19:
		return windows.HIGH_PRIORITY_CLASS
	}
	return windows.REALTIME_PRIORITY_CLASS
}

func niceOf(class uint32) int {
	switch class {
	case windows.IDLE_PRIORITY_CLASS:
		return 16
	case windows.BELOW_NORMAL_PRIORITY_CLASS:
		return 8
	case windows.ABOVE_NORMAL_PRIORITY_CLASS:
		return -8
	case windows.HIGH_PRIORITY_CLASS:
		return -16
	case windows.REALTIME_PRIORITY_CLASS:
		return -20
	}
	return 0
}

// NiceOfBase is the nice value of a process whose base priority is base, as the system table has it.
func NiceOfBase(base int) int {
	switch {
	case base <= 4:
		return 16
	case base <= 6:
		return 8
	case base <= 9:
		return 0
	case base <= 11:
		return -8
	case base <= 15:
		return -16
	}
	return -20
}

// OwnNice is this process's.
func OwnNice() int {
	class, err := windows.GetPriorityClass(windows.CurrentProcess())
	if err != nil {
		return 0
	}
	return niceOf(class)
}

// SetNice gives a process a nice value, relative to its own when relative, and answers with what it had
// and what it has.
func SetNice(pid, nice int, relative bool) (before, after int, err error) {
	if pid <= 0 {
		return 0, 0, ErrNoSuchProcess
	}
	handle, err := openProcess(windows.PROCESS_SET_INFORMATION|windows.PROCESS_QUERY_LIMITED_INFORMATION, pid)
	if err != nil {
		return 0, 0, killCause(err)
	}
	defer windows.CloseHandle(handle)
	var code uint32
	if err := windows.GetExitCodeProcess(handle, &code); err == nil && code != stillActive {
		return 0, 0, ErrNoSuchProcess
	}
	class, err := windows.GetPriorityClass(handle)
	if err != nil {
		return 0, 0, killCause(err)
	}
	before = niceOf(class)
	if relative {
		nice += before
	}
	if err := windows.SetPriorityClass(handle, PriorityClass(nice)); err != nil {
		return before, before, killCause(err)
	}
	// Realtime without the privilege for it is high, and says nothing.
	if class, err = windows.GetPriorityClass(handle); err != nil {
		return before, before, errors.New("its priority cannot be read back")
	}
	return before, niceOf(class), nil
}
