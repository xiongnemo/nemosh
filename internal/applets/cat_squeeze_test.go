package applets_test

import (
	"os"
	"path/filepath"
	"testing"
)

// cat -s is GNU's, which busybox's cat has not: a run of empty lines comes out as one, across the
// operands too, and an empty line left out is not numbered. Each case was measured with Debian's
// coreutils 9.7. A line holding a carriage return is not empty, as GNU reads it, except under -n
// and -b alone, which read lines in text mode as busybox-w32 does and so see an empty one.
func TestCat_squeezesBlankLinesAsGNUDoes(t *testing.T) {
	dir := t.TempDir()
	view := permuteTestView{cwd: dir}
	for name, body := range map[string]string{
		"f1": "a\n\n\n\nb\n\n", "f2": "\n\nc\n", "crlf": "x\r\n\r\n\r\ny\n", "blanks": "\n\n\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		args  []string
		stdin string
		want  string
	}{
		{args: []string{"-s", "f1"}, want: "a\n\nb\n\n"},
		{args: []string{"-sn", "f1"}, want: "     1\ta\n     2\t\n     3\tb\n     4\t\n"},
		{args: []string{"-sb", "f1"}, want: "     1\ta\n\n     2\tb\n\n"},
		{args: []string{"-se", "f1"}, want: "a$\n$\nb$\n$\n"},
		{args: []string{"-s", "f1", "f2"}, want: "a\n\nb\n\nc\n"},
		{args: []string{"-s", "crlf"}, want: "x\r\n\r\n\r\ny\n"},
		{args: []string{"-s", "blanks"}, want: "\n"},
		{args: []string{"--squeeze-blank", "f1"}, want: "a\n\nb\n\n"},
		{args: []string{"-sA", "crlf"}, want: "x^M$\n^M$\n^M$\ny$\n"},
		{args: []string{"-s"}, stdin: "p\n\n\nq", want: "p\n\nq"},
		{args: []string{"-sn", "crlf"}, want: "     1\tx\n     2\t\n     3\ty\n"},
		{args: []string{"--number", "--show-all", "f2"}, want: "     1  $\n     2  $\n     3  c$\n"},
		{args: []string{"--number-nonblank", "f2"}, want: "\n\n     1\tc\n"},
	} {
		stdout, stderr, err := runPermuted(t, view, test.stdin, append([]string{"cat"}, test.args...)...)
		if stdout != test.want || stderr != "" || err != nil {
			t.Errorf("cat %q: got %q, %q, %v; want %q", test.args, stdout, stderr, err, test.want)
		}
	}
}
