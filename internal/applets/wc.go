package applets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

func newWcApplet() Applet {
	return simpleApplet{name: "wc", runContext: func(ctx context.Context, args []string, stdin io.Reader, stdout, _ io.Writer) error {
		flags, paths, err := wcArgs(ctx, args, stdin)
		if err != nil {
			return err
		}
		flags.manyFiles = len(paths) > 1 && flags.total != "only"
		count := countBytes
		if !flags.words && !flags.chars && !flags.longest {
			count = countLinesAndBytes
		}
		if len(paths) == 0 && !flags.fromList {
			counts, err := count(stdin)
			if err != nil {
				return err
			}
			if flags.total != "only" {
				err = printWcCounts(stdout, flags, counts, "")
			}
			if flags.total == "always" || flags.total == "only" {
				err = errors.Join(err, printWcCounts(stdout, flags, counts, flags.totalName()))
			}
			return err
		}
		view := ProcessViewFromContext(ctx)
		// More than one operand ends with a total, which both references print and this
		// did not: `wc a b` stopped after the second line, so a script adding up a
		// directory of files got no answer and no indication that it was missing.
		var total wcCounts
		opened := true
		for _, path := range paths {
			file, err := OpenProcessOperand(ctx, view, path, stdin)
			if err != nil {
				// Of several operands, one that cannot be opened is named and the rest counted, the
				// total too; see operand_reporter.go.
				if len(paths) == 1 || !reportOperand(ctx, operandFailure(path, err)) {
					return operandFailure(path, err)
				}
				opened = false
				continue
			}
			counts, countErr := count(file)
			closeErr := file.Close()
			if err := errors.Join(countErr, closeErr); err != nil {
				return err
			}
			total = total.add(counts)
			if flags.total == "only" {
				continue
			}
			if err := printWcCounts(stdout, flags, counts, path); err != nil {
				return err
			}
		}
		if len(paths) > 1 && flags.total != "never" || flags.total == "always" || flags.total == "only" {
			if err := printWcCounts(stdout, flags, total, flags.totalName()); err != nil {
				return err
			}
		}
		if !opened {
			return ExitStatus(1)
		}
		return nil
	}}
}

type wcFlags struct {
	lines bool
	words bool
	bytes bool
	// chars is -m, and it is not the same as -c. Measured on a two-line input
	// holding one accented letter: 19 bytes, 18 characters.
	//
	// GNU said 19 for both at first, which is a locale artifact rather than a
	// disagreement -- with no locale set a character *is* a byte. Under
	// LC_ALL=C.UTF-8 it says 18, and 18 is what this counts, because runes are
	// what everything else here measures in: the line editor's widths, `rev`,
	// `expr length`.
	chars bool
	// longest is -L, the width of the longest line, and width means *cells*: GNU
	// documents it as "the maximum display width" and 中文测试 is four characters
	// drawn in eight columns. This counted characters and answered 4, which is
	// neither reference's answer -- busybox says 3, having its own trouble with
	// multibyte input. The newline does not count.
	longest bool
	// total is GNU's --total=WHEN, empty for auto: whether the total is printed, or it alone.
	total string
	// fromList is that the operands are --files0-from's, which may name none.
	fromList bool
	// manyFiles is more than one operand, which pads even a single count; see printWcCounts.
	manyFiles bool
}

// GNU's options that no letter spells.
const (
	wcTotal     = "\x01"
	wcFilesFrom = "\x02"
)

// totalName is what the total's row is named: nothing when it is the only one.
func (f wcFlags) totalName() string {
	if f.total == "only" {
		return ""
	}
	return "total"
}

// wcCounts is 64 bits on every build: a file of 3 GB is an ordinary thing to count, and an int is
// 32 bits on windows/386, where `wc -c` of one printed a negative number.
type wcCounts struct {
	lines   int64
	words   int64
	bytes   int64
	chars   int64
	longest int64
}

// wcColumnWidth is busybox-w32's field width for an aligned count.
const wcColumnWidth = 9

// add accumulates one file's counts into a running total. `-L` is the exception and it is
// busybox's: the longest line of several files is the longest of them, not their sum.
func (c wcCounts) add(other wcCounts) wcCounts {
	c.lines += other.lines
	c.words += other.words
	c.bytes += other.bytes
	c.chars += other.chars
	c.longest = max(c.longest, other.longest)
	return c
}

// An unknown letter used to be dropped on the floor after clearing the
// defaults, so `wc -z FILE` selected no counts at all and still exited 0 --
// printing a line with nothing on it but the filename.
func wcArgs(ctx context.Context, args []string, stdin io.Reader) (wcFlags, []string, error) {
	options, paths, err := parseAppletLongOptions(ctx, args, longNames("wc")+" total="+wcTotal+" files0-from="+wcFilesFrom, "lwcmL", wcTotal+wcFilesFrom)
	if err != nil {
		return wcFlags{}, nil, err
	}
	selected := wcFlags{
		lines:   options.has('l'),
		words:   options.has('w'),
		bytes:   options.has('c'),
		chars:   options.has('m'),
		longest: options.has('L'),
	}
	if !selected.lines && !selected.words && !selected.bytes && !selected.chars && !selected.longest {
		// The default three, and not the two that were added: GNU's default is
		// lines, words and bytes, and adding -m to it would change every existing
		// script's output.
		selected.lines, selected.words, selected.bytes = true, true, true
	}
	selected.total = options.value(wcTotal[0])
	switch selected.total {
	case "", "auto", "always", "only", "never":
	default:
		return wcFlags{}, nil, fmt.Errorf("invalid argument '%s' for '--total'", selected.total)
	}
	if options.has(wcFilesFrom[0]) {
		if len(paths) > 0 {
			return wcFlags{}, nil, fmt.Errorf("extra operand '%s': file operands cannot be combined with --files0-from", paths[0])
		}
		if paths, err = filesFromZero(ctx, options.value(wcFilesFrom[0]), stdin); err != nil {
			return wcFlags{}, nil, err
		}
		selected.fromList = true
	}
	return selected, paths, nil
}

// filesFromZero is the names in a file or in standard input, each ended by a NUL, as `find -print0`
// writes them.
func filesFromZero(ctx context.Context, path string, stdin io.Reader) ([]string, error) {
	var names []string
	err := eachTextInput(ctx, []string{path}, stdin, func(reader io.Reader) error {
		data, err := io.ReadAll(reader)
		if len(data) > 0 {
			names = strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00")
		}
		return err
	})
	return names, err
}

func printWcCounts(stdout io.Writer, flags wcFlags, counts wcCounts, path string) error {
	values := make([]int64, 0, 3)
	if flags.lines {
		values = append(values, counts.lines)
	}
	if flags.words {
		values = append(values, counts.words)
	}
	if flags.chars {
		values = append(values, counts.chars)
	}
	if flags.bytes {
		values = append(values, counts.bytes)
	}
	if flags.longest {
		values = append(values, counts.longest)
	}
	// Padded unless there is one count for at most one file, which is the rule busybox-w32
	// applies (coreutils/wc.c:134): `wc -l f` prints `0 f`, and `wc f` and `wc -l f g` align.
	// The second had its counts unpadded. Measured, because the references disagree on the
	// width -- busybox pads to nine and GNU to seven -- and the primary reference settles it.
	width := 0
	if len(values) > 1 || flags.manyFiles {
		width = wcColumnWidth
	}
	for i, value := range values {
		if i > 0 {
			if _, err := fmt.Fprint(stdout, " "); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintf(stdout, "%*d", width, value); err != nil {
			return err
		}
	}
	if path != "" {
		if _, err := fmt.Fprintf(stdout, " %s", path); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintln(stdout)
	return err
}
