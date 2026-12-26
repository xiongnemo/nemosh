package applets

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// -i, editing each file in place.
//
// The concern recorded here was that rewriting a file forces a choice of *output*
// encoding, and that the question would arrive "if sed ever starts decoding UTF-16
// on input". It has: sed decodes now, because a regular expression cannot match
// across UTF-16 code units and `sed s/hello/x/` over a Notepad file matched
// nothing.
//
// The answer is the one `iconv` settled -- an encoding is named, never guessed --
// and here the name comes from the file's own byte-order mark, so it is not a
// guess either. A file that arrived as UTF-16LE is written back as UTF-16LE, mark
// and all. A file with no mark was never decoded and so is never re-encoded: its
// bytes pass through exactly as they did before. See docs/support-matrix.md.

// runSedInPlace edits every operand, one at a time.
//
// Each file is its own stream: line numbers restart and `$` is that file's last
// line. That is GNU's behaviour and the coherent reading of what -i means -- an
// independent edit per file. busybox restarts the numbering but leaves an open
// address *range* running across the boundary, so `sed -i -n '2,3p' a b` prints
// b's first line because a's range never closed. Measured 2026-08-22; that is
// state reuse rather than a rule, and the divergence is recorded.
func runSedInPlace(ctx context.Context, program *sedProgram, options sedOptions, stdout, stderr io.Writer) error {
	operands, suffix := options.operands, options.suffix
	if len(operands) == 0 {
		// There is nothing to edit in place when the input is a stream. GNU says
		// exactly this.
		return fmt.Errorf("no input files")
	}
	view := ProcessViewFromContext(ctx)
	program.view = view
	closeFiles, err := program.openWriteFiles(ctx)
	if err != nil {
		return err
	}
	failed := false
	for _, operand := range operands {
		native, err := resolveHostPath(view, operand)
		if err != nil {
			fmt.Fprintf(stderr, "sed: %v\n", operandFailure(operand, err))
			failed = true
			continue
		}
		// Reset between files, so a range left open by one does not select lines
		// in the next.
		program.reset()
		if err := editSedFileInPlace(program, operand, native, suffix); err != nil {
			fmt.Fprintf(stderr, "sed: %v\n", err)
			failed = true
			continue
		}
		// q ends the run, the files after this one left as they are.
		if program.quit {
			break
		}
	}
	if err := closeFiles(); err != nil {
		return err
	}
	if failed {
		return ExitStatus(1)
	}
	return nil
}

// editSedFileInPlace transforms one file and writes it back.
//
// The whole result is built before anything is written, because the output is
// derived from the input: streaming it into the same path would overwrite lines
// still waiting to be read. That is also what makes a failure safe -- a script
// that fails halfway leaves the file as it was.
func editSedFileInPlace(program *sedProgram, operand, native, suffix string) error {
	original, err := os.ReadFile(native)
	if err != nil {
		return operandFailure(operand, err)
	}
	// Read the mark before decoding, because the decoder consumes it and the write
	// back has to put the same one there. A file with no mark reports encodingBytes,
	// whose decode and encode are both the identity -- so the byte-exact path is
	// unchanged rather than merely equivalent.
	encoding := detectTextEncoding(original)
	var transformed bytes.Buffer
	stream := program.newStream(func(error) {})
	stream.add(operand, func() (io.ReadCloser, error) {
		return io.NopCloser(decodeTextInput(bytes.NewReader(original))), nil
	})
	if err := program.execute(stream, program.newOutput(&transformed)); err != nil {
		return operandFailure(operand, err)
	}
	written := encoding.encode(transformed.Bytes())
	info, err := os.Stat(native)
	mode := os.FileMode(0o644)
	if err == nil {
		mode = info.Mode().Perm()
	}
	if suffix != "" {
		// The original is renamed to the backup rather than copied, so the old
		// bytes are never rewritten and a large file costs nothing to keep.
		if err := os.Rename(native, sedBackupName(native, suffix)); err != nil {
			return operandFailure(operand, err)
		}
	}
	if err := os.WriteFile(native, written, mode); err != nil {
		return operandFailure(operand, err)
	}
	return nil
}

// sedBackupName is where -i keeps the file as it was: its name with the suffix after it, or, GNU's,
// a suffix with a * in it with the name in the star's place, `-i'old/*.bak'`, in the file's directory
// unless the suffix names another.
func sedBackupName(native, suffix string) string {
	if !strings.Contains(suffix, "*") {
		return native + suffix
	}
	return filepath.Join(filepath.Dir(native), strings.ReplaceAll(suffix, "*", filepath.Base(native)))
}

// reset clears the per-run state an address carries, so a program can be applied
// to a second file as though it had just been parsed.
//
// Ranges are the only mutable state: `active` records that an opening address has
// matched and the closing one has not. Blocks are walked too, since an address
// inside one is state just the same.
func (p *sedProgram) reset() { resetSedCommands(p.commands) }

func resetSedCommands(commands []*sedCommand) {
	for _, command := range commands {
		command.address.active = false
		resetSedCommands(command.block)
	}
}
