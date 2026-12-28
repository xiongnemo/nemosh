package applets

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"time"
)

// What tar, cpio, zip and unzip agree on about a file's mode and time.

// storedMode is the permissions an archive stores a file with: those stat and ls -l print of it,
// which are busybox-w32's, a program or a script one to run and the umask's write bits left out.
// A symbolic link's are 0777, as everywhere.
//
// opened is the file, which an archive that stores it has open or read already, and is asked only
// of a regular one: opened a second time to be judged a program, it was a third of tar's time over
// a tree of small files.
func storedMode(view ProcessView, native string, info os.FileInfo, opened io.ReaderAt) uint32 {
	if info.Mode()&os.ModeSymlink != 0 {
		return 0o777
	}
	return permissionsOf(native, info, processFileModeMask(view), func(native string, info os.FileInfo) bool {
		if !info.Mode().IsRegular() || executableSuffix(native) || !judgedByHead(native, info) {
			return isExecutableFile(native, info)
		}
		head := make([]byte, 1024)
		n, err := opened.ReadAt(head, 0)
		return (err == nil || err == io.EOF) && executableHeader(head[:n])
	})
}

// cpioModeOf is the mode a cpio header carries: the kind of file, and storedMode's permissions. It
// was 0644 for every file that could be written, a script with them.
func cpioModeOf(view ProcessView, native string, info os.FileInfo, opened io.ReaderAt) int64 {
	kind := uint32(statRegular)
	switch {
	case info.IsDir():
		kind = statDirectory
	case info.Mode()&os.ModeSymlink != 0:
		kind = statLink
	}
	return int64(kind | storedMode(view, native, info, opened))
}

// restoreMode makes a file extracted read-only when the archive has it without its owner's write
// bit, the one permission Windows keeps, as busybox-w32's chmod does.
func restoreMode(native string, mode uint32) error {
	if mode&0o200 != 0 {
		return nil
	}
	return os.Chmod(native, 0o444)
}

// removeReadOnly takes away a read-only file about to be extracted over, which could not be written
// into. What is not there, and what is no such file, is left for making the new one to answer.
func removeReadOnly(native string) error {
	info, err := os.Lstat(native)
	if errors.Is(err, fs.ErrNotExist) || err == nil && (!info.Mode().IsRegular() || info.Mode().Perm()&0o200 != 0) {
		return nil
	}
	if err != nil {
		return err
	}
	return os.Remove(native)
}

// directoryTime is a directory made and the time the archive gives it.
type directoryTime struct {
	native string
	when   time.Time
}

// setDirectoryTimes gives the directories their times, once what is in them has been written, the
// last made first, so one inside another has its own before the other's.
func setDirectoryTimes(times []directoryTime) error {
	for index := len(times) - 1; index >= 0; index-- {
		if err := os.Chtimes(times[index].native, times[index].when, times[index].when); err != nil {
			return err
		}
	}
	return nil
}
