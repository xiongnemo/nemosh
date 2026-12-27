package applets

import (
	"bytes"
	"context"
	"io"
	"os"
)

// dos2unix and unix2dos: one implementation, two names, the direction chosen by
// the name it was invoked as -- and overridable with -u and -d, which is exactly
// what busybox offers.
//
// The Windows-specific tool on the list, and the one whose default is a trap: a
// file operand is converted **in place**, with no output to stdout at all. With
// no operand it filters stdin to stdout. Measured against busybox-w32 on
// 2026-08-22.

func newDos2unixApplet() Applet { return newLineEndingApplet("dos2unix", toUnixEndings) }

func newUnix2dosApplet() Applet { return newLineEndingApplet("unix2dos", toDOSEndings) }

// lineEndingDirection converts a whole file's bytes.
type lineEndingDirection func([]byte) []byte

func newLineEndingApplet(name string, direction lineEndingDirection) Applet {
	return simpleApplet{name: name, runContext: func(ctx context.Context, args []string, stdin io.Reader, stdout, _ io.Writer) error {
		options, paths, err := parseAppletOptions(ctx, args, "ud", "")
		if err != nil {
			return err
		}
		// -u and -d name the direction outright, so `unix2dos -u` really does
		// convert to Unix endings. The last one given wins, since both write the
		// same setting.
		if options.has('u') {
			direction = toUnixEndings
		}
		if options.has('d') {
			direction = toDOSEndings
		}
		if len(paths) == 0 {
			return filterLineEndings(stdin, stdout, direction)
		}
		return convertLineEndingsInPlace(ctx, paths, direction)
	}}
}

// filterLineEndings converts what comes, as it comes. A CR that a read ends with waits for the
// next, since what it is hangs on the character after it. It held all of its input, and said
// nothing until that ended.
func filterLineEndings(stdin io.Reader, stdout io.Writer, direction lineEndingDirection) error {
	output := newFilterOutput(stdout)
	input := output.input(stdin)
	buffer := make([]byte, 64<<10)
	for held := 0; ; {
		count, err := input.Read(buffer[held:])
		data := buffer[:held+count]
		held = 0
		if last := len(data) - 1; err == nil && last >= 0 && data[last] == '\r' {
			data, held = data[:last], 1
		}
		if _, writeErr := output.Write(direction(data)); writeErr != nil {
			return writeErr
		}
		if held > 0 {
			buffer[0] = '\r'
		}
		if err != nil {
			if flushErr := output.Flush(); err == io.EOF {
				return flushErr
			}
			return err
		}
	}
}

// convertLineEndingsInPlace rewrites each operand.
//
// The whole file is read before anything is written, for the same reason `sed -i`
// does it: the output is derived from the input, so streaming into the same path
// would overwrite bytes still waiting to be read. It also means a failure leaves
// the file as it was.
func convertLineEndingsInPlace(ctx context.Context, paths []string, direction lineEndingDirection) error {
	view := ProcessViewFromContext(ctx)
	for _, path := range paths {
		// busybox's xfopen_for_read: `can't open 'f'`, as nemosh says it. It was the name bare.
		native, err := resolveHostPath(view, path)
		if err != nil {
			return cannotOpen(path, err)
		}
		original, err := os.ReadFile(native)
		if err != nil {
			return cannotOpen(path, err)
		}
		size := len(original)
		converted := direction(original)
		// Either direction adds or takes away a character for each ending it changes.
		if len(converted) == size {
			// Nothing to do, and not rewritten: an unchanged file keeps its
			// modification time, so a build system is not told it changed.
			continue
		}
		mode := os.FileMode(0o644)
		if info, err := os.Stat(native); err == nil {
			mode = info.Mode().Perm()
		}
		if err := os.WriteFile(native, converted, mode); err != nil {
			return operandFailure(path, err)
		}
	}
	return nil
}

// toUnixEndings drops the CR of every CRLF.
//
// Only before a newline: a lone CR is left alone, because on a Mac Classic file
// it is the line ending itself and dropping it would join every line into one.
// A CR in binary data is left alone for the same reason -- this converts line
// endings, not carriage returns.
//
// data is written over, and what is left of it answered.
func toUnixEndings(data []byte) []byte {
	kept := 0
	for from := 0; from < len(data); {
		at := bytes.Index(data[from:], []byte("\r\n"))
		if at < 0 {
			at = len(data) - from
		}
		if kept != from {
			copy(data[kept:], data[from:from+at])
		}
		kept += at
		// The newline is left for the next piece to begin with.
		from += at + 1
	}
	return data[:kept]
}

// toDOSEndings gives every newline a CR, without doubling the ones that have one.
//
// `unix2dos` twice must not produce CRCRLF, which is what a bare LF-to-CRLF
// replacement does on its second run.
func toDOSEndings(data []byte) []byte {
	bare := bytes.Count(data, []byte("\n")) - bytes.Count(data, []byte("\r\n"))
	if bare == 0 {
		return data
	}
	converted := make([]byte, 0, len(data)+bare)
	for from := 0; from < len(data); {
		at := bytes.IndexByte(data[from:], '\n')
		if at < 0 {
			return append(converted, data[from:]...)
		}
		at += from
		converted = append(converted, data[from:at]...)
		if at == 0 || data[at-1] != '\r' {
			converted = append(converted, '\r')
		}
		converted, from = append(converted, '\n'), at+1
	}
	return converted
}
