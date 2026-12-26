package proc

import (
	"errors"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Who has a file open, from the Restart Manager, which installers ask before they replace one. It
// says it of any file and any process without an administrator, a handle a driver keeps aside, and
// has nothing to say of a directory.

// restartManagerProcess is RM_PROCESS_INFO: a RM_UNIQUE_PROCESS, whose FILETIME is two DWORDs and so
// aligned to four bytes, two names, and what kind of program it is.
type restartManagerProcess struct {
	pid                uint32
	started            [2]uint32
	name               [256]uint16
	service            [64]uint16
	kind, status, desk uint32
	restartable        int32
}

var restartManager struct {
	once                       sync.Once
	start, register, list, end *windows.LazyProc
}

// FileUsers is the processes that have the file open, by pid.
func FileUsers(native string) ([]int, error) {
	restartManager.once.Do(func() {
		library := windows.NewLazySystemDLL("rstrtmgr.dll")
		restartManager.start, restartManager.register = library.NewProc("RmStartSession"), library.NewProc("RmRegisterResources")
		restartManager.list, restartManager.end = library.NewProc("RmGetList"), library.NewProc("RmEndSession")
	})
	name, err := windows.UTF16PtrFromString(native)
	if err != nil {
		return nil, err
	}
	var session uint32
	// CCH_RM_SESSION_KEY and its NUL.
	var key [33]uint16
	if result, _, _ := restartManager.start.Call(uintptr(unsafe.Pointer(&session)), 0, uintptr(unsafe.Pointer(&key[0]))); result != 0 {
		return nil, windows.Errno(result)
	}
	defer restartManager.end.Call(uintptr(session))
	if result, _, _ := restartManager.register.Call(uintptr(session), 1, uintptr(unsafe.Pointer(&name)), 0, 0, 0, 0); result != 0 {
		return nil, windows.Errno(result)
	}
	// Asked again while there are more than were made room for.
	for room := uint32(8); ; {
		users := make([]restartManagerProcess, room)
		needed, count, reasons := uint32(0), room, uint32(0)
		result, _, _ := restartManager.list.Call(uintptr(session), uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&count)),
			uintptr(unsafe.Pointer(&users[0])), uintptr(unsafe.Pointer(&reasons)))
		if errors.Is(windows.Errno(result), windows.ERROR_MORE_DATA) {
			room = needed + 4
			continue
		}
		if result != 0 {
			return nil, windows.Errno(result)
		}
		pids := make([]int, 0, count)
		for _, user := range users[:count] {
			pids = append(pids, int(user.pid))
		}
		return pids, nil
	}
}
