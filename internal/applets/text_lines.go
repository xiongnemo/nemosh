package applets

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
)

// Line-oriented filters a clean Windows machine does not have.
//
// Measured against GNU coreutils rather than busybox, because busybox's own
// versions are the small ones and the behaviour people rely on is GNU's. The
// reference used throughout is the coreutils build installed on the machine this
// was written on; each applet's comment records what was observed.

// tac reverses the order of lines.
//
// The trailing-newline case is the one worth getting right, and it is not
// obvious. GNU, measured:
//
//	$ printf 'a\nb' | tac | od -c
//	0000000   b   a  \n
//
// The final line had no newline, and after reversal it comes first -- still
// without one. So `tac` does not add a separator that was not there; it moves the
// lines and leaves the newlines where they attach. Adding one would change the
// byte count of a round trip through tac twice.
func newTacApplet() Applet {
	return simpleApplet{name: "tac", runContext: func(ctx context.Context, args []string, stdin io.Reader, stdout, _ io.Writer) error {
		_, paths, err := parseAppletOptions(ctx, args, "", "")
		if err != nil {
			return err
		}
		out := newFilterOutput(stdout)
		return eachTextFile(ctx, paths, stdin, func(reader io.Reader) error {
			// Read into one block and written from its end, each line with the newline it had, so
			// that the last, which may have none, is the first written and has none.
			text, err := readWhole(reader)
			for end := len(text); end > 0; {
				start := bytes.LastIndexByte(text[:end-1], '\n') + 1
				if _, writeErr := out.Write(text[start:end]); writeErr != nil {
					return writeErr
				}
				end = start
			}
			return errors.Join(err, out.Flush())
		})
	}}
}

// rev reverses the characters of each line.
//
// By rune, not by byte. util-linux's rev is byte-oriented in the C locale and
// would cut a multi-byte character in half; reversing runes is what anyone means
// and what leaves the output valid UTF-8.
func newRevApplet() Applet {
	return simpleApplet{name: "rev", runContext: func(ctx context.Context, args []string, stdin io.Reader, stdout, _ io.Writer) error {
		_, paths, err := parseAppletOptions(ctx, args, "", "")
		if err != nil {
			return err
		}
		var reversed []byte
		return eachFilteredFile(ctx, paths, stdin, stdout, func(reader io.Reader, out filterOutput) error {
			return eachPassingLine(reader, func(line string, ending string) error {
				// By character for UTF-8 and by byte for anything else, because
				// rewriting bytes it cannot read is how this destroyed a GBK file.
				// See text_encoding.go.
				reversed = append(appendReversed(reversed[:0], line), ending...)
				_, err := out.Write(reversed)
				return err
			})
		})
	}}
}

// eachLine calls back once per line with the line and the ending that followed
// it, so a file round-trips unchanged.
//
// That promise is the whole point of handing the ending out separately, and for a
// long time it was not kept. The scanner used bufio.ScanLines, which throws the
// terminator away, so this reported `"\n"` for every line -- including a final
// line that had none, and including a CRLF line whose `\r` ScanLines had already
// eaten. The old comment here said the final line's ending "is not knowable from
// Scanner", and that was the mistake: it is knowable, by keeping the terminator in
// the token, which is what scanLineWithEnding does.
//
// Both halves were measured wrong against busybox *and* GNU on a three-byte file
// with no final newline and on a CRLF file:
//
//	rev head tail fold expand unexpand  --  added a newline, and turned CRLF into LF
//
// The second half matters more on this platform than the first. A Windows-first
// shell that rewrites every CRLF file it filters is corrupting the common case:
// `head build.log > first.txt` should not change the line endings of the copy.
//
// `line` is unchanged by the fix, only `ending` -- for CRLF the line was already
// `\r`-free, and for an unterminated final line it was already the bare text. So
// the callers that discard the ending (nl, shuf, tsort, strings, join, diff) are
// untouched, and they were the ones already agreeing with busybox.
func eachLine(reader io.Reader, handle func(line, ending string) error) error {
	return eachPassingLine(reader, func(line, ending string) error { return handle(strings.Clone(line), ending) })
}

// eachPassingLine is eachLine for one that is done with a line when it returns: the line is a view of
// the bytes that were read, which the next line may be read over.
func eachPassingLine(reader io.Reader, handle func(line, ending string) error) error {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 64*1024), maxTextLine)
	scanner.Split(scanLineWithEnding)
	for scanner.Scan() {
		line, ending := splitLineEnding(viewOf(scanner.Bytes()))
		if err := handle(line, ending); err != nil {
			return err
		}
	}
	return scanner.Err()
}

// scanLineWithEnding is bufio.ScanLines except that the token keeps its
// terminator. Keeping it is the only way the *last* line's ending is knowable,
// because at end of input there is nothing left to ask.
func scanLineWithEnding(data []byte, atEOF bool) (int, []byte, error) {
	if index := bytes.IndexByte(data, '\n'); index >= 0 {
		return index + 1, data[:index+1], nil
	}
	if atEOF && len(data) > 0 {
		// The final line, unterminated. Handing it back with no ending is what
		// lets a caller reproduce the file exactly.
		return len(data), data, nil
	}
	return 0, nil, nil
}

// splitLineEnding separates a line from the terminator scanLineWithEnding kept.
//
// A lone `\r` is *not* an ending: classic Mac OS used one and nothing has for
// twenty years, while a bare `\r` inside a line is a real character -- a progress
// bar written into a log, for instance -- and eating it would lose data.
func splitLineEnding(token string) (line, ending string) {
	switch {
	case strings.HasSuffix(token, "\r\n"):
		return token[:len(token)-2], "\r\n"
	case strings.HasSuffix(token, "\n"):
		return token[:len(token)-1], "\n"
	default:
		return token, ""
	}
}

// maxTextLine is generous rather than unlimited: a line longer than this is more
// likely a binary file being read as text than a line somebody wrote.
const maxTextLine = 4 * 1024 * 1024

// eachTextInput runs body over stdin when there are no operands, and over each
// named file otherwise -- the shape every filter here shares, and the shape the
// existing ones spell out one at a time.
//
// The operand is opened through the process view rather than with os.Open,
// because the shell's path spelling is not the host's; that seam is crossed in
// exactly one place per applet and this is it.
//
// One that cannot be opened ends it, named as busybox's fopen_or_warn names it, `xxd: FILE: No
// such file or directory`; it said `cannot open 'FILE'`, which is eachTextInputQuoted's.
func eachTextInput(ctx context.Context, paths []string, stdin io.Reader, body func(io.Reader) error) error {
	return eachTextInputNaming(ctx, paths, stdin, body, operandFailure)
}

// eachTextInputQuoted is eachTextInput for the applets whose FILE busybox opens with xfopen,
// which names one it cannot `cannot open 'FILE'`: iconv, tsort and uuencode.
func eachTextInputQuoted(ctx context.Context, paths []string, stdin io.Reader, body func(io.Reader) error) error {
	return eachTextInputNaming(ctx, paths, stdin, body, cannotOpen)
}

func eachTextInputNaming(ctx context.Context, paths []string, stdin io.Reader, body func(io.Reader) error, name func(string, error) error) error {
	if len(paths) == 0 {
		return body(stdin)
	}
	view := ProcessViewFromContext(ctx)
	for _, path := range paths {
		file, err := OpenProcessOperand(ctx, view, path, stdin)
		if err != nil {
			return name(path, err)
		}
		bodyErr := body(file)
		closeErr := file.Close()
		if err := errors.Join(bodyErr, closeErr); err != nil {
			return err
		}
	}
	return nil
}

// eachTextFile is eachTextInput for the filters that read any number of files, as busybox's
// tac, rev, nl, fold, expand, unexpand and strings do. Of several operands, one that cannot
// be opened is named and the rest read; see operand_reporter.go. A single one is still the
// error the applet returns. The applets that read one input, xxd and base64 among them, stop at
// it as busybox's do.
//
// One is named as busybox's fopen_or_warn names it, `tac: FILE: No such file or directory`. It
// said `cannot open 'FILE'`, which is how an applet that gives up at one words it.
func eachTextFile(ctx context.Context, paths []string, stdin io.Reader, body func(io.Reader) error) error {
	return eachNamedTextFile(ctx, paths, stdin, func(_ string, reader io.Reader) error { return body(reader) })
}

// eachFilteredFile is eachTextFile for a filter, whose output is buffered: it goes out before each read
// that might wait, and before the next FILE, which may be one to say something about; see
// filter_output.go. tac, rev, nl, fold and expand wrote each line as they made it, a system call or
// two for every one.
func eachFilteredFile(ctx context.Context, paths []string, stdin io.Reader, stdout io.Writer, body func(io.Reader, filterOutput) error) error {
	out := newFilterOutput(stdout)
	return eachTextFile(ctx, paths, stdin, func(reader io.Reader) error {
		return errors.Join(body(out.input(reader), out), out.Flush())
	})
}

// eachNamedTextFile is eachTextFile telling body which FILE it reads, standard input by
// busybox's name for it, `{standard input}`, as `strings -f` says it.
func eachNamedTextFile(ctx context.Context, paths []string, stdin io.Reader, body func(string, io.Reader) error) error {
	if len(paths) == 0 {
		return body("{standard input}", stdin)
	}
	view := ProcessViewFromContext(ctx)
	opened := true
	for _, path := range paths {
		file, err := OpenProcessOperand(ctx, view, path, stdin)
		if err != nil {
			failure := operandFailure(path, err)
			if len(paths) == 1 || !reportOperand(ctx, failure) {
				return failure
			}
			opened = false
			continue
		}
		bodyErr := body(path, file)
		closeErr := file.Close()
		if err := errors.Join(bodyErr, closeErr); err != nil {
			return err
		}
	}
	if !opened {
		return ExitStatus(1)
	}
	return nil
}
