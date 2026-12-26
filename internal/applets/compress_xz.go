package applets

import (
	"bufio"
	"errors"
	"io"

	"github.com/ulikunitz/xz"
	"github.com/ulikunitz/xz/lzma"

	"github.com/xiongnemo/nemosh/internal/digest"
)

// A stream checked with SHA-256 is checked with the system's, CNG's, which is what the xz nemosh
// carries asks for in place of crypto/sha256 (third_party/ulikunitz-xz). The check is made, where
// busybox's unxz makes none.
func init() { xz.SHA256New = digest.SHA256 }

// xz, unxz, xzcat, lzma, unlzma and lzcat, through ulikunitz/xz. busybox's xz and lzma only read,
// and answer with their usage without -d; these write too, as xz-utils' do, since tar's -cJ and
// -c --lzma have the encoders in the binary, where busybox's tar runs an xz it finds on PATH.
//
// What busybox says of data they cannot read is said here too: an xz stream cut short or
// damaged is `corrupted data`, and an lzma header that will not read is `bad lzma header`.
// Data that is not xz at all busybox's decoder reads as nothing and exits 0, which this one
// does not: it is `invalid magic`, as gunzip says it of what is not gzip.

// xzDecompressor reads xz's data, magic first.
func xzDecompressor(input *bufio.Reader) (io.Reader, error) {
	if !startsWith(input, xzMagic) {
		return nil, faultMagic
	}
	end := &xzEnd{reader: input}
	reader, err := xz.NewReader(end)
	if err != nil {
		return nil, faultCorrupted
	}
	return xzFaults{reader: reader, end: end}, nil
}

// xzEnd watches what the decoder reads for how it ends. A whole stream ends with its footer's
// magic, YZ, and nothing after it but zeros, the padding between streams. The decoder took a
// stream cut off in a block's header for an empty one and said nothing, where busybox's says
// corrupted data.
type xzEnd struct {
	reader io.Reader
	// last is the last byte that was not a zero and the byte before it; previous is the last
	// byte of all.
	last     [2]byte
	previous byte
}

func (e *xzEnd) Read(p []byte) (int, error) {
	n, err := e.reader.Read(p)
	for _, b := range p[:n] {
		if b != 0 {
			e.last = [2]byte{e.previous, b}
		}
		e.previous = b
	}
	return n, err
}

func (e *xzEnd) whole() bool { return e.last == [2]byte{'Y', 'Z'} }

// lzmaDecompressor reads the lzma format, which has no magic, only a header.
func lzmaDecompressor(input *bufio.Reader) (io.Reader, error) {
	reader, err := lzma.NewReader(input)
	if err != nil {
		return nil, compressFault("bad lzma header")
	}
	return xzFaults{reader: reader}, nil
}

// xzFaults is a decoder whose every failure is busybox's word for it, corrupted data, and an
// xz stream's end one only where the stream is whole.
type xzFaults struct {
	reader io.Reader
	end    *xzEnd
}

func (r xzFaults) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	switch {
	case err == nil:
	case !errors.Is(err, io.EOF), r.end != nil && !r.end.whole():
		return n, faultCorrupted
	}
	return n, err
}

// xzCompressor compresses at a level, 0 to 9, or 6 for -1, which is how much it looks back over: xz's
// own table of it, 256 KB to 64 MB. One thread compresses, and to somewhat more than xz's own.
func xzCompressor(out io.Writer, codec string, level int, check string) (io.WriteCloser, error) {
	if level < 0 {
		level = 6
	}
	dictionary := [10]int{1 << 18, 1 << 20, 1 << 21, 1 << 22, 1 << 22, 1 << 23, 1 << 23, 1 << 24, 1 << 25, 1 << 26}[level]
	if codec == "lzma" {
		return lzma.WriterConfig{DictCap: dictionary}.NewWriter(out)
	}
	config := xz.WriterConfig{DictCap: dictionary}
	switch check {
	case "none":
		config.NoCheckSum = true
	case "crc32":
		config.CheckSum = xz.CRC32
	case "sha256":
		config.CheckSum = xz.SHA256
	}
	return config.NewWriter(out)
}
