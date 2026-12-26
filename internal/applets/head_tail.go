package applets

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
)

// head's output is buffered, and flushed when its input runs dry or it says something; see
// filter_output.go. It wrote each line as it came.
func newHeadApplet() Applet {
	return simpleApplet{name: "head", runContext: func(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
		output := newFilterOutput(stdout)
		copyHead := func(out io.Writer, input io.Reader, spec countSpec) error {
			return copyHeadOf(out, output.input(input), spec)
		}
		err := runHeadTail(ctx, "head", args, stdin, output, flushedFirst{stderr, output}, copyHead)
		if flushErr := output.Flush(); err == nil {
			err = flushErr
		}
		return err
	}}
}

// flushedFirst is stderr with a filter's output flushed before each write to it, so the two
// keep their order.
type flushedFirst struct {
	io.Writer
	output filterOutput
}

func (w flushedFirst) Write(p []byte) (int, error) {
	_ = w.output.Flush()
	return w.Writer.Write(p)
}

// runHeadTail is head's run once its count is parsed: stdin when there are no operands, and
// otherwise each file in turn under a header when there is more than one to tell apart. tail
// shares its options and its header rule, and opens its FILEs as busybox's tail_main does,
// all of them first; see tail.go.
func runHeadTail(ctx context.Context, applet string, args []string, stdin io.Reader, stdout, stderr io.Writer, copy func(io.Writer, io.Reader, countSpec) error) error {
	spec, headers, paths, err := headTailArgs(applet, args, 10, true, false, nil)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		// Under -v stdin is headed as `-` is, "standard input", as busybox's head and GNU's
		// head it. It was not: stdin has no name, this said, and named `-` all the same.
		if headers == headersAlways {
			if _, err := io.WriteString(stdout, headTailHeader("-", true)); err != nil {
				return err
			}
		}
		return copy(stdout, stdin, spec)
	}
	view := ProcessViewFromContext(ctx)
	headed := wantsHeader(headers, len(paths))
	failed := false
	for index, path := range paths {
		file, err := OpenProcessOperand(ctx, view, path, stdin)
		if err != nil {
			// An unreadable operand does not stop the rest. busybox reports it
			// and carries on to the next file, leaving status 1 behind -- so
			// `head -n1 a.txt nosuch b.txt` still prints b.txt, where returning
			// here silently dropped it.
			fmt.Fprintf(stderr, "%s: %v\n", applet, operandFailure(path, err))
			failed = true
			continue
		}
		// The header comes *after* the open, so a file that could not be read
		// does not get one. It did, which put `==> nosuch <==` above the error
		// saying the file was not there.
		//
		// The blank separator still keys off the operand index rather than off
		// how many files succeeded, which is what busybox does: with the first of
		// two operands unreadable, the second still opens with a blank line.
		if headed {
			if _, err := io.WriteString(stdout, headTailHeader(path, index == 0)); err != nil {
				return err
			}
		}
		copyErr := copy(stdout, file, spec)
		closeErr := file.Close()
		if err := errors.Join(copyErr, closeErr); err != nil {
			return err
		}
	}
	if failed {
		return ExitStatus(1)
	}
	return nil
}

// copyHeadOf takes the first count lines, or bytes under -c.
//
// Bytes are copied rather than scanned, so `head -c 512` on a binary yields the
// first 512 bytes of it and not the first 512 bytes of something a line scanner
// thought it saw.
func copyHeadOf(stdout io.Writer, input io.Reader, spec countSpec) error {
	if spec.zero {
		spec.zero = false
		return copyHeadOf(zeroLinesWriter{stdout}, zeroLinesReader{input}, spec)
	}
	// `head -n -2` is everything but the last two, which cannot be answered without
	// reading to the end first. See head_tail_offset.go.
	if spec.allButLast {
		if spec.bytes {
			return copyAllButLastBytes(stdout, input, spec.count)
		}
		return copyAllButLastLines(stdout, input, spec.count)
	}
	if !spec.bytes {
		return copyHead(stdout, input, spec.count)
	}
	_, err := io.CopyN(stdout, input, spec.count)
	if errors.Is(err, io.EOF) {
		// Fewer bytes than asked for is not a failure: it is a short file.
		return nil
	}
	return err
}

// copyHead writes the first count lines, each with the ending it arrived with.
//
// Fprintln here wrote a newline whatever the input had, so `head` added one to a
// file whose last line lacked it and turned every CRLF into LF. Both were measured
// against busybox and GNU, which preserve both; the second matters more on this
// platform, because `head build.log > first.txt` changing the line endings of the
// copy is a Windows-first shell corrupting the common case.
//
// scanLineWithEnding is eachLine's splitter, reused rather than reinvented -- head
// cannot use eachLine itself because it stops after count lines and eachLine reads
// to the end.
func copyHead(stdout io.Writer, input io.Reader, count int64) error {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 0, 64*1024), maxTextLine)
	scanner.Split(scanLineWithEnding)
	for i := int64(0); i < count && scanner.Scan(); i++ {
		if _, err := io.WriteString(stdout, scanner.Text()); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func newTailApplet() Applet {
	return simpleApplet{name: "tail", runContext: func(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
		follow := tailFollow{period: 1}
		spec, headers, paths, err := headTailArgs("tail", args, 10, true, optionsPermute(ProcessViewFromContext(ctx)), &follow)
		if err != nil {
			return err
		}
		// GNU's words for what does nothing without -f.
		if !follow.follow && follow.pid != 0 {
			fmt.Fprintln(stderr, "tail: warning: PID ignored; --pid=PID is useful only when following")
		}
		if !follow.follow && follow.retry {
			fmt.Fprintln(stderr, "tail: warning: --retry ignored; --retry is useful only when following")
			follow.retry = false
		}
		return runTail(ctx, spec, headers, follow, paths, stdin, stdout, stderr)
	}}
}

// copyTailOf is the last `count` lines, or the last `count` bytes for -c.
//
//	$ printf '0123456789' | tail -c 3   ->  789
//
// No newline is added: -c deals in bytes, and inventing one would change the
// length of what was asked for.
func copyTailOf(stdout io.Writer, input io.Reader, spec countSpec) error {
	if spec.zero {
		spec.zero = false
		return copyTailOf(zeroLinesWriter{stdout}, zeroLinesReader{input}, spec)
	}
	// `tail -n +10` starts at line 10 rather than ending there. This is the case the sign
	// was being dropped on; see head_tail_offset.go.
	if !spec.fromStart {
		// A regular file is read back from its end; see tail_seek.go.
		if file := seekableTail(input); file != nil {
			if done, err := tailFromEnd(stdout, file, spec); done {
				return err
			}
		}
	}
	if spec.fromStart {
		if spec.bytes {
			return copyBytesFromStart(stdout, input, spec.count)
		}
		return copyLinesFromStart(stdout, input, spec.count)
	}
	if !spec.bytes {
		return copyTail(stdout, input, spec.count)
	}
	data, err := io.ReadAll(input)
	if err != nil {
		return err
	}
	if int64(len(data)) > spec.count {
		data = data[int64(len(data))-spec.count:]
	}
	_, err = stdout.Write(data)
	return err
}

// copyTail writes the last count lines, each with the ending it arrived with. See
// copyHead for why the ending is kept rather than replaced.
func copyTail(stdout io.Writer, input io.Reader, count int64) error {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 0, 64*1024), maxTextLine)
	scanner.Split(scanLineWithEnding)
	// The tokens keep their endings, so this holds whole lines rather than lines
	// plus an assumption about how they ended. They grow as lines arrive, and are not made
	// count long first: `tail -n 1000000000000` of a pipe asked for 16 TB before reading a
	// line, and the shell died of it.
	var lines []string
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
		if int64(len(lines)) > count {
			lines = lines[1:]
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	for _, line := range lines {
		if _, err := io.WriteString(stdout, line); err != nil {
			return err
		}
	}
	return nil
}
