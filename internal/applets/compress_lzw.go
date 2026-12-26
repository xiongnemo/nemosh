package applets

import (
	"bufio"
	"io"
)

// The .Z format, compress's, which uncompress, gunzip, zcat and tar read and nothing here writes: LZW
// with codes of 9 bits that grow to as many as 16, as compress(1) wrote it from 1984. Codes come in
// groups of eight, as many bytes as each code has bits, and what is left of a group when the codes
// grow or the table is cleared is passed over, a quirk of the first program that the format kept.

var lzwMagic = []byte{0x1f, 0x9d}

const (
	lzwFirstBits = 9
	lzwMostBits  = 16
	// lzwClear, in block mode, is the code that empties the table.
	lzwClear = 256
)

type lzwReader struct {
	input *bufio.Reader
	block bool
	// most is the bits a code may grow to, bits what it has now, and limit the last code of that many.
	most, bits int
	limit      int
	// group is the bytes of the group being read, and at the bit its next code begins at.
	group []byte
	at    int
	// prefix and suffix are the table: a code is another code's text and one byte more.
	prefix [1 << lzwMostBits]uint16
	suffix [1 << lzwMostBits]byte
	free   int
	// before is the last code, -1 for none, and first the first byte of its text.
	before int
	first  byte
	// text is what is decoded and not yet read.
	text  []byte
	stack []byte
	err   error
}

// newLzwReader reads the header, whose magic has been seen.
func newLzwReader(input *bufio.Reader) (io.Reader, error) {
	var header [3]byte
	if _, err := io.ReadFull(input, header[:]); err != nil {
		return nil, faultEnd
	}
	reader := &lzwReader{input: input, block: header[2]&0x80 != 0, most: int(header[2] & 0x1f), before: -1}
	if reader.most < lzwFirstBits || reader.most > lzwMostBits {
		return nil, faultCorrupted
	}
	for code := range 256 {
		reader.suffix[code] = byte(code)
	}
	reader.free = 256
	if reader.block {
		reader.free = lzwClear + 1
	}
	reader.setBits(lzwFirstBits)
	return reader, nil
}

func (r *lzwReader) setBits(bits int) {
	r.bits, r.limit = bits, 1<<bits-1
	if bits == r.most {
		// One past the last, since the table never holds more and the codes never grow again.
		r.limit = 1 << bits
	}
	r.group, r.at = r.group[:0], 0
}

func (r *lzwReader) Read(buffer []byte) (int, error) {
	for len(r.text) == 0 {
		if r.err != nil {
			return 0, r.err
		}
		r.err = r.decode()
	}
	count := copy(buffer, r.text)
	r.text = r.text[count:]
	return count, nil
}

// code is the next code, or io.EOF.
func (r *lzwReader) code() (int, error) {
	if r.free > r.limit {
		r.setBits(r.bits + 1)
	}
	if r.at+r.bits > 8*len(r.group) {
		r.group = append(r.group[:0], make([]byte, r.bits)...)
		count, err := io.ReadFull(r.input, r.group)
		if err != nil && err != io.ErrUnexpectedEOF {
			return 0, err
		}
		r.group, r.at = r.group[:count], 0
		if r.bits > 8*count {
			return 0, io.EOF
		}
	}
	value := 0
	for bit := range r.bits {
		at := r.at + bit
		value |= int(r.group[at/8]>>(at%8)&1) << bit
	}
	r.at += r.bits
	return value, nil
}

// decode puts one code's text in r.text.
func (r *lzwReader) decode() error {
	code, err := r.code()
	if err != nil {
		return err
	}
	if r.before < 0 {
		if code >= 256 {
			return faultCorrupted
		}
		r.before, r.first = code, byte(code)
		r.text = append(r.text[:0], r.first)
		return nil
	}
	if code == lzwClear && r.block {
		// The code after a clear makes an entry, as compress's own decoder makes one, at the number
		// of the clear itself.
		r.free = lzwClear
		r.setBits(lzwFirstBits)
		if code, err = r.code(); err != nil {
			return err
		}
	}
	entered := code
	r.stack = r.stack[:0]
	if code >= r.free {
		if code > r.free {
			return faultCorrupted
		}
		// The entry about to be made: the last code's text and its own first byte.
		r.stack = append(r.stack, r.first)
		code = r.before
	}
	for code >= 256 {
		r.stack = append(r.stack, r.suffix[code])
		code = int(r.prefix[code])
	}
	r.first = byte(code)
	r.stack = append(r.stack, r.first)
	r.text = r.text[:0]
	for index := len(r.stack) - 1; index >= 0; index-- {
		r.text = append(r.text, r.stack[index])
	}
	if r.free < 1<<r.most {
		r.prefix[r.free], r.suffix[r.free] = uint16(r.before), r.first
		r.free++
	}
	r.before = entered
	return nil
}
