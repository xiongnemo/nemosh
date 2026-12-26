package applets

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// paste, which takes several inputs at once, as comm and cmp do.
//
// Measured against GNU coreutils, which is what these names mean to anyone who
// types them.

// paste joins lines from several files side by side.
//
//	$ paste p1 p2      1\ta
//	$ paste -d, p1 p2  1,a
//	$ paste -s p1      1\t2
//
// `-s` is the different one: instead of reading the files in parallel it puts
// each file's lines on one line of its own.
func newPasteApplet() Applet {
	return simpleApplet{name: "paste", runContext: func(ctx context.Context, args []string, stdin io.Reader, stdout, _ io.Writer) error {
		options, paths, err := parseAppletLongOptions(ctx, args, longNames("paste"), "sz", "d")
		if err != nil {
			return err
		}
		delimiters := []rune{'\t'}
		if options.has('d') {
			if options.value('d') == "" {
				return fmt.Errorf("delimiter list cannot be empty")
			}
			delimiters = pasteDelimiters(options.value('d'))
		}
		if len(paths) == 0 {
			paths = []string{"-"}
		}
		out := bufio.NewWriterSize(stdout, 32<<10)
		sources, err := openPasteSources(ctx, ProcessViewFromContext(ctx), paths, stdin, out)
		defer func() {
			for _, source := range sources {
				source.close()
			}
		}()
		if err != nil {
			return err
		}
		end := lineEnd(options.has('z'))
		for _, source := range sources {
			source.zeroTerminated(options.has('z'))
		}
		if options.has('s') {
			err = pasteSerially(out, sources, delimiters, end)
		} else {
			err = pasteInParallel(out, sources, delimiters, end)
		}
		if err != nil {
			return err
		}
		errs := []error{out.Flush()}
		for _, source := range sources {
			errs = append(errs, source.scanner.Err())
		}
		return errors.Join(errs...)
	}}
}

// openPasteSources opens each operand's lines, in order.
//
// Every `-` is the one standard input, read a line to a column in turn, as busybox and POSIX
// read it: `seq 5 | paste - -` is 1 2, 3 4 and 5. The first `-` took the whole input, so each line
// came out alone. -s reads each operand to its end, and so a second `-` finds nothing left there
// too. One source of standard input serves every `-`, which is both.
func openPasteSources(ctx context.Context, view ProcessView, paths []string, stdin io.Reader, out *bufio.Writer) ([]*operandLines, error) {
	sources := make([]*operandLines, 0, len(paths))
	var shared *operandLines
	for _, path := range paths {
		if path == "-" && shared != nil {
			sources = append(sources, shared)
			continue
		}
		source, err := openOperandLines(ctx, view, path, stdin, out)
		if err != nil {
			return sources, err
		}
		if path == "-" {
			shared = source
		}
		sources = append(sources, source)
	}
	return sources, nil
}

// pasteInParallel writes a line of every source a row, until none has one.
func pasteInParallel(out io.Writer, sources []*operandLines, delimiters []rune, end string) error {
	fields := make([]string, len(sources))
	for {
		any := false
		for index, source := range sources {
			line, ok := source.next()
			fields[index], any = line, any || ok
		}
		if !any {
			return nil
		}
		if _, err := io.WriteString(out, joinWithDelimiters(fields, delimiters)+end); err != nil {
			return err
		}
	}
}

// pasteSerially writes each source's lines as one, between the delimiters in turn. One with no
// lines writes none, as busybox's paste_files_separate writes none, where this wrote an empty one.
func pasteSerially(out io.Writer, sources []*operandLines, delimiters []rune, end string) error {
	for _, source := range sources {
		line, ok := source.next()
		if !ok {
			continue
		}
		var err error
		for gap := 0; ok && err == nil; gap++ {
			if gap > 0 {
				if delimiter := delimiters[(gap-1)%len(delimiters)]; delimiter != 0 {
					_, err = io.WriteString(out, string(delimiter))
				}
			}
			if err == nil {
				_, err = io.WriteString(out, line)
			}
			line, ok = source.next()
		}
		if err == nil {
			_, err = io.WriteString(out, end)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// pasteDelimiters is -d's list, its escapes read as busybox's
// strcpy_and_process_escape_sequences reads them: \t \n \\ and the rest of C's, and \0 a
// delimiter that is nothing. It was taken as written, so `-d '\t,'` put a backslash and a t
// between the columns.
func pasteDelimiters(list string) []rune {
	var delimiters []rune
	for at := 0; at < len(list); {
		if list[at] == '\\' {
			character, used := dumpEscape(list[at+1:])
			delimiters = append(delimiters, rune(character))
			at += 1 + used
			continue
		}
		character, size := utf8.DecodeRuneInString(list[at:])
		delimiters = append(delimiters, character)
		at += size
	}
	return delimiters
}

// joinWithDelimiters cycles through the delimiter list, which is what -d takes:
// `-d,;` alternates comma and semicolon between columns.
func joinWithDelimiters(fields []string, delimiters []rune) string {
	var joined strings.Builder
	for index, field := range fields {
		if index > 0 {
			if delimiter := delimiters[(index-1)%len(delimiters)]; delimiter != 0 {
				joined.WriteRune(delimiter)
			}
		}
		joined.WriteString(field)
	}
	return joined.String()
}
