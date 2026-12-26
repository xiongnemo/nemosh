package applets

import (
	"archive/tar"
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// GNU's -r, which adds to the end of an archive, and -u, which adds what is newer than the archive's
// own copy of it. An archive that is not there is made. busybox has neither.

// openToAdd opens the archive to be added to, at where its last entry ends, the blocks of zeros that
// ended it cut off, and answers with the times of what it holds. A compressed archive cannot be added
// to, and one that will not read is left as it is.
func (r tarRequest) openToAdd() (*os.File, map[string]int64, error) {
	if r.file == "" || r.file == "-" {
		return nil, nil, errors.New("-r and -u need an archive file, -f FILE")
	}
	if r.lzw || r.creationCompression() != "" {
		return nil, nil, errCompressedArchive
	}
	native, err := resolveHostPath(r.view, r.file)
	if err != nil {
		return nil, nil, cannotOpen(r.file, err)
	}
	file, err := os.OpenFile(native, os.O_RDWR|os.O_CREATE, createMode(r.view, 0o666))
	if err != nil {
		return nil, nil, cannotOpen(r.file, err)
	}
	held, end, err := tarMembers(file)
	if err == nil {
		if err = file.Truncate(end); err == nil {
			_, err = file.Seek(end, io.SeekStart)
		}
		if err != nil {
			err = operandFailure(r.file, err)
		}
	}
	if err != nil {
		file.Close()
		return nil, nil, err
	}
	return file, held, nil
}

var errCompressedArchive = errors.New("cannot update compressed archives")

// tarMembers is the names an archive holds, each with the latest time it is there with, and where the
// last entry ends. Each entry is read to its end, which is what says where that is.
func tarMembers(file *os.File) (map[string]int64, int64, error) {
	head := make([]byte, 512)
	count, _ := io.ReadFull(file, head)
	start := bufio.NewReader(bytes.NewReader(head[:count]))
	if gzipped, bzipped, xzed := tarCompression(start); gzipped || bzipped || xzed || startsWith(start, lzwMagic) {
		return nil, 0, errCompressedArchive
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, 0, err
	}
	held, end := map[string]int64{}, int64(0)
	for reader := tar.NewReader(file); ; {
		header, err := reader.Next()
		if err == io.EOF {
			return held, end, nil
		}
		if err == nil {
			_, err = io.Copy(io.Discard, reader)
		}
		if err != nil {
			return nil, 0, fmt.Errorf("invalid tar archive: %v", err)
		}
		at, err := file.Seek(0, io.SeekCurrent)
		if err != nil {
			return nil, 0, err
		}
		end = (at + 511) &^ 511
		name := strings.TrimSuffix(header.Name, "/")
		if when, there := held[name]; !there || header.ModTime.Unix() > when {
			held[name] = header.ModTime.Unix()
		}
	}
}

// upToDate is whether -u passes a name over: the archive has it, no older to the second.
func (c *tarCreation) upToDate(member string, info os.FileInfo) bool {
	when, there := c.held[member]
	return there && when >= info.ModTime().Unix()
}

// removeStored takes away what was stored, --remove-files, once the archive is whole: what is in a
// directory before the directory, which stays when something else is in it, and that is said.
func (c *tarCreation) removeStored() {
	for index := len(c.stored) - 1; index >= 0; index-- {
		if err := os.Remove(c.stored[index].native); err != nil {
			c.passOver(cannotRemove(c.stored[index].name, err))
		}
	}
}
