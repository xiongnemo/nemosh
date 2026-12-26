package applets

import (
	"bufio"
	"bytes"
	"io"
	"strings"
)

// Several files are ONE stream.
//
// Measured against busybox-w32 on 2026-08-22: `sed -n '3p' f1.txt f2.txt`
// answers the third line *overall*, and `$` is the last line of the last file.
// So sed cannot loop over its operands applying the script to each -- which is
// what it did. That did not matter while sed had no addresses, and would have
// been silently wrong the moment it had.
//
// `$` also needs to know whether the current line is the last one, which means
// one line of lookahead. One line, not the whole input: sed is a filter, and
// reading a log into memory to find out where it ends is not what a filter does.
// And only when a `$` is asked about: read before every line, it held each line back until the
// next had come, so `tail -f log | sed s/a/b/` was always one line behind.

// sedStream yields lines across a sequence of inputs, telling the caller when it
// has reached the last one.
type sedStream struct {
	inputs  []sedInput
	next    int
	current io.ReadCloser
	scanner *bufio.Scanner
	// name is the file the last line given out came from, F's.
	name string
	// head is the line to yield, read one ahead when AtLast had to know, and headName the file it
	// is from. headEnded is whether it had a terminator. It travels out
	// with the line, because the stream may have read one ahead -- so asking the stream
	// after the fact answers about the *lookahead* and not about the line just
	// emitted.
	head, headName string
	hasHead        bool
	headEnded      bool
	// failed is an error the lookahead met, which is the next line's to report.
	failed error
	// onOpenError is how an unreadable operand is reported. busybox warns and
	// carries on with status 1 (editors/sed.c:1061), so the stream keeps going.
	onOpenError func(error)
	// binary is -b, which keeps a line's carriage return as part of the line, as
	// busybox-w32 reads a file in binary mode for it: `sed -b 's/$/X/'` puts the X
	// after the CR, and `sed -b -i` writes a CRLF file back as CRLF.
	binary bool
	// nul is -z: a line ends with a NUL, and a carriage return is a character of it.
	nul bool
	// unbuffered is -u: the input is read a byte at a time, so what follows the last line used is
	// left for whoever reads it next, `(sed -u 1q; sort)`.
	unbuffered bool
}

// sedInput is a file to read: its name, and how to open it.
type sedInput struct {
	name string
	open func() (io.ReadCloser, error)
}

func (p *sedProgram) newStream(onOpenError func(error)) *sedStream {
	return &sedStream{binary: p.binary, nul: p.nullData, unbuffered: p.unbuffered, onOpenError: onOpenError}
}

func (s *sedStream) add(name string, open func() (io.ReadCloser, error)) {
	s.inputs = append(s.inputs, sedInput{name, open})
}

// parts is the stream, or with separate a stream for each of its files.
func (s *sedStream) parts(separate bool) []*sedStream {
	if !separate {
		return []*sedStream{s}
	}
	var parts []*sedStream
	for _, input := range s.inputs {
		part := *s
		part.inputs = []sedInput{input}
		parts = append(parts, &part)
	}
	return parts
}

// Next answers the line, whether that line was terminated in the input, and
// whether there was a line at all.
func (s *sedStream) Next() (string, bool, bool, error) {
	if !s.hasHead && s.failed == nil {
		s.failed = s.fill()
	}
	if s.failed != nil || !s.hasHead {
		return "", false, false, s.failed
	}
	s.hasHead, s.name = false, s.headName
	return s.head, s.headEnded, true, nil
}

// fill reads the next line into head, crossing into the following input when the
// current one runs out.
func (s *sedStream) fill() error {
	for {
		if s.scanner != nil {
			if s.scanner.Scan() {
				// The token keeps its terminator, so the line is split off it here
				// and the terminator remembered. sed follows busybox in dropping a
				// carriage return -- measured, both turn a CRLF file into LF -- so
				// only
				// whether there *was* an ending is kept, not which one.
				line, ending := splitLineEnding(s.scanner.Text())
				if s.nul {
					line, ending = s.scanner.Text(), ""
					if trimmed, ok := strings.CutSuffix(line, "\x00"); ok {
						line, ending = trimmed, "\x00"
					}
				}
				if s.binary && ending == "\r\n" {
					line += "\r"
				}
				s.head, s.headName, s.hasHead, s.headEnded = line, s.inputs[s.next-1].name, true, ending != ""
				return nil
			}
			if err := s.scanner.Err(); err != nil {
				return err
			}
			if err := s.current.Close(); err != nil {
				return err
			}
			s.scanner, s.current = nil, nil
		}
		if s.next >= len(s.inputs) {
			return nil
		}
		opener := s.inputs[s.next].open
		s.next++
		input, err := opener()
		if err != nil {
			s.onOpenError(err)
			continue
		}
		s.current = input
		s.scanner = bufio.NewScanner(input)
		if s.unbuffered {
			s.scanner = bufio.NewScanner(oneByteReader{input})
		}
		s.scanner.Buffer(make([]byte, 0, 64*1024), maxTextLine)
		// The terminator stays in the token, so fill can tell an unterminated final
		// line from a terminated one -- which is what sed's last newline turns on.
		s.scanner.Split(scanLineWithEnding)
		if s.nul {
			s.scanner.Split(scanRecordWithNul)
		}
	}
}

// scanRecordWithNul is scanLineWithEnding for -z: a record ends with a NUL, which it keeps.
func scanRecordWithNul(data []byte, atEOF bool) (int, []byte, error) {
	if index := bytes.IndexByte(data, 0); index >= 0 {
		return index + 1, data[:index+1], nil
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

// oneByteReader reads its reader a byte at a time.
type oneByteReader struct{ reader io.Reader }

func (r oneByteReader) Read(into []byte) (int, error) {
	return r.reader.Read(into[:min(len(into), 1)])
}

// AtLast reports whether the line just returned was the final one, which is what
// the `$` address asks. It reads the next line to know.
func (s *sedStream) AtLast() bool {
	if !s.hasHead && s.failed == nil {
		s.failed = s.fill()
	}
	return !s.hasHead && s.failed == nil
}

// Close releases whatever input is still open, which matters when `q` stopped
// the run early.
func (s *sedStream) Close() error {
	if s.current == nil {
		return nil
	}
	err := s.current.Close()
	s.current, s.scanner = nil, nil
	return err
}
