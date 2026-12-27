package runtime

import (
	"context"
	"errors"
	"io"
)

// LineEditor reads a line typed at terminal, prompt before it and text already in it, with the
// keys the prompt has. It answers io.EOF for the end of input on an empty line.
type LineEditor func(ctx context.Context, terminal uintptr, prompt, text string) (string, error)

// ErrNoLineEditor is a LineEditor's answer for a terminal that is not the one it edits on.
var ErrNoLineEditor = errors.New("no line editor for this terminal")

// SetLineEditor gives read -e the editor to read with. The editor belongs to the program around
// this package, which draws the prompt's lines with it too.
func (r Runtime) SetLineEditor(edit LineEditor) { r.lineEditor = edit }

// readTerminal is terminalDescriptor, but for a test, which has no terminal.
var readTerminal = terminalDescriptor

// readEdited is read -e: bash's, which reads a terminal's line with readline, and -i's text there
// to change. handled is false where the line is to be read as ever: from what is no terminal, as
// in bash, and with -s, -t, -n, -N or -d, which take the line a byte at a time.
func (r *Runtime) readEdited(ctx context.Context, input io.Reader, options readOptions) (status int, handled bool) {
	if !options.edit || r.lineEditor == nil || options.silent || options.hasTimeout || options.limit >= 0 || options.delimiter != '\n' {
		return 0, false
	}
	terminal, ok := readTerminal(input)
	if !ok {
		return 0, false
	}
	typed, err := r.lineEditor(ctx, terminal, options.prompt, options.text)
	if errors.Is(err, ErrNoLineEditor) {
		return 0, false
	}
	if ctx.Err() != nil {
		return contextStatus(ctx), true
	}
	if err != nil && !errors.Is(err, io.EOF) {
		// Ctrl-C, where the shell was not told of it as an interrupt.
		return 130, true
	}
	text, escaped := applyReadEscapes(typed, options.raw)
	if status := r.assignReadResult(options, readLineResult{text: text, escaped: escaped, delimited: err == nil}); status != 0 {
		return status, true
	}
	if err != nil {
		return 1, true
	}
	return 0, true
}
