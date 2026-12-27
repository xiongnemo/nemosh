package applets

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

// cpio: the archive format that carries a *file list* rather than a directory
// walk, which is the whole reason it still exists.
//
//	find . -name '*.go' | cpio -o -H newc > src.cpio
//
// tar takes the paths it is given and descends them; cpio takes exactly the names
// on its stdin and nothing else. That makes it the pair to `find`, which this
// build has, and it is how initramfs images and RPM payloads are built.
//
// One of the four modes is required: -t lists, -i extracts, -o creates, and -p, GNU's, copies the
// names on stdin into a directory, `find . | cpio -pdm ../copy`; see cpio_pass.go. See cpioMode for
// which one a mixture means.

// cpioLongOptions are busybox's, by any prefix that names one alone, each to its letter.
// --quiet, --to-stdout and the two --create options this build already obeys -- its device
// numbers are 0 and its inodes counted from 1 -- have none, and go to bytes nobody types.
// They were all unrecognized. GNU's -O and -I are -F for one direction each.
const cpioLongOptions = "extract=i list=t create=o format=H file=F verbose=v null=0 quiet=\x01 " +
	"to-stdout=\x02 ignore-devno=\x03 renumber-inodes=\x03 dereference=L owner=R pass-through=p " +
	"make-directories=d preserve-modification-time=m unconditional=u"

func newCpioApplet() Applet {
	return simpleApplet{name: "cpio", runContext: func(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
		options, operands, err := parseAppletLongOptions(ctx, args, cpioLongOptions, "tiodmvu0Lp\x01\x02\x03", "FHROI")
		if err != nil {
			return err
		}
		if err := cpioMode(options); err != nil {
			return err
		}
		request := cpioRequest{
			list:        options.has('t'),
			create:      options.has('o'),
			verbose:     options.has('v'),
			directories: options.has('d'),
			keepTime:    options.has('m'),
			overwrite:   options.has('u'),
			nulSplit:    options.has('0'),
			quiet:       options.has('\x01'),
			odc:         options.value('H') == "odc",
			toStdout:    options.has('\x02'),
			dereference: options.has('L'),
			file:        options.value('F'),
			wanted:      operands,
			view:        ProcessViewFromContext(ctx),
		}
		for _, letter := range []byte("OI") {
			if options.has(letter) {
				request.file = options.value(letter)
			}
		}
		if options.has('R') {
			if request.owner, err = cpioOwnership(options.value('R')); err != nil {
				return err
			}
		}
		if options.has('p') {
			return request.pass(stdin, stderr)
		}
		return request.run(stdin, stdout, stderr)
	}}
}

// cpioMode is busybox's choice of what to do, which no exclusion governs: -o creates, and
// needs -H newc to, and otherwise -t lists, whether or not -i came too, and -i extracts. -H
// names the format -o writes; an archive read is known by its magic. A mixture was refused,
// and a bare -o wrote newc, which neither reference does: busybox's shows its usage, and
// GNU's writes its old binary format. busybox's reads only the first letter of -H, so
// `-H nonsense` writes newc there; it is refused here, as GNU's refuses it.
func cpioMode(options appletOptions) error {
	switch {
	case options.has('p'):
		if options.has('o') || options.has('i') || options.has('t') {
			return errors.New("-p goes with none of -t, -i and -o")
		}
	case options.has('o') && !options.has('H'):
		return errors.New("-o requires -H newc")
	case options.has('o') && options.value('H') != "newc" && options.value('H') != "odc":
		return fmt.Errorf("-H newc and -H odc are written; %q is not a format this build produces", options.value('H'))
	case !options.has('o') && !options.has('t') && !options.has('i'):
		return errors.New("one of -t, -i, -o or -p is required")
	}
	return nil
}

type cpioRequest struct {
	list        bool
	create      bool
	verbose     bool
	directories bool
	keepTime    bool
	overwrite   bool
	nulSplit    bool
	// quiet is --quiet: no count of blocks read.
	quiet bool
	// toStdout is --to-stdout: -i writes each file's data to stdout and makes nothing.
	toStdout bool
	// dereference is -L: what a link names is archived in its place.
	dereference bool
	// owner is -R's, the owner and group each member is written with, or nil for 0 and 0.
	owner *cpioOwner
	// odc is -H odc: the octal format, and newc otherwise.
	odc    bool
	file   string
	wanted []string
	view   ProcessView
	links  *archiveLinks
	// into is the directory -p copies into, and "" for the one cpio is run in.
	into string
	// directoryTimes are -m's times for the directories made, set once nothing more is made in them.
	directoryTimes *[]directoryTime
}

func (r cpioRequest) run(stdin io.Reader, stdout, stderr io.Writer) error {
	if r.create {
		return r.createArchive(stdin, stdout, stderr)
	}
	source := stdin
	if r.file != "" {
		native, err := resolveHostPath(r.view, r.file)
		if err != nil {
			return operandFailure(r.file, err)
		}
		file, err := os.Open(native)
		if err != nil {
			return operandFailure(r.file, err)
		}
		defer file.Close()
		source = file
	}
	counted := &countingReader{inner: bufio.NewReader(source)}
	if err := r.readArchive(counted, stdout, stderr); err != nil {
		return err
	}
	// Both references end with this, on stderr so a pipe is unaffected. It is the
	// only way to know an archive was read whole when the members were skipped.
	if r.quiet {
		return nil
	}
	_, err := fmt.Fprintf(stderr, "%d blocks\n", cpioBlocks(counted.total))
	return err
}

// readArchive walks the members once, which is all the format allows: there is no
// index, so listing and extracting are the same pass with a different body.
func (r cpioRequest) readArchive(reader io.Reader, stdout, stderr io.Writer) error {
	collisions := newArchiveCollisions()
	r.links = newArchiveLinks("cpio", stderr)
	r.directoryTimes = new([]directoryTime)
	for {
		entry, err := readCpioHeader(reader)
		if err != nil {
			return err
		}
		if entry == nil {
			linked := r.links.finish()
			if err := setDirectoryTimes(*r.directoryTimes); err != nil {
				return err
			}
			if !linked {
				return ExitStatus(1)
			}
			return nil
		}
		if !r.selects(entry.name) {
			if err := r.skipBody(reader, *entry); err != nil {
				return err
			}
			continue
		}
		if r.list {
			// Names are listed exactly as the archive holds them, unchecked,
			// because listing is how somebody inspects an archive they do not
			// trust. Refusing here would hide the entry they are looking for.
			if err := r.writeListing(reader, *entry, stdout); err != nil {
				return err
			}
			continue
		}
		if r.toStdout {
			if err := r.extractToStdout(reader, *entry, stdout); err != nil {
				return err
			}
			continue
		}
		if err := r.extract(reader, *entry, collisions, stderr); err != nil {
			return err
		}
	}
}

// extractToStdout is -i --to-stdout: a file's data goes to stdout, as busybox's
// data_extract_to_stdout sends it, and anything else is passed over.
func (r cpioRequest) extractToStdout(reader io.Reader, entry cpioEntry, stdout io.Writer) error {
	if !entry.isRegular() || entry.size == 0 {
		return r.skipBody(reader, entry)
	}
	if _, err := io.CopyN(stdout, reader, entry.size); err != nil {
		return fmt.Errorf("cannot read %s: %v", entry.name, err)
	}
	return entry.skipPadding(reader, entry.size)
}

// skipBody advances past an entry's data and its padding, which has to happen for
// every entry whether or not it was wanted -- the reader may be a pipe, so there
// is nothing to seek.
func (r cpioRequest) skipBody(reader io.Reader, entry cpioEntry) error {
	if entry.size > 0 {
		if _, err := io.CopyN(io.Discard, reader, entry.size); err != nil {
			return fmt.Errorf("cannot skip %s: %v", entry.name, err)
		}
	}
	return entry.skipPadding(reader, entry.size)
}

// selects is busybox's filter_accept_list: fnmatch(3) without FNM_PATHNAME, so `cpio -t
// '*.txt'` takes sub/b.txt as well; filepath.Match stopped at the slash.
func (r cpioRequest) selects(name string) bool {
	return len(r.wanted) == 0 || fnmatchAny(r.wanted, name)
}

// writeListing is an entry's line, and reads past its data. A link's data is where it leads, which -v
// says.
func (r cpioRequest) writeListing(reader io.Reader, entry cpioEntry, stdout io.Writer) error {
	if !r.verbose {
		if _, err := fmt.Fprintln(stdout, entry.name); err != nil {
			return err
		}
		return r.skipBody(reader, entry)
	}
	name := entry.name
	if entry.isSymlink() {
		target, err := r.readSymlinkTarget(reader, entry)
		if err != nil {
			return err
		}
		name += " -> " + target
	}
	// busybox's columns exactly, measured: mode, uid/gid, a nine-wide size, then a
	// full timestamp. GNU cpio prints an `ls -l`-style abbreviated date here
	// instead; busybox is the primary reference, and its version does not turn
	// ambiguous six months out.
	when := time.Unix(entry.mtime, 0).In(zoneOf(r.view)).Format("2006-01-02 15:04:05")
	_, err := fmt.Fprintf(stdout, "%s %d/%d %9d %s %s\n",
		modeString(entry), entry.uid, entry.gid, entry.size, when, name)
	if err != nil || entry.isSymlink() {
		return err
	}
	return r.skipBody(reader, entry)
}

// modeString is the `ls -l` first column, which is what cpio -tv prints. Only the
// three types this build creates are distinguished; anything else reads as `?`
// rather than being claimed as a regular file.
func modeString(entry cpioEntry) string {
	kind := "?"
	switch {
	case entry.isDir():
		kind = "d"
	case entry.isSymlink():
		kind = "l"
	case entry.isRegular():
		kind = "-"
	}
	permissions := ""
	for shift := 6; shift >= 0; shift -= 3 {
		bits := entry.mode >> shift
		for index, letter := range "rwx" {
			if bits&(1<<(2-index)) != 0 {
				permissions += string(letter)
				continue
			}
			permissions += "-"
		}
	}
	return kind + permissions
}
