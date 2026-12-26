package runtime

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/xiongnemo/nemosh/internal/applets"
)

// read -e reads a terminal's line under the line editor, -i's text in it to begin with, as bash's
// does; busybox's has neither. From anything else it is read as ever, and -i says nothing, as in
// bash. The escapes, the splitting and the status are read's own either way.
func TestRead_editsALine(t *testing.T) {
	type asked struct{ prompt, text string }
	for _, test := range []struct {
		name, script, answer string
		answerErr            error
		terminal             bool
		want                 string
		asked                []asked
	}{
		{"with text to begin with", `read -e -p 'Path: ' -i "C:/a b" x; echo "$? [$x]"`, "C:/a b/c", nil, true, "0 [C:/a b/c]\n", []asked{{"Path: ", "C:/a b"}}},
		{"split among names", `read -ei 'one two' x y; echo "$? [$x][$y]"`, "one two  three", nil, true, "0 [one][two  three]\n", []asked{{"", "one two"}}},
		{"escapes", `read -e x; echo "[$x]"; read -re x; echo "[$x]"`, `a\b`, nil, true, "[ab]\n[a\\b]\n", []asked{{"", ""}, {"", ""}}},
		{"the end of input", `x=old; read -e x; echo "$? [$x]"`, "", io.EOF, true, "1 []\n", []asked{{"", ""}}},
		{"in a subshell", `x=$(read -e -i t v; echo "[$v]"); echo "$x"`, "typed", nil, true, "[typed]\n", []asked{{"", "t"}}},
		{"no terminal", `echo piped | { read -e -i text x; echo "$? [$x]"; }`, "", nil, false, "0 [piped]\n", nil},
		{"with a count", `read -e -n 2 x < f; echo "$? [$x]"`, "", nil, true, "0 [fi]\n", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if test.terminal {
				terminal := readTerminal
				readTerminal = func(io.Reader) (uintptr, bool) { return 7, true }
				t.Cleanup(func() { readTerminal = terminal })
			}
			var stdout, stderr bytes.Buffer
			rt := New(applets.DefaultRegistry, Streams{Stdin: strings.NewReader("typed\n"), Stdout: &stdout, Stderr: &stderr})
			var got []asked
			rt.SetLineEditor(func(_ context.Context, terminal uintptr, prompt, text string) (string, error) {
				if terminal != 7 {
					t.Errorf("it was asked to read %d", terminal)
				}
				got = append(got, asked{prompt, text})
				return test.answer, test.answerErr
			})
			rt.RunScript(context.Background(), "echo file > f\n"+test.script)
			if stdout.String() != test.want || len(got) != len(test.asked) {
				t.Fatalf("%s\nprinted %q, want %q; the editor was asked %v, want %v; it said %q", test.script, stdout.String(), test.want, got, test.asked, stderr.String())
			}
			for index := range got {
				if got[index] != test.asked[index] {
					t.Errorf("the editor was asked %v, want %v", got[index], test.asked[index])
				}
			}
		})
	}
}
