package runtime

import (
	"io"
	"strings"
)

// `set -v` writes each line of a script on standard error as it is read, comments and blank lines and
// all, before what it holds runs. A script here is read whole and then run, but the commands run in the
// order they stand in, so a command's lines are written before it, and what that shows is what a shell
// reading a command at a time shows. bash does so for eval's text and -c's too, busybox for a file's
// alone.

// echoingScript is whether a text's lines may have to be written: -v is on, or something in the text
// may turn it on.
func (r *Runtime) echoingScript(source string) bool {
	return r.options.verbose || strings.Contains(source, "verbose") || strings.Contains(source, "set -") && setsVerbose(source)
}

// setsVerbose is whether a text has a `set` with v among the letters after its dash.
func setsVerbose(source string) bool {
	for rest := source; ; {
		_, after, found := strings.Cut(rest, "set -")
		if !found {
			return false
		}
		letters, _, _ := strings.Cut(after, " ")
		letters, _, _ = strings.Cut(letters, "\n")
		if strings.Contains(letters, "v") {
			return true
		}
		rest = after
	}
}

// echoUpTo writes the lines from said to the end of the command that begins on line ran, counted from the
// text's first, and answers the line after it: the first the lines from said parse whole at. A command
// that shares its last line with the next, `fi; x`, ends where that one does.
func (r *Runtime) echoUpTo(text *readText, said, ran int, write bool) int {
	if ran < said {
		return said
	}
	end := text.end
	for line := ran + 1; line < text.end; line++ {
		if _, err := text.parse(said, line); err == nil {
			end = line
			break
		}
	}
	if write {
		r.echoLines(text.lines[said:end])
	}
	return end
}

func (r *Runtime) echoLines(lines []string) {
	text := strings.Join(lines, "")
	if text == "" {
		return
	}
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	_, _ = io.WriteString(r.streams.Stderr, text)
}

// splitLines is a text's lines, each with its newline.
func splitLines(source string) []string {
	lines := strings.SplitAfter(source, "\n")
	if last := len(lines) - 1; last >= 0 && lines[last] == "" {
		lines = lines[:last]
	}
	return lines
}
