package applets

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"sort"
	"strings"
)

// Where a `print` can send its output, and what `close` and `fflush` do about it.
//
// **A destination is opened once and kept**, keyed by the text of its name. That is the
// rule that makes the commonest redirect work: `{ print > "out" }` over a hundred records
// truncates the file once and appends the other ninety-nine times, because the second
// `print` finds the stream the first one opened. Re-opening per record would leave one line
// in the file and is the bug this shape cannot have.
//
// A **pipe collects and runs at close.** Its applet is handed everything the program wrote,
// in one go, when `close()` is called or the program ends. Running it concurrently would be
// the other option, and it is rejected here: `print | "sort"` cannot produce anything until
// its input ends anyway, and a buffered pipe makes the output order deterministic rather
// than a race. It also matches busybox, which prints `direct` before the piped `x` where
// gawk prints them the other way round.

// awkOutput is one destination the program is writing to.
type awkOutput struct {
	writer io.Writer
	// file is a FILE's, which held writes to a buffer at a time, as stdio does for both
	// references: a print to a file was a system call each.
	file io.WriteCloser
	held *bufio.Writer
	// buffer, command and args are set for a pipe: what has been written, and what will be
	// given it (awkCommand).
	buffer  *bytes.Buffer
	command Applet
	args    []string
}

// resolveOutput answers the writer for a redirect, opening it on first use.
func (in *awkInterp) resolveOutput(name, operator string) (io.Writer, error) {
	if existing, open := in.outputs[name]; open {
		return existing.writer, nil
	}
	stream, err := in.openOutput(name, operator)
	if err != nil {
		return nil, err
	}
	if in.outputs == nil {
		in.outputs = map[string]*awkOutput{}
	}
	in.outputs[name] = stream
	return stream.writer, nil
}

func (in *awkInterp) openOutput(name, operator string) (*awkOutput, error) {
	// The two standard streams are reachable by name, which both references allow and
	// which is how a program writes a diagnostic without a shell to redirect it.
	switch {
	case name == "/dev/stdout" || name == "-":
		return &awkOutput{writer: in.output}, nil
	case name == "/dev/stderr":
		return &awkOutput{writer: in.errors}, nil
	}
	if operator == "|" {
		command, args, err := in.awkCommand(name)
		if err != nil {
			return nil, err
		}
		buffer := &bytes.Buffer{}
		return &awkOutput{writer: buffer, buffer: buffer, command: command, args: args}, nil
	}
	flags := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	if operator == ">>" {
		flags = os.O_WRONLY | os.O_CREATE | os.O_APPEND
	}
	// 0666 through the umask, as busybox's fopen makes the file.
	view := ProcessViewFromContext(in.ctx)
	file, err := openProcessOutput(view, name, flags, createMode(view, 0o666))
	if err != nil {
		return nil, cannotCreate(name, err)
	}
	held := bufio.NewWriter(file)
	return &awkOutput{writer: held, file: file, held: held}, nil
}

// writeTo sends a print's text to its redirect, or to standard output when it has none.
func (in *awkInterp) writeTo(redirect *awkRedirect, pieces ...string) error {
	writer := in.output
	if redirect != nil {
		target, err := in.eval(redirect.target)
		if err != nil {
			return err
		}
		if writer, err = in.resolveOutput(in.str(target), redirect.operator); err != nil {
			return err
		}
	}
	if _, direct := writer.(awkErrors); direct && len(pieces) > 1 {
		// Standard error is written as it is said, a print at a time.
		_, err := io.WriteString(writer, strings.Join(pieces, ""))
		return err
	}
	for _, piece := range pieces {
		if _, err := io.WriteString(writer, piece); err != nil {
			return err
		}
	}
	return nil
}

// closeStream is `close(name)`.
//
// **-1 when there was nothing open by that name**, which is what a program tests, and 0
// when there was. Both references agree, and neither treats closing an unopened name as an
// error.
func (in *awkInterp) closeStream(name string) int {
	closed := false
	if stream, open := in.outputs[name]; open {
		delete(in.outputs, name)
		if err := in.finishOutput(stream); err != nil {
			// A failure to flush or to run the pipe is reported where it happened
			// rather than swallowed, but `close` still answers a number.
			in.reportLater(err)
		}
		closed = true
	}
	if stream, open := in.inputs[name]; open {
		delete(in.inputs, name)
		stream.close()
		closed = true
	}
	if !closed {
		return -1
	}
	return 0
}

// finishOutput flushes a destination and, if it is a pipe, runs its applet.
func (in *awkInterp) finishOutput(stream *awkOutput) error {
	if stream.command != nil {
		return in.runOutputPipe(stream)
	}
	if stream.file != nil {
		return errors.Join(stream.held.Flush(), stream.file.Close())
	}
	return nil
}

// flushOutputs is `fflush`, and also what runs before anything that must see the output in
// order -- a pipe's applet, or `system`.
func (in *awkInterp) flushOutputs(name string) int {
	if name != "" {
		if _, open := in.outputs[name]; !open {
			return -1
		}
	}
	_ = in.settle()
	return 0
}

// settle writes out everything printed so far, to standard output and to files, for whoever is about
// to look: a command, or awk itself reading a file it may have written.
func (in *awkInterp) settle() error {
	for _, stream := range in.outputs {
		if stream.held != nil {
			if err := stream.held.Flush(); err != nil {
				return err
			}
		}
	}
	return in.buffered.Flush()
}

// abandon closes the files still open when the program ends early, with what was printed to them.
func (in *awkInterp) abandon() {
	for _, stream := range in.outputs {
		if stream.held != nil {
			_, _ = stream.held.Flush(), stream.file.Close()
		}
	}
	_ = in.buffered.Flush()
}

// closeAllStreams finishes everything still open when the program ends.
//
// In name order, so that two pipes left open at the end produce their output in an order
// that does not depend on a map's iteration.
func (in *awkInterp) closeAllStreams() error {
	names := make([]string, 0, len(in.outputs))
	for name := range in.outputs {
		names = append(names, name)
	}
	sort.Strings(names)
	var first error
	for _, name := range names {
		stream := in.outputs[name]
		delete(in.outputs, name)
		if err := in.finishOutput(stream); err != nil && first == nil {
			first = err
		}
	}
	for name, stream := range in.inputs {
		delete(in.inputs, name)
		stream.close()
	}
	return first
}

// reportLater records a failure that happened where no error could be returned.
func (in *awkInterp) reportLater(err error) {
	if in.deferred == nil {
		in.deferred = err
	}
}
