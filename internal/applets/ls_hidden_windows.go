package applets

import (
	"io/fs"
	"syscall"
)

// lsLeavesOut reports an entry a directory's listing leaves out for its Windows attributes, as
// busybox-w32's ls leaves it out: one that is Hidden, as a name with a dot is, unless -a or -A
// asks for it, and under -aa or -AA one that is System as well, desktop.ini's kind. A home
// holds NTUSER.DAT, AppData and a dozen junctions Windows keeps for old programs, which
// Explorer and dir leave out too, and which ls listed. A file named is listed whatever it is.
func (o lsOptions) lsLeavesOut(info fs.FileInfo) bool {
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok || data.FileAttributes&syscall.FILE_ATTRIBUTE_HIDDEN == 0 {
		return false
	}
	if !o.lsShowsHidden() {
		return true
	}
	return data.FileAttributes&syscall.FILE_ATTRIBUTE_SYSTEM != 0 && (o.allTimes > 1 || o.almostTimes > 1)
}
