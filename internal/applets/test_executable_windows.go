package applets

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

// Windows has no execute permission bit, so busybox-w32 synthesises one (win32/mingw.c:778-784):
// a directory has it, and so does a regular file whose name ends in a suffix Windows runs, or
// whose first bytes say it is a program. mingw_access reads that bit for X_OK
// (win32/mingw.c:2131), so `test -x` answers from it, and chmod's and stat's modes show it.
//
// It went by the suffix alone, and knew four of the five: a #! script and foo.sh were not
// executable to test -x, though the shell ran both.
func isExecutableFile(native string, info os.FileInfo) bool {
	if info.IsDir() {
		return true
	}
	return info.Mode().IsRegular() && (executableSuffix(native) || executableFormat(native, info))
}

// executableSuffix is busybox-w32's has_exe_suffix (win32/mingw.c:2188-2213): after the name's
// last dot, a suffix of at most three characters, one of the five Windows runs, in any case.
func executableSuffix(name string) bool {
	suffix := filepath.Ext(name)
	if len(suffix) < 2 || len(suffix) > 4 {
		return false
	}
	switch strings.ToLower(suffix[1:]) {
	case "com", "exe", "sh", "bat", "cmd":
		return true
	}
	return false
}

// recallOnDataAccess is FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS: a file whose data is in the cloud,
// which reading would download, and which busybox therefore does not read to judge.
const recallOnDataAccess = 0x00400000

// executableFormat is has_exec_format's read: a DLL passed over by its name, as busybox passes
// over the thousands a system holds, and the rest judged by their first 1024 bytes.
func executableFormat(native string, info os.FileInfo) bool {
	if !judgedByHead(native, info) {
		return false
	}
	handle, err := openHead(native, 0)
	if err != nil {
		file, err := os.Open(native)
		if err != nil {
			return false
		}
		defer file.Close()
		return executableHandle(windows.Handle(file.Fd()))
	}
	defer windows.CloseHandle(handle)
	return executableHandle(handle)
}

// judgedByHead says whether a file with no program's suffix is read to be judged at all.
func judgedByHead(native string, info os.FileInfo) bool {
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return !strings.EqualFold(filepath.Ext(native), ".dll") && !(ok && data.FileAttributes&recallOnDataAccess != 0)
}

// openHead opens a file to have its first bytes read, and for what else more asks, with its access
// time held, as busybox's does with SetFileTime and -1, so that asking what a file is does not make
// it look read. When it cannot be had the file is read as any is.
func openHead(native string, more uint32) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(native)
	if err != nil {
		return windows.InvalidHandle, err
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.FILE_WRITE_ATTRIBUTES|more,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, 0, 0)
	if err == nil {
		hold := windows.Filetime{LowDateTime: 0xffffffff, HighDateTime: 0xffffffff}
		windows.SetFileTime(handle, nil, &hold, nil)
	}
	return handle, err
}

func executableHandle(handle windows.Handle) bool {
	head, err := readFileHead(handle)
	return err == nil && executableHeader(head)
}

// readFileHead is how a file is read to be judged, which a test counts through.
var readFileHead = readHead

// readHead is the first 1024 bytes of an open file, or as many as it has.
func readHead(handle windows.Handle) ([]byte, error) {
	head := make([]byte, 1024)
	for held := 0; ; {
		var n uint32
		err := windows.ReadFile(handle, head[held:], &n, nil)
		if held += int(n); n == 0 || held == len(head) || errors.Is(err, windows.ERROR_HANDLE_EOF) {
			return head[:held], nil
		} else if err != nil {
			return nil, err
		}
	}
}
