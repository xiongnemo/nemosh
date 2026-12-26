package runtime

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/xiongnemo/nemosh/internal/applets"
)

// watch -d shows what changed since the last run in reverse video, as GNU's watch does: each
// character that differs from the one at its place before, and a line's characters past where it
// ended. The first run has nothing to differ from. busybox's watch takes -d and does nothing with
// it, which nemosh did too, against the rule that what is not done is refused.
func TestWatch_highlightsWhatChanged(t *testing.T) {
	for _, test := range []struct{ before, now, want string }{
		{"12:00:01\nsame\n", "12:00:02\nsame\n", "12:00:0\x1b[7m2\x1b[27m\nsame\n"},
		{"ab\n", "abcd\nnew\n", "ab\x1b[7mcd\x1b[27m\n\x1b[7mnew\x1b[27m\n"},
		{"日本\n", "日木\n", "日\x1b[7m木\x1b[27m\n"},
		{"x\n", "x\n", "x\n"},
	} {
		if got := watchHighlight(test.before, test.now); got != test.want {
			t.Errorf("watchHighlight(%q, %q) = %q, want %q", test.before, test.now, got, test.want)
		}
	}
}

// Under -d each run's output is kept to compare with the next, and the first shown as it is.
func TestWatch_differencesRunsTheCommandAndKeepsItsOutput(t *testing.T) {
	var stdout bytes.Buffer
	rt := New(applets.DefaultRegistry, Streams{Stdout: &stdout, Stderr: new(bytes.Buffer)})
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	rt.RunScript(ctx, "watch -d -t -n 0.5 'echo run; date +%N'\n")
	runs := strings.Count(stdout.String(), "run\n")
	if runs < 2 || !strings.Contains(stdout.String(), "\x1b[7m") {
		t.Fatalf("watch -d ran %d times and showed %q", runs, stdout.String())
	}
	if first := stdout.String()[:strings.Index(stdout.String(), "run\n")+4]; strings.Contains(first, "\x1b[7m") {
		t.Errorf("the first run was highlighted: %q", first)
	}
}
