package applets

import (
	"bufio"
	"io"
	"strings"
	"unicode/utf8"
)

// awkRecords is a file awk reads its records from, up to a newline, a character, or what a regular expression
// matches: RS of more than one character is one, as busybox and gawk have it, `RS="\r\n"` and `RS="[0-9]+"`,
// where POSIX leaves it open. It was taken for its first character without a word.
//
// held is what has been read and is part of no record yet: a match is only known to be whole once there is
// something after it, or nothing left to read.
type awkRecords struct {
	reader *bufio.Reader
	held   string
	ended  bool
}

func newAwkRecords(from io.Reader) *awkRecords { return &awkRecords{reader: bufio.NewReader(from)} }

// ReadString reads up to a byte and with it, as bufio's does, what is held first.
func (r *awkRecords) ReadString(delimiter byte) (string, error) {
	if at := strings.IndexByte(r.held, delimiter); at >= 0 {
		text := r.held[:at+1]
		r.held = r.held[at+1:]
		return text, nil
	}
	held := r.held
	r.held = ""
	text, err := r.reader.ReadString(delimiter)
	return held + text, err
}

// readUntil reads up to what re matches, which is taken off; one that matches nothing at all is no separator.
func (r *awkRecords) readUntil(re *posixRegex) (string, bool, error) {
	for from := 0; ; {
		if from <= len(r.held) {
			if match := re.FindStringIndex(r.held[from:]); match != nil {
				first, last := from+match[0], from+match[1]
				switch {
				case first == last && last < len(r.held):
					_, size := utf8.DecodeRuneInString(r.held[last:])
					from = last + size
					continue
				case first < last && (last < len(r.held) || r.ended):
					record := r.held[:first]
					r.held = r.held[last:]
					return record, true, nil
				}
			}
		}
		if r.ended {
			record := r.held
			r.held = ""
			return record, record != "", nil
		}
		// As much again as is held, so a long record is not searched over for every block of it.
		block := make([]byte, max(4096, len(r.held)))
		count, err := r.reader.Read(block)
		r.held, from = r.held+string(block[:count]), 0
		if err == io.EOF {
			r.ended = true
		} else if err != nil {
			return "", false, err
		}
	}
}
