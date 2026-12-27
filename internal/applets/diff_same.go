package applets

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
)

// sameFiles is whether both are files on disk with the same bytes in them, which is asked before
// either is read into lines: the same whatever is ignored, and what most files of two trees are
// under -r. Two of 20 MB were 128 MB of lines to find it out. -y writes them out all the same.
func (r diffRequest) sameFiles(ctx context.Context) bool {
	if r.absent[0] || r.absent[1] || r.left == "-" || r.right == "-" || r.sideBySide && !r.brief {
		return false
	}
	view := ProcessViewFromContext(ctx)
	var files [2]*os.File
	var infos [2]os.FileInfo
	for side, name := range [2]string{r.left, r.right} {
		native, err := resolveHostPath(view, name)
		if err != nil {
			return false
		}
		if infos[side], err = os.Stat(native); err != nil || !infos[side].Mode().IsRegular() {
			return false
		}
		if side == 1 && infos[0].Size() != infos[1].Size() {
			return false
		}
		if files[side], err = os.Open(native); err != nil {
			return false
		}
		defer files[side].Close()
	}
	if os.SameFile(infos[0], infos[1]) {
		return true
	}
	size := min(infos[0].Size()+1, 64<<10)
	left, right := make([]byte, size), make([]byte, size)
	for ctx.Err() == nil {
		count, err := io.ReadFull(files[0], left)
		other, otherErr := io.ReadFull(files[1], right)
		if count != other || !bytes.Equal(left[:count], right[:other]) {
			return false
		}
		if err != nil || otherErr != nil {
			return atEnd(err) && atEnd(otherErr)
		}
	}
	return false
}

// atEnd is a read's error that says no more than that the file has ended.
func atEnd(err error) bool { return err == io.EOF || err == io.ErrUnexpectedEOF }

// saySame is -s's word for two files with no difference, and nothing without it.
func (r diffRequest) saySame(stdout io.Writer) error {
	if !r.same {
		return nil
	}
	_, err := fmt.Fprintf(stdout, "Files %s and %s are identical\n", r.left, r.right)
	return err
}
