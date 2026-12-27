package applets

import (
	"context"
	"io"
	"unicode/utf8"
)

// newFoldApplet wraps long lines, as busybox's fold does: a line is cut before the character
// that would take it past -w's width in columns, default 80. A tab reaches the next multiple
// of eight, a backspace goes back one and a carriage return goes back to the start; -b counts
// every byte as one column instead. -s cuts after the last blank before that, a space or a
// tab, where there is one. A line's first character is never cut off, however wide.
//
// It counted runes, a tab one of them, so `a<TAB>bc` was three columns where busybox's is ten,
// and -b was taken and ignored. A character is still a rune here, so a line is not cut through
// one; under -b a byte is, as busybox cuts it.
func newFoldApplet() Applet {
	return simpleApplet{name: "fold", runContext: func(ctx context.Context, args []string, stdin io.Reader, stdout, _ io.Writer) error {
		options, paths, err := parseAppletLongOptions(ctx, args, longNames("fold"), "bs", "w")
		if err != nil {
			return err
		}
		width := 80
		if options.has('w') {
			// busybox's xatou_range(w_opt, 1, 10000): `number 0 is not in 1..10000 range`, and
			// `invalid number 'x'`. Each was "illegal width value", and 10001 was taken.
			if width, err = xatouRange(options.value('w'), 1, 10000); err != nil {
				return err
			}
		}
		folding := folder{width: width, atBlanks: options.has('s'), bytes: options.has('b')}
		return eachFilteredFile(ctx, paths, stdin, stdout, func(reader io.Reader, out filterOutput) error {
			// The breaks fold *inserts* are newlines; the ending the input had goes
			// on the last piece only. Measured against busybox, which is the only
			// way to know: folding a CRLF line at width three answers three pieces,
			// the first two ended by a bare newline and the last keeping the CRLF --
			// so the file keeps its endings at the real ends of lines and gets plain
			// newlines only where a line was cut.
			return eachPassingLine(reader, func(line, ending string) error {
				last := folding.fold(line, func(piece string) {
					out.WriteString(piece)
					out.WriteByte('\n')
				})
				out.WriteString(last)
				_, err := out.WriteString(ending)
				return err
			})
		})
	}}
}

// folder is how fold cuts: the width, -s and -b.
type folder struct {
	width           int
	atBlanks, bytes bool
}

// fold hands each piece of a line but the last to cut, and answers the last, which is the line
// itself where it fits and "" for an empty one: a line gives as many pieces as it is cut in and one.
func (f folder) fold(line string, cut func(piece string)) string {
	// The piece being made begins at start, and past blank is what follows its last space or tab.
	start, blank, column := 0, 0, 0
	for index := 0; index < len(line); {
		next, size := f.column(column, line, index)
		// A piece's first character stays in it, however wide.
		if next <= f.width || index == start {
			if c := line[index]; c == ' ' || c == '\t' {
				blank = index + size
			}
			column, index = next, index+size
			continue
		}
		// The character starts the next piece, or under -s what follows the last blank does.
		end := index
		if f.atBlanks && blank > start {
			end = blank
		}
		cut(line[start:end])
		start, column = end, 0
		for at := start; at < index; {
			column, size = f.column(column, line, at)
			at += size
		}
	}
	return line[start:]
}

// column is busybox's adjust_column: where the column is after the character at index, and how many
// bytes that is. A byte that is no part of a character is one by itself, and is passed on as it is.
func (f folder) column(column int, line string, index int) (int, int) {
	c := line[index]
	switch {
	case f.bytes:
	case c >= utf8.RuneSelf:
		_, size := utf8.DecodeRuneInString(line[index:])
		return column + 1, size
	case c == '\t':
		return column + 8 - column%8, 1
	case c == '\b':
		return max(column-1, 0), 1
	case c == '\r':
		return 0, 1
	}
	return column + 1, 1
}
