package applets

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// dd's iflag=, oflag= and the conversions about the file rather than the data, busybox's and GNU's.

// ddFlags is what the flags ask for.
type ddFlags struct {
	// skipBytes, countBytes and seekBytes have skip=, count= and seek= be bytes and not blocks, by
	// a flag or, as GNU has it, by a B after the number.
	skipBytes, countBytes, seekBytes bool
	// fullBlock gathers short reads into whole blocks, which a pipe otherwise gives as they come.
	fullBlock bool
	appends   bool
	// writeThrough is sync and dsync: each write is on the disk before the next.
	writeThrough bool
	// flush is conv=fsync and fdatasync: the file is on the disk before dd ends.
	flush bool
	// mustExist is conv=nocreat, mustNot conv=excl, sparse conv=sparse and skipErrors noerror.
	mustExist, mustNot, sparse, skipErrors bool
}

// set reads a flag list. input is iflag's; some flags are for one side alone.
func (f *ddFlags) set(operand, list string, input bool) error {
	for _, flag := range strings.Split(list, ",") {
		switch {
		case input && flag == "skip_bytes":
			f.skipBytes = true
		case input && flag == "count_bytes":
			f.countBytes = true
		case input && flag == "fullblock":
			f.fullBlock = true
		case !input && flag == "seek_bytes":
			f.seekBytes = true
		case !input && flag == "append":
			f.appends = true
		case flag == "sync" || flag == "dsync":
			f.writeThrough = f.writeThrough || !input
		case flag == "nonblock" || flag == "noatime" || flag == "nocache" || flag == "binary":
			// A hint to Linux's cache, or what every file here is already.
		case flag == "direct":
			return fmt.Errorf("%s=direct is not supported: Windows takes only aligned buffers past its cache; oflag=dsync has each block on the disk", operand)
		default:
			return fmt.Errorf("invalid argument '%s' to '%s'", flag, operand)
		}
	}
	return nil
}

// ddOutputFlags is how of= is opened.
func (r ddRequest) outputFlags() int {
	flags := os.O_WRONLY
	switch {
	case r.flags.mustNot:
		flags |= os.O_CREATE | os.O_EXCL
	case !r.flags.mustExist:
		flags |= os.O_CREATE
	}
	if r.flags.appends {
		flags |= os.O_APPEND
	}
	if r.flags.writeThrough {
		flags |= os.O_SYNC
	}
	// Truncated where the copy begins: at the start, or with seek= at the point it names, so
	// the blocks it passes over are kept, as POSIX and busybox's ftruncate have it. notrunc
	// shortens nothing.
	if !r.notrunc && r.seek == 0 {
		flags |= os.O_TRUNC
	}
	return flags
}

// skipped, seeked and limit are skip=, seek= and count= in bytes, limit -1 for none.
func (r ddRequest) skipped() int64 {
	if r.flags.skipBytes {
		return r.skip
	}
	return r.skip * r.inputSize
}

func (r ddRequest) seeked() int64 {
	if r.flags.seekBytes {
		return r.seek
	}
	return r.seek * r.outputSize
}

// fill reads one record: what one read gives, or under fullblock reads until the block is full. The
// last of a count in bytes is cut short.
func (r ddRequest) fill(source io.Reader, block []byte, taken int64) (int, error) {
	if r.flags.countBytes && r.hasCount {
		block = block[:min(int64(len(block)), r.count-taken)]
	}
	if !r.flags.fullBlock {
		return source.Read(block)
	}
	length, err := io.ReadFull(source, block)
	if errors.Is(err, io.ErrUnexpectedEOF) {
		err = nil
	}
	return length, err
}

// done is whether count= has been met.
func (r ddRequest) done(read ddCounts, taken int64) bool {
	switch {
	case !r.hasCount:
		return false
	case r.flags.countBytes:
		return taken >= r.count
	}
	return read.full+read.partial >= r.count
}

// passError is conv=noerror past a read that failed: the block is passed over, and under conv=sync
// NULs are put in its place, so what follows is where it was. It answers whether it could.
func (r ddRequest) passError(source io.Reader, output *ddOutput, position int64) bool {
	seeker, ok := source.(io.Seeker)
	if !ok {
		return false
	}
	if _, err := seeker.Seek(position+r.inputSize, io.SeekStart); err != nil {
		return false
	}
	return !r.syncPad || output.write(make([]byte, r.inputSize)) == nil
}

// makeSparse marks a file as one whose holes take no room, for conv=sparse.
func makeSparse(file *os.File) {
	var returned uint32
	_ = windows.DeviceIoControl(windows.Handle(file.Fd()), windows.FSCTL_SET_SPARSE, nil, 0, nil, 0, &returned, nil)
}

// ddProgress is status=progress, GNU's: the line that says how much has been copied, drawn over
// itself every second and left as the last line said.
type ddProgress struct {
	stderr  io.Writer
	started time.Time
	drawn   time.Time
	width   int
}

func (p *ddProgress) note(copied int64) {
	if p == nil || time.Since(p.drawn) < time.Second {
		return
	}
	p.drawn = time.Now()
	line := p.line(copied, "%.0f s")
	fmt.Fprintf(p.stderr, "\r%-*s", p.width, line)
	p.width = len(line)
}

func (p *ddProgress) line(copied int64, seconds string) string {
	elapsed := time.Since(p.started).Seconds()
	size := fmt.Sprintf("%d bytes", copied)
	if copied >= 1000 {
		size += " (" + ddSize(float64(copied), 1000, "B")
		if copied >= 1024 {
			size += ", " + ddSize(float64(copied), 1024, "iB")
		}
		size += ")"
	}
	return size + " copied, " + fmt.Sprintf(seconds, elapsed) + ", " + ddSize(float64(copied)/max(elapsed, 1e-9), 1000, "B") + "/s"
}

// finish ends the line being drawn, if one is, and says the total.
func (p *ddProgress) finish(copied int64) {
	if p == nil {
		return
	}
	if p.width > 0 {
		fmt.Fprintln(p.stderr)
	}
	fmt.Fprintln(p.stderr, p.line(copied, "%g s"))
}

// ddSize is a size as GNU's dd says one, `3.0 MB` and `2.9 MiB`: one decimal place under ten.
func ddSize(value, base float64, unit string) string {
	letters := " kMGTPE"
	if base == 1024 {
		letters = " KMGTPE"
	}
	index := 0
	for value >= base && index < len(letters)-1 {
		value /= base
		index++
	}
	if index == 0 {
		return fmt.Sprintf("%.0f %s", value, strings.TrimPrefix(unit, "i"))
	}
	places := 0
	if value < 10 {
		places = 1
	}
	return fmt.Sprintf("%.*f %c%s", places, value, letters[index], unit)
}

// allZero is whether a record holds nothing but NULs.
func allZero(record []byte) bool {
	return len(bytes.TrimLeft(record, "\x00")) == 0
}
