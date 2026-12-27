package applets

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

// The cpio `newc` format, read and written here rather than through a library:
// Go has no cpio package, and the format is a fixed-width ASCII header followed
// by the name and the data, twice padded.
//
// A header is 110 bytes: a six-character magic and thirteen eight-character
// hexadecimal fields, upper case, zero-padded. Then the name including its
// terminating NUL, then enough padding that the *data* starts on a four-byte
// boundary counted from the start of the header -- and then the data, padded the
// same way. Both paddings are easy to get subtly wrong, so each is one function
// used by both directions.
//
// The two older formats are read as well, and the octal one written; see cpio_format_old.go.

const (
	cpioHeaderSize = 110
	cpioMagicNewc  = "070701"
	// The CRC variant is the same layout with a real checksum in the last field.
	// It is read -- the layout is identical -- and never written.
	cpioMagicCRC = "070702"
	// cpioTrailer ends an archive. An archive without it is truncated, which is
	// worth saying rather than treating as a clean end.
	cpioTrailer = "TRAILER!!!"
)

// cpioEntry is one member: everything the header carries that this platform can
// act on, plus where the data is.
type cpioEntry struct {
	name  string
	mode  int64
	mtime int64
	size  int64
	// nlink and ino together are how a hardlink is spotted. Kept because a
	// listing that silently turns one file into two copies is a lie about the
	// archive, even though this build does not recreate the link.
	nlink int64
	ino   int64
	// uid and gid are carried only so that -tv can report what the archive says.
	// Nothing here acts on them: Windows has no numeric owner to set them on.
	uid int64
	gid int64
	// align is the boundary its format pads to: 4 in newc, 2 in the binary format, 1 in odc.
	align int64
}

func (e cpioEntry) isDir() bool     { return e.mode&0o170000 == 0o040000 }
func (e cpioEntry) isSymlink() bool { return e.mode&0o170000 == 0o120000 }
func (e cpioEntry) isRegular() bool { return e.mode&0o170000 == 0o100000 }

// readCpioHeader reads one entry's header and name. It answers a nil entry at the
// trailer, which is the only clean end.
func readCpioHeader(reader io.Reader) (*cpioEntry, error) {
	// The magic is read on its own, before the rest of the header, which is 110 bytes in
	// newc, 76 in odc and 26 in the old binary format: it says which.
	header := make([]byte, cpioHeaderSize)
	if _, err := io.ReadFull(reader, header[:6]); err != nil {
		if err == io.EOF {
			return nil, fmt.Errorf("archive ends without a %s entry, so it is truncated", cpioTrailer)
		}
		return nil, fmt.Errorf("cannot read a cpio header: %v", err)
	}
	entry, size, fields := &cpioEntry{align: 4}, cpioHeaderSize, cpioHeaderFields
	switch magic := string(header[:6]); {
	case magic == cpioMagicNewc, magic == cpioMagicCRC:
	case magic == cpioMagicOdc:
		entry.align, size, fields = 1, cpioOdcSize, cpioOdcFields
	case cpioBinaryOrder(header) != nil:
		entry.align, size, fields = 2, cpioBinarySize, cpioBinaryFields
	default:
		return nil, fmt.Errorf("unsupported cpio format %q: newc (%s), its CRC variant, odc (%s) and the old binary one are read",
			magic, cpioMagicNewc, cpioMagicOdc)
	}
	header = header[:size]
	if _, err := io.ReadFull(reader, header[6:]); err != nil {
		return nil, fmt.Errorf("cannot read a cpio header: %v", err)
	}
	values, err := fields(header)
	if err != nil {
		return nil, err
	}
	if err := entry.fill(reader, int64(size), values); err != nil || entry.name == cpioTrailer {
		return nil, err
	}
	return entry, nil
}

// fill reads the name that follows a header of size bytes, and takes from the header's fields, in
// newc's order, what is kept of them.
func (e *cpioEntry) fill(reader io.Reader, size int64, fields [13]int64) error {
	nameSize := fields[11]
	if nameSize <= 0 || nameSize > 4096 {
		return fmt.Errorf("cpio entry claims a %d-byte name", nameSize)
	}
	name := make([]byte, nameSize)
	if _, err := io.ReadFull(reader, name); err != nil {
		return fmt.Errorf("cannot read a cpio entry name: %v", err)
	}
	if err := e.skipPadding(reader, size+nameSize); err != nil {
		return err
	}
	// Cut at the *first* NUL, not trimmed from the right. The terminator is part
	// of the stored length and not part of the name, and a name holding a second
	// NUL is malformed -- cutting is what a C reader does with it, so this reads
	// the same name every other cpio reader would. Trimming from the right left
	// an embedded NUL in place, which safeArchivePath now refuses outright as
	// well; both ends of that are worth having.
	e.name, _, _ = strings.Cut(string(name), "\x00")
	e.ino, e.mode, e.uid, e.gid, e.nlink = fields[0], fields[1], fields[2], fields[3], fields[4]
	e.mtime, e.size = fields[5], fields[6] // A name field that is entirely NUL: the size says there is a name and cutting
	// at the first NUL leaves nothing. Found by the fuzzer after the cut was
	// introduced, and it is a malformed header rather than a nameless entry -- the
	// containment check would refuse the empty string downstream, but `cpio -t`
	// would already have printed a blank line for it, and skipBody would have been
	// asked to advance past a body belonging to nothing.
	if e.name == "" {
		return fmt.Errorf("cpio entry claims a %d-byte name that is empty", nameSize)
	}
	if e.size < 0 {
		return fmt.Errorf("cpio entry %s claims a negative size", e.name)
	}
	return nil
}

// cpioHeaderFields parses the thirteen hexadecimal fields after the magic.
func cpioHeaderFields(header []byte) ([13]int64, error) {
	var fields [13]int64
	for index := range fields {
		start := 6 + index*8
		text := string(header[start : start+8])
		value, err := strconv.ParseInt(strings.TrimSpace(text), 16, 64)
		if err != nil {
			return fields, fmt.Errorf("cpio header field %d is not hexadecimal: %q", index, text)
		}
		fields[index] = value
	}
	return fields, nil
}

// skipPadding passes over what follows something of this length to reach the next boundary the
// archive's format keeps. Both the header with the name and the data are padded this way.
func (e cpioEntry) skipPadding(reader io.Reader, length int64) error {
	padding := cpioPadding(length, e.align)
	if padding == 0 {
		return nil
	}
	if _, err := io.CopyN(io.Discard, reader, padding); err != nil {
		return fmt.Errorf("cannot skip cpio padding: %v", err)
	}
	return nil
}

func cpioPadding(length, align int64) int64 {
	return (align - length%align) % align
}

// writeCpioEntry writes one header, name and body, with both paddings, in newc or, for odc, in the
// octal format, which has none.
func writeCpioEntry(writer io.Writer, entry cpioEntry, body io.Reader, odc bool) error {
	name := entry.name + "\x00"
	// uid and gid are -R's, and zero without it rather than invented. Windows has no
	// numeric owner to report -- busybox-w32 writes 4095 for both, which is not a
	// user either -- and zero is the one value that reads as "not recorded"
	// wherever the archive is unpacked.
	fields := [13]int64{
		entry.ino, entry.mode, entry.uid, entry.gid, max(entry.nlink, 1), entry.mtime, entry.size,
		0, 0, 0, 0, int64(len(name)), 0,
	}
	header, align := cpioMagicNewc, int64(4)
	if odc {
		var err error
		if header, err = cpioOdcHeader(entry.name, fields); err != nil {
			return err
		}
		align = 1
	} else {
		for _, value := range fields {
			header += fmt.Sprintf("%08X", uint32(value))
		}
	}
	if _, err := io.WriteString(writer, header+name); err != nil {
		return err
	}
	if err := writeCpioPadding(writer, int64(len(header)+len(name)), align); err != nil {
		return err
	}
	if body != nil {
		written, err := io.Copy(writer, body)
		if err != nil {
			return err
		}
		if written != entry.size {
			// The size is in a header already written, so a file that changed
			// under us would silently misalign every entry after it.
			return fmt.Errorf("%s changed size while being archived: %d bytes, header says %d",
				entry.name, written, entry.size)
		}
	}
	return writeCpioPadding(writer, entry.size, align)
}

func writeCpioPadding(writer io.Writer, length, align int64) error {
	padding := cpioPadding(length, align)
	if padding == 0 {
		return nil
	}
	_, err := writer.Write(make([]byte, padding))
	return err
}

// countingReader exists for one line of output: reading an archive, both references
// end with `N blocks` on stderr, where a block is 512 bytes and N covers the whole
// archive including the trailer. Reporting it means knowing the byte total, and the
// stream may be a pipe with nothing to measure afterwards.
type countingReader struct {
	inner io.Reader
	total int64
}

func (c *countingReader) Read(buffer []byte) (int, error) {
	read, err := c.inner.Read(buffer)
	c.total += int64(read)
	return read, err
}

// cpioBlocks rounds up, which is why 388 bytes reads as `1 blocks` -- including
// busybox's disagreeing noun, kept because a differential test compares strings.
func cpioBlocks(bytes int64) int64 {
	return (bytes + 511) / 512
}

// writeCpioTrailer ends the archive. Its absence is what readCpioHeader reports as
// a truncation, so writing it is not optional.
func writeCpioTrailer(writer io.Writer, odc bool) error {
	return writeCpioEntry(writer, cpioEntry{name: cpioTrailer, nlink: 1}, nil, odc)
}
