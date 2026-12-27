package applets

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

// GNU cp's --preserve[=LIST] and --no-preserve=LIST, which busybox's has not got. LIST is mode,
// ownership, timestamps, links, context, xattr or all, by commas; plain --preserve is mode,
// ownership and timestamps, which is -p, and -a is -dR --preserve=all. Each is a letter no one
// can type, \x01 to \x05 to keep and \x11 to \x15 not to, so that it is read in order with -p
// and -a, as GNU reads them: `cp -a --no-preserve=timestamps` keeps all but the times.
//
// ownership is kept as -p keeps it, which on Windows is not at all: a file's owner is the one
// who made it, as busybox-w32's chown changes nothing either. context is SELinux's, which
// Windows has not got, and xattr would be a file's alternate data streams, which this cp copies
// only where CopyFile2 does; asked for by name each is refused, as GNU refuses context on a
// kernel without SELinux, and under all each is passed over, as GNU passes over its failure.

// cpKeep is what a copy keeps of its source.
type cpKeep struct{ mode, owner, times, links bool }

// cpKeepAll is -a's and all's.
var cpKeepAll = cpKeep{mode: true, owner: true, times: true, links: true}

// cpPreserveLetters are the letters --preserve=LIST or, not keeping, --no-preserve=LIST stands
// for, as an option word.
func cpPreserveLetters(option, list string, keeping bool) (string, error) {
	letters := []byte{'-'}
	for _, name := range strings.Split(list, ",") {
		var letter byte
		switch name {
		case "mode":
			letter = 1
		case "ownership":
			letter = 2
		case "timestamps":
			letter = 3
		case "links":
			letter = 4
		case "all":
			letter = 5
		case "context", "xattr":
			if !keeping {
				continue
			}
			if name == "context" {
				return "", errors.New("cannot preserve security context without an SELinux-enabled kernel")
			}
			return "", errors.New("cannot preserve extended attributes: Windows keeps them as alternate data streams, which this cp does not always copy")
		default:
			return "", fmt.Errorf("invalid argument '%s' for '--%s'", name, option)
		}
		if !keeping {
			letter |= 0x10
		}
		letters = append(letters, letter)
	}
	if len(letters) == 1 {
		return "", nil
	}
	return string(letters), nil
}

// cpPreserveFlags are the letters cpPreserveLetters makes, for the option reader.
const cpPreserveFlags = "\x01\x02\x03\x04\x05\x11\x12\x13\x14\x15"

// cpKeepFrom reads -a, -p and the --preserve letters in the order they were given.
func cpKeepFrom(order []byte) cpKeep {
	var keep cpKeep
	for _, letter := range order {
		on := letter < 0x10
		switch letter {
		case 'a', 0x05:
			keep = cpKeepAll
		case 0x15:
			keep = cpKeep{}
		case 'p':
			keep.mode, keep.owner, keep.times = true, true, true
		case 0x01, 0x11:
			keep.mode = on
		case 0x02, 0x12:
			keep.owner = on
		case 0x03, 0x13:
			keep.times = on
		case 0x04, 0x14:
			keep.links = on
		}
	}
	return keep
}

// madeCopy is where a file with more than one name was copied to, and which file that made.
type madeCopy struct {
	host string
	id   fileID
}

// makeHardLink makes a hard link; a test has it refuse, as a disk that has none does.
var makeHardLink = os.Link

// copyKeepingLinks is copyRegular for a file with more than one name: met again under another, it
// is linked to its first copy rather than copied twice, as GNU's remember_copied has it under
// --preserve=links. -r does so here without being asked, where neither GNU's nor busybox's does,
// and so copies the file again where no link can be made: a stick formatted exFAT has none, and a
// file on NTFS has 1024 names at most.
//
// A first copy that a later SOURCE of the same name has replaced is no copy of this file any more.
// `cp -a d1/x d2/x d1/y out`, d1/x and d1/y one file, left out/y holding d2/x and answered 0.
//
// How many names a file has is asked of the handle it is read through, where it is read here:
// opening each file once more to ask made -r of 3,000 small files a seventh slower.
func (r *cpRun) copyKeepingLinks(source, dest pathOperand, info os.FileInfo) bool {
	copyFile := func() bool { return r.copyRegular(source, dest, info) }
	var id fileID
	var links int
	var ok bool
	switch {
	case source.device:
	case r.accelerates(source, dest, info):
		id, links, ok = fileIdentity(source.host, info)
	default:
		file, err := os.Open(source.host)
		if err != nil {
			return r.fail(cannotOpen(source.operand, err))
		}
		defer file.Close()
		copyFile = func() bool { return r.copyOpened(source, dest, info, file) }
		id, links, ok = handleIdentity(windows.Handle(file.Fd()))
	}
	if !ok || links < 2 {
		return copyFile()
	}
	first, seen := r.linked[id]
	if !seen || !first.stillThere() {
		return r.copyFirstName(dest, id, copyFile)
	}
	err := makeHardLink(first.host, dest.host)
	if errors.Is(err, fs.ErrExist) {
		if answer := r.askAndUnlink(dest, err); answer != unlinked {
			return answer == unlinkDeclined
		}
		err = makeHardLink(first.host, dest.host)
	}
	switch {
	case err == nil:
		r.report(source, dest)
		return true
	case r.flags.keep.links:
		return r.fail(fmt.Errorf("cannot create hard link '%s': %s", dest.operand, causeText(err)))
	}
	return copyFile()
}

// copyFirstName copies the file id and remembers the copy, for the next of its names. A destination
// that is the file it was before is one -i was answered no for, and no copy.
func (r *cpRun) copyFirstName(dest pathOperand, id fileID, copyFile func() bool) bool {
	before, _ := identityOf(dest.host)
	if !copyFile() {
		return false
	}
	if made, ok := identityOf(dest.host); ok && made != before {
		if r.linked == nil {
			r.linked = map[fileID]madeCopy{}
		}
		r.linked[id] = madeCopy{host: dest.host, id: made}
	}
	return true
}

// stillThere is whether the copy is the file it was when it was made.
func (m madeCopy) stillThere() bool {
	id, ok := identityOf(m.host)
	return ok && id == m.id
}

// identityOf is which file host names, a link there being itself.
func identityOf(host string) (fileID, bool) {
	info, err := os.Lstat(host)
	if err != nil {
		return fileID{}, false
	}
	id, _, ok := fileIdentity(host, info)
	return id, ok
}
