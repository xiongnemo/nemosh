package applets

import (
	"bufio"
	"errors"
	"io"
	"strings"
)

// eachUniqLine hands on each line of input as it is read: split at newlines, a CR before one
// dropped, and under -z at NULs as well, as busybox's getline ends a line at either and its -z
// sets only what is written after one: `sort -z | uniq -z` is one line per name. Under -z a NUL
// ended nothing, so `printf 'a\0a\0b\0' | uniq -z` was a single line with a NUL added. busybox's
// getline ends a line at a NUL without -z too; that is not copied, as cut does not copy it.
//
// A line at a time, as busybox reads them: all of them were read first, so nothing was written
// until the input ended, and `uniq -d` of 19 MB peaked at 67 MiB where busybox's peaked at 1.1.
// waiting is called before a read that may wait, once what was read is used up.
func eachUniqLine(input io.Reader, zero bool, each func(string) error, waiting func() error) error {
	reader := bufio.NewReader(input)
	for {
		if reader.Buffered() == 0 {
			if err := waiting(); err != nil {
				return err
			}
		}
		chunk, err := reader.ReadString('\n')
		if chunk != "" {
			ended := strings.HasSuffix(chunk, "\n")
			chunk = strings.TrimSuffix(strings.TrimSuffix(chunk, "\n"), "\r")
			pieces := []string{chunk}
			if zero {
				pieces = strings.Split(chunk, "\x00")
				// A NUL last in the input ends the line before it, and begins none.
				if !ended && len(pieces) > 1 && pieces[len(pieces)-1] == "" {
					pieces = pieces[:len(pieces)-1]
				}
			}
			for _, piece := range pieces {
				if eachErr := each(piece); eachErr != nil {
					return eachErr
				}
			}
		}
		if err == nil {
			continue
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		return err
	}
}
