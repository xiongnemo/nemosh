package applets

import (
	"encoding/binary"
	"fmt"
	"strconv"
)

// cpio's two older headers. odc is POSIX's portable one, `cpio -H odc` and pax's, and macOS's .pkg:
// 76 bytes of octal, and nothing padded. The old binary one is what GNU's cpio writes when no format
// is asked for, so what a Debian machine's `ls | cpio -o` made: 26 bytes, sixteen bits a field in the
// writer's byte order, its two longs with the high half first, padded to two bytes. busybox's reads
// neither. odc is written too; the binary format, which holds an inode in 16 bits, is not.

const (
	cpioMagicOdc   = "070707"
	cpioOdcSize    = 76
	cpioBinarySize = 26
	// cpioMagicBinary is 070707 as a number.
	cpioMagicBinary = 0o070707
)

// cpioOdcFields parses odc's fields, into newc's order.
func cpioOdcFields(header []byte) ([13]int64, error) {
	var fields [13]int64
	// dev ino mode uid gid nlink rdev mtime namesize filesize
	at := 6
	for _, field := range [...]struct{ width, into int }{{6, 7}, {6, 0}, {6, 1}, {6, 2}, {6, 3}, {6, 4}, {6, 9}, {11, 5}, {6, 11}, {11, 6}} {
		text := string(header[at : at+field.width])
		value, err := strconv.ParseInt(text, 8, 64)
		if err != nil {
			return fields, fmt.Errorf("cpio header field at %d is not octal: %q", at, text)
		}
		fields[field.into] = value
		at += field.width
	}
	return fields, nil
}

// cpioBinaryOrder is the byte order of an old binary header, or nil when it is not one.
func cpioBinaryOrder(header []byte) binary.ByteOrder {
	switch {
	case binary.LittleEndian.Uint16(header) == cpioMagicBinary:
		return binary.LittleEndian
	case binary.BigEndian.Uint16(header) == cpioMagicBinary:
		return binary.BigEndian
	}
	return nil
}

// cpioBinaryFields reads the binary header's fields, into newc's order.
func cpioBinaryFields(header []byte) ([13]int64, error) {
	order := cpioBinaryOrder(header)
	short := func(index int) int64 { return int64(order.Uint16(header[2*index:])) }
	long := func(index int) int64 { return short(index)<<16 | short(index+1) }
	return [13]int64{short(2), short(3), short(4), short(5), short(6), long(8), long(11), short(1), 0, short(7), 0, short(10), 0}, nil
}

// cpioOdcHeader is the header odc has for fields, in newc's order. The serial number wraps at its 18
// bits, which nothing reads for a file of one link.
func cpioOdcHeader(name string, fields [13]int64) (string, error) {
	if fields[6] >= 1<<33 || fields[5] < 0 || fields[5] >= 1<<33 || fields[2] >= 1<<18 || fields[3] >= 1<<18 {
		return "", fmt.Errorf("%s: its size, time or owner is more than odc's header holds; -H newc has room", name)
	}
	return fmt.Sprintf("%s%06o%06o%06o%06o%06o%06o%06o%011o%06o%011o", cpioMagicOdc, 0, fields[0]&(1<<18-1), fields[1],
		fields[2], fields[3], fields[4], 0, fields[5], fields[11], fields[6]), nil
}
