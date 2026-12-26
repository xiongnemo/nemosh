package applets

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

// xz -l reads no data: each stream of a .xz ends with an index of its blocks, and a footer that says how
// long the index is, so the file is read from its end.

const xzFooterSize = 12

// xzListing is `xz -l`'s line for one file.
func xzListing(native, path string) (string, error) {
	file, err := os.Open(native)
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	var streams, blocks int
	var plain int64
	check := ""
	for end := info.Size(); end > 0; {
		stream, err := readXzStream(file, end)
		if err != nil {
			return "", err
		}
		if stream.start == end {
			// Zeros between two streams.
			end -= 4
			continue
		}
		streams, blocks, plain = streams+1, blocks+stream.blocks, plain+stream.plain
		if check != "" && check != stream.check {
			check = "Mixed"
		} else {
			check = stream.check
		}
		end = stream.start
	}
	if streams == 0 {
		return "", faultMagic
	}
	return fmt.Sprintf("%5d %7d  %11s  %11s  %5s  %-7s %s", streams, blocks, xzSize(info.Size()), xzSize(plain),
		xzRatio(info.Size(), plain), check, path), nil
}

type xzStream struct {
	// start is where the stream begins, or its end for four bytes of padding.
	start  int64
	blocks int
	plain  int64
	check  string
}

// readXzStream reads the stream that ends at end.
func readXzStream(file io.ReaderAt, end int64) (xzStream, error) {
	if end < 2*xzFooterSize {
		return xzStream{}, faultMagic
	}
	var footer [xzFooterSize]byte
	if _, err := file.ReadAt(footer[:], end-xzFooterSize); err != nil {
		return xzStream{}, err
	}
	if binary.LittleEndian.Uint32(footer[8:]) == 0 {
		return xzStream{start: end}, nil
	}
	if footer[10] != 'Y' || footer[11] != 'Z' {
		return xzStream{}, faultMagic
	}
	size := (int64(binary.LittleEndian.Uint32(footer[4:])) + 1) * 4
	at := end - xzFooterSize - size
	if at < xzFooterSize || size > 1<<26 {
		return xzStream{}, faultCorrupted
	}
	index := make([]byte, size)
	if _, err := file.ReadAt(index, at); err != nil {
		return xzStream{}, err
	}
	stream := xzStream{start: at, check: xzCheckName(footer[9] & 0xf)}
	rest := index[1:]
	next := func() int64 {
		value, used := binary.Uvarint(rest)
		if used <= 0 || value > 1<<62 {
			rest = nil
			return -1
		}
		rest = rest[used:]
		return int64(value)
	}
	count := next()
	if index[0] != 0 || count < 0 || count > size {
		return xzStream{}, faultCorrupted
	}
	for range count {
		packed, plain := next(), next()
		if packed < 0 || plain < 0 {
			return xzStream{}, faultCorrupted
		}
		stream.start -= (packed + 3) &^ 3
		stream.plain += plain
	}
	stream.blocks = int(count)
	if stream.start -= xzFooterSize; stream.start < 0 {
		return xzStream{}, faultCorrupted
	}
	return stream, nil
}

func xzCheckName(kind byte) string {
	switch kind {
	case 0:
		return "None"
	case 1:
		return "CRC32"
	case 4:
		return "CRC64"
	case 10:
		return "SHA-256"
	}
	return fmt.Sprintf("Unknown-%d", kind)
}
