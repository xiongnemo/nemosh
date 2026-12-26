package applets

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

// cpio -p, and what -R and -m ask for.

// pass is GNU's cpio -p DIRECTORY, busybox-w32's cpio being built without it: each name on stdin
// copied to the same name under DIRECTORY, as -o would write it and -i then make it, with -d, -m, -u
// and -v as they are for -i. It ends with the count of blocks, as -i does.
func (r cpioRequest) pass(stdin io.Reader, stderr io.Writer) error {
	if len(r.wanted) != 1 {
		return fmt.Errorf("-p needs one DIRECTORY to copy into")
	}
	directory, err := resolveHostPath(r.view, r.wanted[0])
	if err != nil {
		return operandFailure(r.wanted[0], err)
	}
	if info, err := os.Stat(directory); err != nil {
		return operandFailure(r.wanted[0], err)
	} else if !info.IsDir() {
		return fmt.Errorf("%s: Not a directory", r.wanted[0])
	}
	reader, writer := io.Pipe()
	source, target := r, r
	source.file, source.verbose = "", false
	target.into, target.wanted = r.wanted[0], nil
	go func() { writer.CloseWithError(source.createArchive(stdin, writer, stderr)) }()
	counted := &countingReader{inner: bufio.NewReader(reader)}
	err = target.readArchive(counted, io.Discard, stderr)
	// A copy that stopped short leaves the names unread, and the archive's writer waiting.
	reader.Close()
	if err != nil || r.quiet {
		return err
	}
	_, err = fmt.Fprintf(stderr, "%d blocks\n", cpioBlocks(counted.total))
	return err
}

// cpioOwner is -R's.
type cpioOwner struct{ uid, gid int64 }

// cpioOwnership reads -R USER[:GROUP], each a number, with or without GNU's + before it, or a name
// `id` knows. A USER alone is the group too.
func cpioOwnership(text string) (*cpioOwner, error) {
	user, group, grouped := strings.Cut(text, ":")
	if !grouped {
		group = user
	}
	var owner cpioOwner
	for _, half := range []struct {
		name string
		into *int64
	}{{user, &owner.uid}, {group, &owner.gid}} {
		if number, err := strconv.ParseUint(strings.TrimPrefix(half.name, "+"), 10, 32); err == nil {
			*half.into = int64(number)
			continue
		}
		identity, known := namedIdentity(half.name)
		if !known {
			return nil, fmt.Errorf("unknown user/group %s", text)
		}
		*half.into = int64(identity.uid)
	}
	return &owner, nil
}

// cpioDirectoryTime is a directory made and the time the archive gives it.
type cpioDirectoryTime struct {
	native string
	when   time.Time
}

// setDirectoryTimes gives the directories their times, the last made first, so one inside another
// has its own before the other's.
func setDirectoryTimes(times []cpioDirectoryTime) error {
	for index := len(times) - 1; index >= 0; index-- {
		if err := os.Chtimes(times[index].native, times[index].when, times[index].when); err != nil {
			return err
		}
	}
	return nil
}
