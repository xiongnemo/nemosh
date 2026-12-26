package applets

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
)

// splitChunks is GNU's -n CHUNKS, which busybox's split has not got, read and split as
// coreutils 9.7 does (src/split.c). N is N files of the input's bytes, the first size%N of them
// one byte longer than the rest. l/N has the same boundaries, and each chunk runs on to the end
// of the line its last byte is in, so a chunk that a long line ran past is empty. r/N sends
// line i to file i%N in turn. K/N of each sends only the Kth chunk to stdout. All N files are
// made, the empty ones too, unless -e is given.
type splitChunks struct {
	mode byte // 0 for bytes, 'l' for lines, 'r' for round robin
	k, n int64
}

func parseSplitChunks(text string) (splitChunks, error) {
	text = strings.TrimLeft(text, " \t\n\v\f\r")
	var chunks splitChunks
	if len(text) >= 2 && (text[0] == 'l' || text[0] == 'r') && text[1] == '/' {
		chunks.mode, text = text[0], text[2:]
	}
	if before, after, found := strings.Cut(text, "/"); found {
		if k, ok := splitChunkNumber(before); ok {
			n, err := splitChunkCount(after)
			if err != nil {
				return chunks, err
			}
			if k < 1 || k > n {
				return chunks, fmt.Errorf("invalid chunk number: '%s'", before)
			}
			chunks.k, chunks.n = k, n
			return chunks, nil
		}
	}
	n, err := splitChunkCount(text)
	chunks.n = n
	return chunks, err
}

// splitChunkNumber is a number as strtoimax reads one, the largest there is for too many digits.
func splitChunkNumber(text string) (int64, bool) {
	value, err := strconv.ParseInt(text, 10, 64)
	return value, err == nil || errors.Is(err, strconv.ErrRange)
}

func splitChunkCount(text string) (int64, error) {
	value, ok := splitChunkNumber(text)
	if !ok || value < 1 {
		return 0, fmt.Errorf("invalid number of chunks: '%s'", text)
	}
	return value, nil
}

// suffixNeeded is how many characters of base names N files take: GNU's set_suffix_length,
// which counts a FROM below N in with them.
func (c splitChunks) suffixNeeded(base int, start string) int {
	end := c.n - 1
	if from, err := strconv.ParseInt(start, 10, 64); err == nil && from < c.n {
		end += min(from, math.MaxInt64-end)
	}
	needed := 1
	for end /= int64(base); end > 0; end /= int64(base) {
		needed++
	}
	return needed
}

// splitInChunks runs -n over input: round robin as the lines come, the others once the size of
// what is ahead is known.
func splitInChunks(ctx context.Context, view ProcessView, input io.Reader, stdout io.Writer, spec splitSpec) error {
	out := &splitChunkOutput{view: view, names: newSplitNamer(spec), elide: spec.elide, stdout: stdout}
	if spec.chunks.mode == 'r' {
		return splitRoundRobin(ctx, input, out, *spec.chunks)
	}
	sized, size, done, err := splitSized(ctx, view, input)
	if err != nil {
		return err
	}
	return errors.Join(splitByBoundaries(ctx, sized, size, out, *spec.chunks), done())
}

// splitByBoundaries writes chunk after chunk, each ending at k*(size/N) + min(k, size%N), and
// for l/N at the end of the line that byte before it is in. For K/N it starts where chunk K
// does, or for l/N a byte before it, so the line that byte is in is chunk K-1's.
func splitByBoundaries(ctx context.Context, input *os.File, size int64, out *splitChunkOutput, c splitChunks) error {
	q, r := size/c.n, size%c.n
	position, first := int64(0), int64(1)
	if c.k > 1 && size > 0 {
		first = c.k
		if position = (c.k-1)*q + min(c.k-1, r); c.mode == 'l' {
			first, position = c.k-1, position-1
		}
		if _, err := input.Seek(position, io.SeekCurrent); err != nil {
			return err
		}
	}
	reader := bufio.NewReaderSize(io.LimitReader(input, size-position), 64<<10)
	for chunk := first; chunk <= c.n; chunk++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := chunk*q + min(chunk, r)
		writer := out.chunk(chunk, c.k)
		var written int64
		var err error
		switch {
		case chunk == c.n:
			written, err = io.Copy(writer, reader)
		case end <= position:
		case c.mode == 'l':
			written, err = copyThroughLine(writer, reader, end-1-position)
		default:
			written, err = io.CopyN(writer, reader, end-position)
		}
		position += written
		if errors.Is(err, io.EOF) {
			err = nil
		}
		if err = out.finish(err); err != nil || chunk == c.k {
			return err
		}
	}
	return nil
}

// copyThroughLine copies blind bytes, then up to and through the next newline.
func copyThroughLine(writer io.Writer, reader *bufio.Reader, blind int64) (int64, error) {
	written, err := io.CopyN(writer, reader, blind)
	for err == nil {
		var piece []byte
		piece, err = reader.ReadSlice('\n')
		n, writeErr := writer.Write(piece)
		written += int64(n)
		switch {
		case writeErr != nil:
			return written, writeErr
		case err == nil:
			return written, nil
		case errors.Is(err, bufio.ErrBufferFull):
			err = nil
		}
	}
	return written, err
}

// splitSized is input and how many bytes are ahead in it: a regular file's from where it stands,
// and anything else copied to a temporary file first, as GNU copies a pipe, removed with done.
func splitSized(ctx context.Context, view ProcessView, input io.Reader) (*os.File, int64, func() error, error) {
	if file, ok := operandFile(input); ok && isRegularFile(file) {
		info, err := file.Stat()
		if err != nil {
			return nil, 0, nil, err
		}
		offset, err := file.Seek(0, io.SeekCurrent)
		if err != nil {
			return nil, 0, nil, err
		}
		return file, max(info.Size()-offset, 0), func() error { return nil }, nil
	}
	directory, err := resolveHostPath(view, temporaryDirectory(ctx))
	if err != nil {
		directory = os.TempDir()
	}
	spill, err := os.CreateTemp(directory, "nemosh-split-*")
	if err != nil {
		return nil, 0, nil, err
	}
	done := func() error { return errors.Join(spill.Close(), os.Remove(spill.Name())) }
	size, err := io.Copy(spill, input)
	if err == nil {
		_, err = spill.Seek(0, io.SeekStart)
	}
	if err != nil {
		return nil, 0, nil, errors.Join(err, done())
	}
	return spill, size, done, nil
}
