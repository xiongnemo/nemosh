package applets_test

import (
	"strings"
	"testing"
)

// -d DELIM and -L N are GNU's, which busybox's xargs has not, and a Debian user types them: each
// case measured against GNU findutils' xargs, Git for Windows'. -d ends an item at DELIM alone, as
// -0 does at a NUL, an empty one too, and quotes and a backslash are ordinary; DELIM is one
// character or an escape. -L N is no more than N lines that are not blank to a command line, a
// line ending in a blank going on into the next, and -l is -L 1. Of -L and -n the later counts.
// Both were unknown options.
func TestXargs_takesGNUsDelimiterAndLines(t *testing.T) {
	view := permuteTestView{cwd: t.TempDir()}
	for _, test := range []struct {
		args        []string
		input, want string
	}{
		{[]string{"-d", `\n`, "-n", "1"}, "a b\n\nc \"d\"\n", "a b\n\nc \"d\"\n"},
		{[]string{"-d", ",", "-n", "1"}, "a,b,,c", "a\nb\n\nc\n"},
		{[]string{"-d,", "-n", "2"}, "a,b,c", "a b\nc\n"},
		{[]string{"-d", `\x2c`}, "a,b", "a b\n"},
		{[]string{"-d", `\054`}, "a,b", "a b\n"},
		{[]string{"--delimiter=:"}, "a:b", "a b\n"},
		{[]string{"--null", "--max-args", "1"}, "a\x00b", "a\nb\n"},
		{[]string{"-d", ","}, `'a'\b`, "'a'\\b\n"},
		{[]string{"-d", ",", "-I{}", "echo", "<{}>"}, "a b,c", "<a b>\n<c>\n"},
		{[]string{"-L", "1"}, "a b\nc\n\nd e f\n", "a b\nc\nd e f\n"},
		{[]string{"-L2"}, "a b\nc\n\nd e f\n", "a b c\nd e f\n"},
		{[]string{"-L", "1"}, "a b \nc\nd\n", "a b c\nd\n"},
		{[]string{"-L", "1"}, "\"a b\" c\nd", "a b c\nd\n"},
		{[]string{"-l"}, "a\nb\n", "a\nb\n"},
		{[]string{"--max-lines=1"}, "a\nb\n", "a\nb\n"},
		{[]string{"-L", "1", "-n", "3"}, "a b\nc\n", "a b c\n"},
		{[]string{"-n", "3", "-L", "1"}, "a b\nc\n", "a b\nc\n"},
	} {
		stdout, stderr, err := runPermuted(t, view, test.input, append([]string{"xargs"}, test.args...)...)
		if err != nil || stderr != "" || stdout != test.want {
			t.Errorf("xargs %q < %q: %q, %q, %v; want %q", test.args, test.input, stdout, stderr, err, test.want)
		}
	}
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"-d", "ab"}, "invalid input delimiter specification ab: the delimiter must be either a single character or an escape sequence starting with \\"},
		{[]string{"-L", "0"}, "value 0 for -L option should be >= 1"},
	} {
		_, _, err := runPermuted(t, view, "a\n", append([]string{"xargs"}, test.args...)...)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("xargs %q: %v, want %q", test.args, err, test.want)
		}
	}
}
