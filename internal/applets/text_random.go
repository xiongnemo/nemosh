package applets

import (
	"bufio"
	"context"
	"encoding/base32"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
)

// base32 and shuf. Split from text_columns.go for the size ceiling; base32 is
// base64's sibling and shuf is the only applet here whose output is deliberately
// not reproducible.

// newBase32Applet is base64's sibling, wrapping at 76 columns the same way.
func newBase32Applet() Applet {
	return simpleApplet{name: "base32", runContext: func(ctx context.Context, args []string, stdin io.Reader, stdout, _ io.Writer) error {
		options, paths, err := parseAppletLongOptions(ctx, args, longNames("base32"), "di", "w")
		if err != nil {
			return err
		}
		width := base64Wrap
		if options.has('w') {
			parsed, err := strconv.Atoi(options.value('w'))
			if err != nil || parsed < 0 {
				return fmt.Errorf("invalid wrap size: %s", options.value('w'))
			}
			width = parsed
		}
		return eachTextInput(ctx, paths, stdin, func(reader io.Reader) error {
			if options.has('d') {
				return decodeBase32(reader, stdout, options.has('i'))
			}
			return encodeBase32(reader, stdout, width)
		})
	}}
}

// encodeBase32 streams, wrapping at width as base64 wraps; see encode_stream.go.
func encodeBase32(reader io.Reader, stdout io.Writer, width int) error {
	return encodeStream(reader, stdout, width, func(out io.Writer) io.WriteCloser {
		return base32.NewEncoder(base32.StdEncoding, out)
	})
}

// decodeBase32 pads a run that is short of a block, rather than refusing it: padding is optional
// in the wild -- the same leniency base64 -i offers.
func decodeBase32(reader io.Reader, stdout io.Writer, ignoreGarbage bool) error {
	text := &encodedText{reader: reader, padTo: 8}
	if ignoreGarbage {
		text.keep = func(character byte) bool { return isBase32Rune(rune(character)) }
	}
	return decodeStream(stdout, text, base32.NewDecoder(base32.StdEncoding, text))
}

func isBase32Rune(character rune) bool {
	return (character >= 'A' && character <= 'Z') || (character >= '2' && character <= '7') || character == '='
}

// newShufApplet permutes lines. -n takes at most that many, -e treats the
// operands as the input, -i generates a range, -z uses NUL terminators, and -o
// writes to a FILE, opened once the input is read, so it may be the input, as
// busybox opens it.
//
// The order is genuinely random, so the tests assert the *set* and the count
// rather than a sequence -- a test that pinned an order would either be wrong or
// would prove the shuffle does not shuffle.
func newShufApplet() Applet {
	return simpleApplet{name: "shuf", runContext: func(ctx context.Context, args []string, stdin io.Reader, stdout, _ io.Writer) error {
		options, operands, err := parseAppletLongOptions(ctx, args, longNames("shuf"), "ezr", "nio")
		if err != nil {
			return err
		}
		lines, err := shufInput(ctx, options, operands, stdin)
		if err != nil {
			return err
		}
		count := -1
		if options.has('n') {
			if count, err = strconv.Atoi(options.value('n')); err != nil || count < 0 {
				return fmt.Errorf("invalid number '%s'", options.value('n'))
			}
		}
		terminator := lineEnd(options.has('z'))
		write := writeShuffled
		if options.has('r') {
			if len(lines) == 0 && count != 0 {
				return fmt.Errorf("no lines to repeat")
			}
			write = func(out io.Writer, lines []string, terminator string) error {
				return writeRepeated(ctx, out, lines, terminator, count)
			}
		} else {
			rand.Shuffle(len(lines), func(i, j int) { lines[i], lines[j] = lines[j], lines[i] })
			if count >= 0 {
				lines = lines[:min(count, len(lines))]
			}
		}
		if !options.has('o') {
			return write(stdout, lines, terminator)
		}
		view := ProcessViewFromContext(ctx)
		file, err := openProcessOutput(view, options.value('o'), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, createMode(view, 0o666))
		if err != nil {
			return cannotOpen(options.value('o'), err)
		}
		err = write(file, lines, terminator)
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
		return err
	}}
}

func writeShuffled(out io.Writer, lines []string, terminator string) error {
	for _, line := range lines {
		if _, err := io.WriteString(out, line+terminator); err != nil {
			return err
		}
	}
	return nil
}

// writeRepeated is GNU's -r: a line picked at random count times, or with no -n until no one reads.
func writeRepeated(ctx context.Context, out io.Writer, lines []string, terminator string, count int) error {
	buffered := bufio.NewWriter(out)
	for written := 0; count < 0 || written < count; written++ {
		if written%1024 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		if _, err := buffered.WriteString(lines[rand.IntN(len(lines))] + terminator); err != nil {
			return err
		}
	}
	return buffered.Flush()
}

func shufInput(ctx context.Context, options appletOptions, operands []string, stdin io.Reader) ([]string, error) {
	if options.has('e') {
		return operands, nil
	}
	if options.has('i') {
		low, high, found := strings.Cut(options.value('i'), "-")
		first, firstErr := strconv.Atoi(low)
		last, lastErr := strconv.Atoi(high)
		if !found || firstErr != nil || lastErr != nil || last < first {
			return nil, fmt.Errorf("invalid range '%s'", options.value('i'))
		}
		lines := make([]string, 0, last-first+1)
		for value := first; value <= last; value++ {
			lines = append(lines, strconv.Itoa(value))
		}
		return lines, nil
	}
	var lines []string
	err := eachTextInput(ctx, operands, stdin, func(reader io.Reader) error {
		return eachLine(reader, func(line, _ string) error {
			lines = append(lines, line)
			return nil
		})
	})
	return lines, err
}
