package runtime

import (
	"context"
	"io"
	"os"
)

type stdinFileLeaser interface {
	LeaseStdinFile(context.Context) (*os.File, func(), bool)
}

// programInput is a stdin with a file under it that a program can be given: a pipeline's pipe, or
// a heredoc, which becomes one when it is asked.
type programInput interface {
	ProgramFile() (*os.File, bool)
}

// externalStdin is what a program reads as its stdin: the file itself wherever there is one. A
// reader that is no file is copied into a pipe of the program's by os/exec, to its end, whether or
// not the program reads any of it, and what the program left is then nobody's: `cat list | while
// read f; do git add "$f"; done` ran once, since the git of the first turn was handed the rest of
// the list, and so did the same loop over a heredoc. In both references the program and the shell
// read the one pipe.
func externalStdin(ctx context.Context, input io.Reader) (io.Reader, func()) {
	if file, ok := input.(*os.File); ok {
		return file, func() {}
	}
	if shared, ok := input.(programInput); ok {
		if file, ok := shared.ProgramFile(); ok {
			return file, func() {}
		}
	}
	leaser, ok := input.(stdinFileLeaser)
	if !ok {
		return input, func() {}
	}
	file, release, available := leaser.LeaseStdinFile(ctx)
	if !available {
		return input, func() {}
	}
	return file, release
}

// ProgramFile is the file at this descriptor, if there is one to give.
func (r descriptorReader) ProgramFile() (*os.File, bool) {
	reader, err := r.table.reader(r.fd)
	if err != nil {
		return nil, false
	}
	if file, ok := reader.(*os.File); ok {
		return file, true
	}
	shared, ok := reader.(programInput)
	if !ok {
		return nil, false
	}
	return shared.ProgramFile()
}

// ProgramFile is the pipe itself, for the end that is read. The `set -x` turn is passed on, since a
// program that waits for the stage before it would otherwise wait for one that waits to be traced.
func (e *pipelineEndpoint) ProgramFile() (*os.File, bool) {
	if e.peer == nil {
		return nil, false
	}
	if e.turn != nil && e.turn.holding() {
		e.turn.passOn()
	}
	return e.file, true
}

// ProgramFile is the temporary file the text moves to, whose offset the shell and the program share.
func (m memoryInput) ProgramFile() (*os.File, bool) {
	file, err := m.share()
	return file, err == nil
}

// exactReader is input for a command that reads some lines of it and leaves the rest to the next:
// what a buffered reader over it takes is a byte at a time, so it never has more than its line. The
// function gives a file back what was read ahead of it; see seekBackReader.
func exactReader(input io.Reader) (io.Reader, func()) {
	if file, ok := regularFile(input); ok {
		ahead := &seekBackReader{file: file}
		return singleByteReader{ahead}, ahead.giveBack
	}
	return singleByteReader{input}, func() {}
}

type singleByteReader struct{ reader io.Reader }

func (r singleByteReader) Read(buffer []byte) (int, error) {
	return r.reader.Read(buffer[:min(len(buffer), 1)])
}
