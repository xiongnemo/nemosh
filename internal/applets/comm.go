package applets

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

// comm's long options that no letter spells.
const (
	commDelimiter = "\x01"
	commTotal     = "\x02"
	commCheck     = "\x03"
	commNoCheck   = "\x04"
)

// comm reads two sorted files and prints three columns: lines only in the first,
// lines only in the second, lines in both.
//
// Measured, with s1 = a,b,c and s2 = b,c,d:
//
//	a
//	\t\tb
//	\t\tc
//	\td
//
// The indentation is how the column is identified, so suppressing a column with
// -1, -2 or -3 also removes one level from the ones after it.
//
// GNU's -z, --output-delimiter=STR, --total and --check-order are taken, which busybox's lacks.
// Without --check-order a line out of order is not looked for, as busybox looks for none.
func newCommApplet() Applet {
	return simpleApplet{name: "comm", runContext: func(ctx context.Context, args []string, stdin io.Reader, stdout, _ io.Writer) error {
		options, paths, err := parseAppletLongOptions(ctx, args, longNames("comm")+" output-delimiter="+commDelimiter+
			" total="+commTotal+" check-order="+commCheck+" nocheck-order="+commNoCheck, "123z"+commTotal+commCheck+commNoCheck, commDelimiter)
		if err != nil {
			return err
		}
		if len(paths) != 2 {
			return fmt.Errorf("expected two operands, got %d", len(paths))
		}
		view := ProcessViewFromContext(ctx)
		out := bufio.NewWriterSize(stdout, 32<<10)
		left, err := openOperandLines(ctx, view, paths[0], stdin, out)
		if err != nil {
			return err
		}
		defer left.close()
		// `comm - -`: the first takes all of standard input, and the second finds it ended.
		rightStdin := stdin
		if paths[0] == "-" && paths[1] == "-" {
			rightStdin = strings.NewReader("")
		}
		right, err := openOperandLines(ctx, view, paths[1], rightStdin, out)
		if err != nil {
			return err
		}
		defer right.close()
		zero := options.has('z')
		columns := commColumns{out: out, left: left.zeroTerminated(zero), right: right.zeroTerminated(zero),
			show:      [3]bool{!options.has('1'), !options.has('2'), !options.has('3')},
			delimiter: "\t", end: lineEnd(zero), checks: options.last(commCheck+commNoCheck) == commCheck[0]}
		if options.has(commDelimiter[0]) {
			// An empty one is a NUL, as GNU's has it.
			if columns.delimiter = options.value(commDelimiter[0]); columns.delimiter == "" {
				columns.delimiter = "\x00"
			}
		}
		if err := columns.write(); err != nil {
			return errors.Join(out.Flush(), err)
		}
		if options.has(commTotal[0]) {
			fmt.Fprint(out, columns.counts[0], columns.delimiter, columns.counts[1], columns.delimiter, columns.counts[2],
				columns.delimiter, "total", columns.end)
		}
		return errors.Join(out.Flush(), left.scanner.Err(), right.scanner.Err())
	}}
}

type commColumns struct {
	out         io.Writer
	left, right *operandLines
	show        [3]bool
	delimiter   string
	end         string
	checks      bool
	// counts is how many lines each column has, shown or not.
	counts [3]int64
	// before is the line before of each file, and begun whether there was one.
	before [2]string
	begun  [2]bool
}

// emit writes one line in a column, after a delimiter for each column shown before it, so
// suppressing one shifts everything after it left.
func (c *commColumns) emit(column int, line string) error {
	c.counts[column]++
	if !c.show[column] {
		return nil
	}
	indent := ""
	for earlier := range column {
		if c.show[earlier] {
			indent += c.delimiter
		}
	}
	_, err := io.WriteString(c.out, indent+line+c.end)
	return err
}

// next is a file's next line, held under --check-order to come after the one before it.
func (c *commColumns) next(file int) (string, bool, error) {
	source := c.left
	if file == 1 {
		source = c.right
	}
	line, ok := source.next()
	if ok && c.checks {
		if c.begun[file] && line < c.before[file] {
			return "", false, fmt.Errorf("file %d is not in sorted order", file+1)
		}
		c.before[file], c.begun[file] = line, true
	}
	return line, ok, nil
}

func (c *commColumns) write() error {
	var lines [2]string
	var more [2]bool
	var err error
	for file := range 2 {
		if lines[file], more[file], err = c.next(file); err != nil {
			return err
		}
	}
	for more[0] || more[1] {
		column := 2
		switch {
		case !more[1] || more[0] && lines[0] < lines[1]:
			column = 0
		case !more[0] || lines[0] > lines[1]:
			column = 1
		}
		if err := c.emit(column, lines[column%2]); err != nil {
			return err
		}
		for file := range 2 {
			if column != 2 && column != file {
				continue
			}
			if lines[file], more[file], err = c.next(file); err != nil {
				return err
			}
		}
	}
	return nil
}
