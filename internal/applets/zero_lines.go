package applets

import (
	"bufio"
	"io"
	"slices"
)

// GNU's -z, --zero-terminated: lines end in a NUL rather than a newline, read and written, and a
// newline is a character like another, as `find -print0` needs for a name with one in it. head,
// tail and cut have it by reading their input with the two exchanged and writing what they make
// with them exchanged back, so what they do to a line is one code. A carriage return is exchanged
// too, for a byte no one writes, since one before a newline is taken for that line's end and before
// a NUL is part of the name.

// exchangeZero is what a byte is read as under -z, and its own inverse.
func exchangeZero(c byte) byte {
	switch c {
	case 0:
		return '\n'
	case '\n':
		return 0
	case 1:
		return '\r'
	case '\r':
		return 1
	}
	return c
}

type zeroLinesReader struct{ reader io.Reader }

func (z zeroLinesReader) Read(buffer []byte) (int, error) {
	n, err := z.reader.Read(buffer)
	for index, c := range buffer[:n] {
		buffer[index] = exchangeZero(c)
	}
	return n, err
}

type zeroLinesWriter struct{ writer io.Writer }

func (z zeroLinesWriter) Write(data []byte) (int, error) {
	// A copy: what an applet hands a writer is still its own.
	exchanged := slices.Clone(data)
	for index, c := range exchanged {
		exchanged[index] = exchangeZero(c)
	}
	return z.writer.Write(exchanged)
}

// scanZeroLines splits at NULs, for comm and paste, which put lines side by side.
func scanZeroLines(data []byte, atEOF bool) (int, []byte, error) {
	if index := slices.Index(data, 0); index >= 0 {
		return index + 1, data[:index], nil
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

// zeroTerminated is o split at NULs under -z, before anything of it is read.
func (o *operandLines) zeroTerminated(zero bool) *operandLines {
	if zero {
		o.scanner.Split(scanZeroLines)
	} else {
		o.scanner.Split(bufio.ScanLines)
	}
	return o
}

// lineEnd is what ends a line written, with -z or without it.
func lineEnd(zero bool) string {
	if zero {
		return "\x00"
	}
	return "\n"
}
