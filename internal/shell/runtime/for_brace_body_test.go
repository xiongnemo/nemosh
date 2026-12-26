package runtime

import (
	"bytes"
	"context"
	"testing"

	"github.com/xiongnemo/nemosh/internal/applets"
)

// A for or a select may have its body in braces rather than do and done, bash's older form, which
// busybox has not. A redirection after the brace is the loop's, as one after done is.
func TestFor_takesABodyInBraces(t *testing.T) {
	for _, test := range []struct{ script, want string }{
		{`for ((i=0;i<3;i++)) { echo $i; }`, "0\n1\n2\n"},
		{`for ((i=0;i<2;i++)); { echo $i; }`, "0\n1\n"},
		{"for ((i=0;i<2;i++))\n{\n  echo $i\n  echo -\n}\necho end", "0\n-\n1\n-\nend\n"},
		{`for x in 1 2; { echo x$x; }`, "x1\nx2\n"},
		{"for x in 1 2\n{ echo $x; }; echo end", "1\n2\nend\n"},
		{`for x in a b; { echo $x; } > f; cat f`, "a\nb\n"},
		{`for x in b a; { echo $x; } | sort`, "a\nb\n"},
		{`for x in 1 2; { for ((y=0;y<2;y++)) { echo $x$y; }; }`, "10\n11\n20\n21\n"},
		{`for x in 1 2 3; { [ $x = 2 ] && continue; echo $x; }`, "1\n3\n"},
		{`if true; then for x in 1; { echo in; }; fi`, "in\n"},
		{`f() { for x; { echo "[$x]"; }; }; f 'a b' c`, "[a b]\n[c]\n"},
		{`for x in 1; { echo a; } && echo b`, "a\nb\n"},
		{`echo 1 | select x in p q; { echo $x; break; } 2>/dev/null`, "p\n"},
		// What a loop with do has is as it was: a group is a command of the body, and a brace a word.
		{`for x in 1 2; do { echo $x; } done`, "1\n2\n"},
		{`for x in { }; do echo $x; done`, "{\n}\n"},
		{`for ((i=0;i<1;i++)) do { echo $i; }; done`, "0\n"},
	} {
		t.Chdir(t.TempDir())
		var stdout, stderr bytes.Buffer
		status := New(applets.DefaultRegistry, Streams{Stdout: &stdout, Stderr: &stderr}).RunScript(context.Background(), test.script)
		if stdout.String() != test.want || status != 0 || stderr.Len() != 0 {
			t.Errorf("%s\n%q (%d, %s), want %q", test.script, stdout.String(), status, stderr.String(), test.want)
		}
	}
}
