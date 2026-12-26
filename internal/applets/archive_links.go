package applets

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// archiveLinks makes the links an archive holds, for tar, cpio and unzip.
//
// A symbolic link waits until everything else has been extracted. Nothing in the archive can then
// be written through one, which would let `up -> here/..` and `up/evil` leave the directory between
// them, though each is harmless alone; and Windows, which has two kinds of symbolic link, can be
// told whether the target is a directory, the target being there. busybox's waits too, with the
// ones that lead upwards (archival/libarchive/unsafe_symlink_target.c).
//
// Windows lets an administrator make one, and anyone under Developer Mode. Where it does not, that
// is said of each, once with what would allow it, and the archive's other files are extracted: a
// copy of the target would be another thing than the link, and gone stale at its first change.
// busybox-w32's tar stops at the first.
type archiveLinks struct {
	applet  string
	stderr  io.Writer
	pending []archiveLink
	failed  bool
}

type archiveLink struct{ name, target, destination string }

func newArchiveLinks(applet string, stderr io.Writer) *archiveLinks {
	return &archiveLinks{applet: applet, stderr: stderr}
}

// symbolic takes a link to make at destination when the rest is done.
func (l *archiveLinks) symbolic(name, target, destination string) {
	l.replaced(destination)
	l.pending = append(l.pending, archiveLink{name, target, destination})
}

// replaced drops a link that waits for destination, where a later entry of the same name was
// extracted.
func (l *archiveLinks) replaced(destination string) {
	for index, link := range l.pending {
		if link.destination == destination {
			l.pending = append(l.pending[:index], l.pending[index+1:]...)
			return
		}
	}
}

// hard makes a hard link at destination to original, a file extracted before it. One to a symbolic
// link still waiting is another such link, as it is on a file system that has made it.
func (l *archiveLinks) hard(name, target, original, destination string) {
	for _, link := range l.pending {
		if link.destination == original {
			l.symbolic(name, link.target, destination)
			return
		}
	}
	err := clearForLink(destination)
	if err == nil {
		err = os.Link(original, destination)
	}
	if err != nil {
		l.fail("link", name, target, err)
	}
}

// finish makes the symbolic links, those whose targets are there first, since one may lead to
// another, and answers whether every link was made.
func (l *archiveLinks) finish() bool {
	unprivileged := false
	for progress := true; len(l.pending) > 0; {
		waiting := l.pending[:0:0]
		for _, link := range l.pending {
			// With no more targets to wait for, what is left leads nowhere, and is made so.
			if _, err := os.Stat(link.leadsTo()); err != nil && progress {
				waiting = append(waiting, link)
				continue
			}
			err := clearForLink(link.destination)
			if err == nil {
				if err = os.Symlink(link.target, link.destination); err != nil {
					unprivileged = unprivileged || errors.Is(err, errPrivilegeNotHeld)
					err = symlinkFailure(link.destination, err)
				}
			}
			if err != nil {
				l.fail("symbolic link", link.name, link.target, err)
			}
		}
		progress = len(waiting) < len(l.pending)
		l.pending = waiting
	}
	if unprivileged {
		fmt.Fprintf(l.stderr, "%s: Windows allows symbolic links under Developer Mode, or run as administrator\n", l.applet)
	}
	return !l.failed
}

// errPrivilegeNotHeld is ERROR_PRIVILEGE_NOT_HELD.
var errPrivilegeNotHeld error = syscall.Errno(1314)

func (link archiveLink) leadsTo() string {
	return filepath.Join(filepath.Dir(link.destination), filepath.FromSlash(link.target))
}

func (l *archiveLinks) fail(kind, name, target string, err error) {
	l.failed = true
	fmt.Fprintf(l.stderr, "%s: cannot create %s '%s' to '%s': %s\n", l.applet, kind, name, target, causeText(err))
}

// clearForLink makes way for a link as extracting a file does: its directory made, and what is
// there removed unless that is a directory.
func clearForLink(destination string) error {
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	existing, err := os.Lstat(destination)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil && existing.IsDir() {
		return syscall.EISDIR
	}
	if err == nil {
		err = os.Remove(destination)
	}
	return err
}
