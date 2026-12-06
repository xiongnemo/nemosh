package main

import (
	"strings"
	"testing"
)

// A session names a word a backslash outside quotes was only an escape in, before the command it
// is in runs; a script read from a pipe is told nothing. See runtime's escape_hint.go.
func TestSession_saysWhatABackslashOutsideQuotesDropped(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PS1", "")
	t.Setenv("PS2", "")
	const hint = `hint: a backslash outside quotes is an escape, so .\日志 is .日志; write ./日志 for a path, or .\\日志 to keep the backslash` + "\n"

	session := runInvocation(t, "echo .\\日志 >&2\n", "-i")
	script := runInvocation(t, "echo .\\日志 >&2\n")

	if strings.Count(session.stderr, hint) != 1 || !strings.Contains(session.stderr, hint+".日志\n") {
		t.Fatalf("session stderr %q, want the hint once and then the command's", session.stderr)
	}
	if script.stderr != ".日志\n" {
		t.Fatalf("script stderr %q, want only the command's", script.stderr)
	}
}
