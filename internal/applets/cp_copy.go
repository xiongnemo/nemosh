package applets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// cpFlags are the FILEUTILS flags busybox's cp hands copy_file (include/libbb.h:535-562).
type cpFlags struct {
	// keep is what -p, -a and --preserve keep; see cp_preserve.go.
	keep cpKeep
	// linksIfCan is -r's: a file with two names is one file with two names in the copy, on a disk
	// that has hard links. --no-preserve=links turns it off.
	linksIfCan                           bool
	recurse, dereference, derefTop       bool
	interactive, noClobber               bool
	hardLink, softLink, noTargetDir      bool
	update, verbose, removeDest, parents bool
	// move is mv's copy across volumes, which keeps what a rename keeps; see cp_accelerate.go.
	move      bool
	targetDir string
	// backup is GNU's -b, and what is made of a destination before it is replaced; see backup.go.
	backup backupPlan
}

// cpRun is one cp: its flags, where it asks and reports, and what it has made so far. applet
// names it in messages, cp unless mv is copying across volumes.
type cpRun struct {
	// ctx is what ends a copy under way, Ctrl-C's cancellation; nil is context.Background.
	ctx            context.Context
	applet         string
	flags          cpFlags
	view           ProcessView
	stdin          io.Reader
	stdout, stderr io.Writer
	umask          uint32
	// made are the directories this copy created or copied into, which is how a directory copied
	// into itself is noticed rather than copied again inside its copy, for ever.
	made []os.FileInfo
	// within are the directories being copied from, the one inside the other, which is how a link
	// followed back to one of them is noticed; the whole was copied again at each turn.
	within []os.FileInfo
	failed bool
	// linked is each file with more than one name copied so far and its copy, which the next of
	// its names is linked to.
	linked map[fileID]madeCopy
	// backedUp is what the last file replaced was renamed to, for -v.
	backedUp string
}

// copy is libbb's copy_file (libbb/copy_file.c): it copies source to dest and answers whether
// the copy was made, or declined as -n, -u or an answer to -i asked. Every failure is named on
// stderr and makes cp's status 1. top is whether source was named on the command line, which is
// where -H follows a link.
func (r *cpRun) copy(source, dest pathOperand, top bool) bool {
	deref := r.flags.dereference || top && r.flags.derefTop
	stat := lstat
	if deref {
		stat = os.Stat
	}
	sourceInfo, err := r.statSource(source, stat)
	if err != nil {
		if r.flags.hardLink || r.flags.softLink {
			return r.makeLink(source, dest)
		}
		return r.fail(cannotStat(source.operand, err))
	}
	if dest.device {
		return r.copyToDevice(source, dest, sourceInfo)
	}
	destInfo, err := lstat(dest.host)
	destExists := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return r.fail(cannotStat(dest.operand, err))
	}
	// A device or a pipe of the system's that is there -- NUL, CON, a named pipe -- is written
	// to, as one of the shell's is, and never removed and made afresh as a file is: a Unix build
	// once had `cp f /dev/null` try to unlink /dev/null.
	if destExists && destInfo.Mode()&(os.ModeDevice|os.ModeNamedPipe) != 0 {
		return r.copyToDevice(source, dest, sourceInfo)
	}
	if destExists {
		if os.SameFile(sourceInfo, destInfo) {
			return r.fail(fmt.Errorf("'%s' and '%s' are the same file", source.operand, dest.operand))
		}
		if r.flags.noClobber {
			return true
		}
	}
	if sourceInfo.IsDir() {
		return r.copyDirectory(source, dest, sourceInfo, destInfo)
	}
	if destExists && r.flags.update && !sourceInfo.ModTime().After(destInfo.ModTime()) {
		return true
	}
	r.backedUp = ""
	if destExists && r.flags.backup.method != 0 {
		if r.flags.interactive && !r.confirmOverwrite(dest) {
			return true
		}
		if r.backedUp, err = r.flags.backup.take(source.host, dest); err != nil {
			return r.fail(err)
		}
		destExists = false
	}
	if destExists && r.flags.removeDest {
		if answer := r.askAndUnlink(dest, nil); answer != unlinked {
			return answer == unlinkDeclined
		}
		destExists = false
	}
	if r.flags.hardLink || r.flags.softLink {
		return r.makeLink(source, dest)
	}
	if !deref && sourceInfo.Mode()&os.ModeSymlink != 0 || r.flags.recurse && !sourceInfo.Mode().IsRegular() {
		return r.copyLink(source, dest, sourceInfo, destExists)
	}
	if r.flags.keep.links || r.flags.linksIfCan {
		return r.copyKeepingLinks(source, dest, sourceInfo)
	}
	return r.copyRegular(source, dest, sourceInfo)
}

// copyDirectory makes dest and copies what source holds into it, going on past what it cannot
// copy. Without -R it is `omitting directory`.
func (r *cpRun) copyDirectory(source, dest pathOperand, sourceInfo, destInfo os.FileInfo) bool {
	if !r.flags.recurse {
		return r.fail(omittingDirectory(source.operand))
	}
	for _, made := range r.made {
		if os.SameFile(made, sourceInfo) {
			return r.fail(fmt.Errorf("recursion detected, omitting directory '%s'", source.operand))
		}
	}
	for _, above := range r.within {
		if os.SameFile(above, sourceInfo) {
			return r.fail(fmt.Errorf("cannot copy cyclic symbolic link '%s'", source.operand))
		}
	}
	r.within = append(r.within, sourceInfo)
	defer func() { r.within = r.within[:len(r.within)-1] }()
	created := destInfo == nil
	if !created && !destInfo.IsDir() {
		return r.fail(fmt.Errorf("target '%s' is not a directory", dest.operand))
	}
	if created {
		if err := os.Mkdir(dest.host, sourceInfo.Mode().Perm()|0o700); err != nil {
			return r.fail(cannotCreateDirectory(dest.operand, err))
		}
		var err error
		if destInfo, err = os.Lstat(dest.host); err != nil {
			return r.fail(cannotStat(dest.operand, err))
		}
	}
	r.made = append(r.made, destInfo)
	entries, err := os.ReadDir(source.host)
	ok := err == nil
	if err != nil {
		r.fail(cannotOpen(source.operand, err))
	}
	for _, entry := range entries {
		name := entry.Name()
		inner := pathOperand{host: filepath.Join(source.host, name), operand: joinOperand(source.operand, name)}
		into := pathOperand{host: filepath.Join(dest.host, name), operand: joinOperand(dest.operand, name)}
		ok = r.copy(inner, into, false) && ok
	}
	if created && !r.flags.keep.mode {
		_ = applyPermissions(dest.host, bitsOfFileMode(sourceInfo.Mode())&^r.umask, true)
	}
	r.finish(source, dest, sourceInfo)
	return ok
}

// copyRegular copies a file's bytes. A destination that is there is removed and made afresh,
// as busybox-w32 does whether or not -f was given (FEATURE_NON_POSIX_CP): it opens with O_EXCL
// and unlinks what is in the way, read-only or not, so the copy is a new file and never the
// target of a link that stood at dest.
func (r *cpRun) copyRegular(source, dest pathOperand, info os.FileInfo) bool {
	if settled, made := r.copyAccelerated(source, dest, info); settled {
		return made
	}
	reader, err := r.openSource(source)
	if err != nil {
		return r.fail(cannotOpen(source.operand, err))
	}
	defer reader.Close()
	return r.copyOpened(source, dest, info, reader)
}

// copyOpened is copyRegular's own reading and writing, of a source that is open.
func (r *cpRun) copyOpened(source, dest pathOperand, info os.FileInfo, reader io.Reader) bool {
	mode := info.Mode().Perm()
	if !info.Mode().IsRegular() {
		mode = 0o666
	}
	writer, err := os.OpenFile(dest.host, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		if answer := r.askAndUnlink(dest, err); answer != unlinked {
			return answer == unlinkDeclined
		}
		if writer, err = os.OpenFile(dest.host, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode); err != nil {
			return r.fail(cannotOpen(dest.operand, err))
		}
	}
	_, copyErr := copyFileBytes(r.context(), writer, reader)
	if closeErr := writer.Close(); copyErr == nil && closeErr != nil {
		copyErr = fmt.Errorf("error writing to '%s': %s", dest.operand, causeText(closeErr))
	}
	if copyErr != nil {
		return r.fail(copyErr)
	}
	if info.Mode().IsRegular() {
		r.finish(source, dest, info)
	}
	return true
}

// copyLink copies a symbolic link as one, which -d, -P and -a ask for.
func (r *cpRun) copyLink(source, dest pathOperand, info os.FileInfo, destExists bool) bool {
	if destExists {
		if answer := r.askAndUnlink(dest, fs.ErrExist); answer != unlinked {
			return answer == unlinkDeclined
		}
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return r.fail(fmt.Errorf("unrecognized file '%s' with mode %x", source.operand, uint32(info.Mode())))
	}
	target, err := os.Readlink(source.host)
	if err != nil {
		return r.fail(fmt.Errorf("%s: cannot read link: %s", source.operand, causeText(err)))
	}
	if err := copyLinkTo(info, target, dest.host); err != nil {
		return r.fail(fmt.Errorf("cannot create symlink '%s' to '%s': %s", dest.operand, target, causeText(err)))
	}
	if r.flags.keep.owner {
		r.preserveOwner(dest, info)
	}
	r.report(source, dest)
	return true
}

// makeLink is -l and -s: a hard or a symbolic link at dest rather than a copy. A symbolic one
// holds SOURCE as written, to be read from where the link is, as ln -s makes it.
func (r *cpRun) makeLink(source, dest pathOperand) bool {
	link := func() error { return os.Link(source.host, dest.host) }
	if r.flags.softLink {
		link = func() error { return os.Symlink(filepath.FromSlash(source.operand), dest.host) }
	}
	if err := link(); err != nil {
		if answer := r.askAndUnlink(dest, err); answer != unlinked {
			return answer == unlinkDeclined
		}
		if err := link(); err != nil {
			return r.fail(fmt.Errorf("cannot create link '%s': %s", dest.operand, causeText(err)))
		}
	}
	return true
}

// omittingDirectory is the refusal when -r was not given. busybox words it with no errno
// attached, because there is no failed call to report: the operand was simply not the kind
// this can take.
func omittingDirectory(operand string) error {
	return fmt.Errorf("omitting directory '%s'", operand)
}
