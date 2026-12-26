package applets

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
)

// splitChunkOutput is where -n's chunks go: each to the next file, which is made when the
// chunk's first byte comes, so a file is never begun for nothing, or at the chunk's end, empty,
// unless -e elides it; and for K/N only chunk K, to stdout.
type splitChunkOutput struct {
	view     ProcessView
	names    *splitNamer
	elide    bool
	stdout   io.Writer
	file     *os.File
	creating bool
}

func (o *splitChunkOutput) chunk(number, k int64) io.Writer {
	switch {
	case k == 0:
		o.creating = true
		return o
	case number == k:
		return o.stdout
	}
	return io.Discard
}

func (o *splitChunkOutput) Write(p []byte) (int, error) {
	if o.file == nil {
		if err := o.open(); err != nil {
			return 0, err
		}
	}
	return o.file.Write(p)
}

func (o *splitChunkOutput) open() error {
	name, err := o.names.next()
	if err == nil {
		o.file, err = createSplitFile(o.view, name)
	}
	return err
}

// finish ends a chunk, its file made empty if nothing came, unless the chunk failed.
func (o *splitChunkOutput) finish(err error) error {
	if !o.creating {
		return err
	}
	o.creating = false
	if err == nil && o.file == nil && !o.elide {
		err = o.open()
	}
	if o.file != nil {
		err = errors.Join(err, o.file.Close())
		o.file = nil
	}
	return err
}

// splitRoundRobin is r/N: line i to file i%N, each made when its first line comes, which in
// the first round is in order, and the ones no line came to made empty at the end unless -e;
// for r/K/N only file K's lines, to stdout.
func splitRoundRobin(ctx context.Context, input io.Reader, out *splitChunkOutput, c splitChunks) (err error) {
	reader := bufio.NewReaderSize(input, 64<<10)
	stdout := bufio.NewWriter(out.stdout)
	var files []*os.File
	var buffers []*bufio.Writer
	defer func() {
		for index, file := range files {
			err = errors.Join(err, buffers[index].Flush(), file.Close())
		}
	}()
	line := int64(0)
	for count := 0; ; count++ {
		if count%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		piece, readErr := reader.ReadSlice('\n')
		if len(piece) > 0 {
			var writeErr error
			switch {
			case c.k > 0:
				if line == c.k-1 {
					_, writeErr = stdout.Write(piece)
				}
			case line == int64(len(files)):
				if writeErr = out.open(); writeErr == nil {
					files, buffers = append(files, out.file), append(buffers, bufio.NewWriter(out.file))
					out.file = nil
					_, writeErr = buffers[line].Write(piece)
				}
			default:
				_, writeErr = buffers[line].Write(piece)
			}
			if writeErr != nil {
				return writeErr
			}
		}
		switch {
		case readErr == nil:
			line = (line + 1) % c.n
		case errors.Is(readErr, bufio.ErrBufferFull):
		case errors.Is(readErr, io.EOF):
			return splitRoundRobinEnd(ctx, out, c, int64(len(files)), stdout)
		default:
			return readErr
		}
	}
}

// splitRoundRobinEnd makes, empty, the files no line came to, unless -e or K/N.
func splitRoundRobinEnd(ctx context.Context, out *splitChunkOutput, c splitChunks, made int64, stdout *bufio.Writer) error {
	if c.k > 0 {
		return stdout.Flush()
	}
	for ; made < c.n && !out.elide; made++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		out.creating = true
		if err := out.finish(nil); err != nil {
			return err
		}
	}
	return nil
}
