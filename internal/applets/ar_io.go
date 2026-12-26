package applets

import (
	"fmt"
	"io"
	"os"
	"time"
)

// ar's two halves that touch the filesystem, split from ar.go for the line
// ceiling on the same seam cpio uses.

// extract writes one member into the working directory.
//
// ar has no directories at all -- every member is a plain file with a flat name --
// which removes most of the ways an archive can escape but not all of them. A
// member called `..\evil` or `NUL` is still a name from an untrusted document, so
// it goes through the same check tar, unzip, cpio and httpd use.
func (r arRequest) extract(reader io.Reader, member arMember, name string,
	collisions *archiveCollisions, stderr io.Writer) error {
	safe, err := safeArchivePath(name)
	if err != nil {
		fmt.Fprintf(stderr, "ar: skipping %v\n", err)
		return skipArBody(reader, member)
	}
	if err := collisions.check(safe); err != nil {
		fmt.Fprintf(stderr, "ar: skipping %v\n", err)
		return skipArBody(reader, member)
	}
	native, err := resolveHostPath(r.view, safe)
	if err != nil {
		return operandFailure(safe, err)
	}
	file, err := createFile(r.view, native)
	if err != nil {
		return operandFailure(safe, err)
	}
	written, copyErr := io.Copy(file, io.LimitReader(reader, member.size))
	closeErr := file.Close()
	if copyErr != nil {
		os.Remove(native)
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if written != member.size {
		os.Remove(native)
		return fmt.Errorf("%s is truncated: %d of %d bytes", safe, written, member.size)
	}
	if r.keepTime && member.mtime != 0 {
		when := time.Unix(member.mtime, 0)
		if err := os.Chtimes(native, when, when); err != nil {
			return err
		}
	}
	if r.verbose {
		fmt.Fprintf(stderr, "x - %s\n", safe)
	}
	return skipArPadding(reader, member.size)
}

// arModeOf synthesises the Unix mode: Windows has no execute bit and no group or other
// permissions, and what a library holds is not run, so a member is 0644, as GNU's ar writes one
// under its D, or 0444.
func arModeOf(info os.FileInfo) int64 {
	if info.Mode().Perm()&0o200 == 0 {
		return 0o444
	}
	return 0o644
}
