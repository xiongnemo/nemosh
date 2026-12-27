package runtime

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
)

// watchCapture runs one of watch's runs in a subshell whose standard output is kept, for -d to
// compare with the run before it. What it writes to standard error goes where it would have.
func (r *Runtime) watchCapture(ctx context.Context, run func(Runtime)) string {
	var output bytes.Buffer
	child, err := r.subshellSnapshot(ctx)
	if err != nil {
		fmt.Fprintf(r.streams.Stderr, "%s%v\n", r.diagnosticPrefix(), err)
		return ""
	}
	table := child.fds
	if err := table.bindBorrowedWriter(1, &output); err != nil {
		child.jobScope.cancelAndDrain()
		fmt.Fprintf(r.streams.Stderr, "%s%v\n", r.diagnosticPrefix(), errors.Join(err, table.closeAll()))
		return ""
	}
	run(child.withFDTable(table))
	child.jobScope.cancelAndDrain()
	if err := table.closeAll(); err != nil {
		fmt.Fprintf(r.streams.Stderr, "%s%v\n", r.diagnosticPrefix(), err)
	}
	return output.String()
}

// watchHighlight is GNU watch's -d: NOW with each character that is not the one at its place in
// BEFORE, line by line, in reverse video, and so too a line's characters past where the line
// before ended. A run of them is one span, so the terminal is told twice and not per character.
func watchHighlight(before, now string) string {
	old := strings.Split(before, "\n")
	var shown strings.Builder
	for number, line := range strings.Split(now, "\n") {
		if number > 0 {
			shown.WriteByte('\n')
		}
		var was []rune
		if number < len(old) {
			was = []rune(old[number])
		}
		marking := false
		for column, character := range []rune(line) {
			changed := column >= len(was) || was[column] != character
			if changed && !marking {
				shown.WriteString("\033[7m")
			} else if !changed && marking {
				shown.WriteString("\033[27m")
			}
			marking = changed
			shown.WriteRune(character)
		}
		if marking {
			shown.WriteString("\033[27m")
		}
	}
	return shown.String()
}
