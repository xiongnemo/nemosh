package runtime_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xiongnemo/nemosh/internal/applets"
	"github.com/xiongnemo/nemosh/internal/shell/runtime"
)

// `< <(cmd)` is read while cmd runs, as bash reads it: the command after it had cmd's whole output
// before it began, so `read -t 1` waited for cmd to end, and a loop reading `tail -f` never ran.
func TestInputSubstitution_isReadWhileItsCommandRuns(t *testing.T) {
	for _, tc := range []struct{ name, script, want string }{
		{"a line before the command ends", "read l < <(echo first; sleep 20)\necho \"[$l]\"\n", "[first]\n"},
		{"read -t gives up", "read -t 0.2 l < <(sleep 20; echo late) || echo \"timed out [$l]\"\n", "timed out []\n"},
		{"a reader that stops ends the writer", "head -n 2 < <(while :; do echo y; done)\n", "y\ny\n"},
		{"a loop that breaks", "while read l; do echo \"[$l]\"; break; done < <(echo a; sleep 20)\n", "[a]\n"},
		{"a descriptor exec keeps", "exec 4< <(printf '1\\n2\\n3\\n')\nread a <&4\nread b <&4\necho $a$b\nexec 4<&-\n", "12\n"},
		{"a named descriptor", "exec {fd}< <(printf 'x\\ny\\n')\nread a <&$fd; read b <&$fd; echo $a$b\n", "xy\n"},
		{"two of them", "paste - /dev/fd/3 < <(printf 'a\\nb\\n') 3< <(printf '1\\n2\\n')\n", "a\t1\nb\t2\n"},
		{"inside $(< ...)", "x=$(< <(echo in))\necho $x\n", "in\n"},
		{"one inside another", "cat < <(cat < <(echo deep))\n", "deep\n"},
		{"a function's", "f() { while read l; do echo \"<$l>\"; done; } < <(echo one)\nf\nf\n", "<one>\n<one>\n"},
		{"in a pipeline", "cat < <(echo z) | tr z y\n", "y\n"},
		{"one nothing reads", "true < <(echo unread)\necho $?\n", "0\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			began := time.Now()
			_, stdout, stderr := runSetScript(t, tc.script)
			if stdout != tc.want || stderr != "" {
				t.Fatalf("got %q and %q, want %q", stdout, stderr, tc.want)
			}
			if took := time.Since(began); took > 15*time.Second {
				t.Fatalf("took %s: it waited for the command to end", took)
			}
		})
	}
}

// The command goes on after its reader has all it wants, as bash's does, so what it does after is
// done, and a file is not made for it.
func TestInputSubstitution_leavesItsCommandToFinish(t *testing.T) {
	temporary := t.TempDir()
	t.Setenv("TMP", temporary)
	t.Setenv("TEMP", temporary)
	done := filepath.ToSlash(filepath.Join(t.TempDir(), "done"))
	var stdout, stderr bytes.Buffer
	rt := runtime.New(applets.DefaultRegistry, runtime.Streams{Stdout: &stdout, Stderr: &stderr})
	rt.CloseBatch(rt.RunScript(context.Background(), "read l < <(echo a; echo written > "+done+")\necho $l\n"))
	if stdout.String() != "a\n" || stderr.String() != "" {
		t.Fatalf("got %q and %q", stdout.String(), stderr.String())
	}
	if text, err := os.ReadFile(done); err != nil || string(text) != "written\n" {
		t.Fatalf("the command did not finish: %q, %v", text, err)
	}
	entries, err := os.ReadDir(temporary)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "nemosh-procsub-") {
			t.Fatalf("made %s", entry.Name())
		}
	}
}
