package runtime

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/xiongnemo/nemosh/internal/applets"
)

type contextReader interface {
	ReadContext(context.Context, []byte) (int, error)
}

// read is POSIX `read`, plus the bash options a script written this decade
// expects. See builtin_read_options.go for what it had been doing instead.
//
// Status, measured against bash: 0 when the delimiter was reached, 1 at end of
// input -- and the names are still assigned in that case, because
// `printf a | read x` leaves x holding `a` and reports failure. A timeout is
// 128 + SIGALRM, which is 142, the number a script tests for.
func (r *Runtime) read(ctx context.Context, args []string) int {
	options, err := parseReadOptions(args, r.BashMode())
	if err != nil {
		return r.refuseReadOptions(err)
	}
	input, err := r.fds.reader(options.descriptor)
	if err != nil {
		return r.refuseReadDescriptor(options.descriptor, err)
	}
	if status, handled := r.readEdited(ctx, input, options); handled {
		return status
	}
	r.writeReadPrompt(options, input)
	// `-t 0` reads nothing; see read_ready.go.
	if options.hasTimeout && options.timeout == 0 {
		if inputReady(input) {
			return 0
		}
		return 1
	}
	if line, handled, err := r.readSilently(ctx, input, options); handled {
		if err != nil {
			if ctx.Err() != nil {
				return contextStatus(ctx)
			}
			fmt.Fprintf(r.streams.Stderr, "%sread: %v\n", r.diagnosticPrefix(), err)
			return 1
		}
		return r.assignReadResult(options, line)
	}
	line, status := r.collectWithTimeout(ctx, input, options)
	// What came before the time ran out is assigned, as both references assign it.
	if status == 142 {
		r.assignReadResult(options, line)
	}
	if status == readEndedByTrap {
		return 0
	}
	if status != 0 {
		return status
	}
	if ctx.Err() != nil {
		return contextStatus(ctx)
	}
	if assigned := r.assignReadResult(options, line); assigned != 0 {
		return assigned
	}
	if !line.delimited {
		return 1
	}
	return 0
}

// writeReadPrompt puts -p on the terminal, when the input is one: a prompt is for a person
// typing, and both references write it only then -- `echo hi | read -p 'P'` says nothing. It
// was written whatever the input was.
//
// To stderr, so that `read -p 'name: ' v` inside `$(...)` does not put the prompt
// into the value being captured -- bash writes it to stderr for the same reason.
func (r *Runtime) writeReadPrompt(options readOptions, input io.Reader) {
	if options.prompt == "" {
		return
	}
	if _, terminal := terminalDescriptor(input); !terminal {
		return
	}
	fmt.Fprint(r.streams.Stderr, options.prompt)
}

// readEndedByTrap is collectWithTimeout's status when a trap that ran while it waited ended the
// script; see runArrived.
const readEndedByTrap = -1

// collectWithTimeout reads the line, giving up after -t. The trap of a signal that comes while it
// waits runs then, on this goroutine, and the read goes on, as bash's does.
//
// The read runs on its own goroutine because the reader may not be cancellable --
// readWithContext says so itself. On a timeout the goroutine is abandoned rather
// than waited for, which is the same trade the comment there describes: a blocked
// read on an arbitrary reader cannot be taken back, and holding the shell until it
// returns would make `read -t` the one thing it must not be, a wait with no upper
// bound.
func (r *Runtime) collectWithTimeout(ctx context.Context, input io.Reader, options readOptions) (readLineResult, int) {
	if !options.hasTimeout && !r.signals.running() {
		line, err := collectReadLine(ctx, input, options, nil)
		if err != nil && ctx.Err() == nil {
			fmt.Fprintf(r.streams.Stderr, "%sread: %v\n", r.diagnosticPrefix(), err)
			return readLineResult{}, 1
		}
		return line, 0
	}
	type outcome struct {
		line readLineResult
		err  error
	}
	results := make(chan outcome, 1)
	progress := &readProgress{}
	readCtx, cancelRead := context.WithCancel(ctx)
	defer cancelRead()
	go func() {
		line, err := collectReadLine(readCtx, input, options, progress)
		results <- outcome{line: line, err: err}
	}()
	var expired <-chan time.Time
	if options.hasTimeout {
		timer := time.NewTimer(options.timeout)
		defer timer.Stop()
		expired = timer.C
	}
	for {
		waiting, stop := r.signals.interrupted(ctx)
		select {
		case result := <-results:
			stop()
			if result.err != nil && ctx.Err() == nil {
				fmt.Fprintf(r.streams.Stderr, "%sread: %v\n", r.diagnosticPrefix(), result.err)
				return readLineResult{}, 1
			}
			return result.line, 0
		case <-expired:
			stop()
			return progress.line(), 142
		case <-waiting.Done():
			stop()
			if ctx.Err() != nil {
				return readLineResult{}, contextStatus(ctx)
			}
			if r.runArrived(ctx) {
				return readLineResult{}, readEndedByTrap
			}
		}
	}
}

// assignReadResult distributes the line: to an array for -a, and to the names
// otherwise.
//
// With no names at all the whole line goes to REPLY *unmodified* -- no field
// splitting and no trimming. bash's documentation spells that out and it was
// measured: `read` over `  a  b  ` leaves REPLY holding both runs of blanks.
func (r *Runtime) assignReadResult(options readOptions, line readLineResult) int {
	separators := r.fieldSeparators()
	if options.arrayName != "" {
		if r.isReadonly(options.arrayName) {
			fmt.Fprintf(r.streams.Stderr, "%s%s: is read only\n", r.diagnosticPrefix(), options.arrayName)
			return 1
		}
		fields := splitReadFields(line.text, line.escaped, separators, 0)
		r.arrays.set(options.arrayName, fields)
		r.syncArrayScalar(options.arrayName)
		return 0
	}
	// A readonly name is refused before anything is assigned, and it is not a shell error:
	// busybox's read reports it and the script goes on, which is the one place busybox
	// does not abort over a readonly variable. Status 2, as busybox answers.
	targets := options.names
	if len(targets) == 0 {
		targets = []string{"REPLY"}
	}
	for _, target := range targets {
		name := elementName(target, r.BashMode())
		switch {
		case r.isReadonly(name) && r.BashMode():
			// bash's: `x: readonly variable`, status 1.
			return r.refuseReadonly("", name)
		case r.isReadonly(name):
			fmt.Fprintf(r.streams.Stderr, "%sread: %s: is read only\n", r.diagnosticPrefix(), name)
			return 2
		}
	}
	if len(options.names) == 0 {
		return r.assignVar("REPLY", line.text)
	}
	fields := splitReadFields(line.text, line.escaped, separators, len(options.names))
	// -N is bash's, and what it read goes to the first name whole, neither split nor trimmed,
	// as bash documents it; busybox's read has no -N. It was split as -n's is.
	if options.exactly {
		fields = []string{line.text}
	}
	for index, name := range options.names {
		value := ""
		if index < len(fields) {
			value = fields[index]
		}
		if status := r.assignVar(name, value); status != 0 {
			return status
		}
	}
	return 0
}

func readWithContext(ctx context.Context, input io.Reader, buffer []byte) (int, error) {
	if reader, ok := input.(contextReader); ok {
		return reader.ReadContext(ctx, buffer)
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	// This is where an applet's stdin actually ends up inside the shell: contextReader in
	// internal/applets forwards to descriptorReader.ReadContext, which forwards to here, and
	// only here is the underlying file in hand. So a file is read through the one
	// implementation that can end a read already blocked -- there used to be a second copy of
	// it here, and it carried the same data race as the first. See applets.ReadInterruptibly.
	//
	// An arbitrary blocking reader still cannot be cancelled without abandoning a read
	// goroutine, which would go on to eat a keystroke, so anything else is read plainly.
	if file, isFile := input.(*os.File); isFile {
		return applets.ReadInterruptibly(ctx, file, buffer)
	}
	return input.Read(buffer)
}
