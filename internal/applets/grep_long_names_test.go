package applets_test

import (
	"os"
	"path/filepath"
	"testing"
)

// GNU's long names for grep's letters, each by any beginning no other shares, a value after = or
// as the next word. busybox's grep has none of them, and here `--ignore-case` was unknown.
func TestGrep_takesGNULongNames(t *testing.T) {
	const input = "one\nTwo\nthree two\nfour\n"
	pattern := filepath.Join(t.TempDir(), "patterns")
	if err := os.WriteFile(pattern, []byte("four\none\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		args []string
		same []string
	}{
		{[]string{"--ignore-case", "two"}, []string{"-i", "two"}},
		{[]string{"--ignore", "--line-number", "two"}, []string{"-in", "two"}},
		{[]string{"--invert-match", "two"}, []string{"-v", "two"}},
		{[]string{"--count", "o"}, []string{"-c", "o"}},
		{[]string{"--only-matching", "t[a-z]"}, []string{"-o", "t[a-z]"}},
		{[]string{"--extended-regexp", "one|four"}, []string{"-E", "one|four"}},
		{[]string{"--fixed-strings", "e t"}, []string{"-F", "e t"}},
		{[]string{"--perl-regexp", `\w+ \w+`}, []string{"-P", `\w+ \w+`}},
		{[]string{"--basic-regexp", "one"}, []string{"-G", "one"}},
		{[]string{"--word-regexp", "two"}, []string{"-w", "two"}},
		{[]string{"--line-regexp", "two"}, []string{"-x", "two"}},
		{[]string{"--regexp=one", "--regexp", "four"}, []string{"-e", "one", "-e", "four"}},
		{[]string{"--file=" + pattern}, []string{"-f", pattern}},
		{[]string{"--max-count=1", "o"}, []string{"-m1", "o"}},
		{[]string{"--after-context=1", "one"}, []string{"-A1", "one"}},
		{[]string{"--before-context", "1", "four"}, []string{"-B1", "four"}},
		{[]string{"--context=1", "Two"}, []string{"-C1", "Two"}},
		{[]string{"--with-filename", "one"}, []string{"-H", "one"}},
		{[]string{"--no-filename", "one"}, []string{"-h", "one"}},
		{[]string{"--files-with-matches", "one"}, []string{"-l", "one"}},
		{[]string{"--files-without-match", "none"}, []string{"-L", "none"}},
		{[]string{"--quiet", "one"}, []string{"-q", "one"}},
		{[]string{"--silent", "none"}, []string{"-q", "none"}},
		{[]string{"--binary-files=text", "one"}, []string{"-a", "one"}},
		{[]string{"--binary-files=without-match", "one"}, []string{"-I", "one"}},
		{[]string{"--no-messages", "one"}, []string{"-s", "one"}},
	} {
		got, errs, err := runAppletWithInput(t, input, "grep", test.args...)
		want, wantErrs, wantErr := runAppletWithInput(t, input, "grep", test.same...)
		if got != want || errs != wantErrs || (err == nil) != (wantErr == nil) {
			t.Errorf("grep %q: %q (%v, %s), and %q is %q (%v)", test.args, got, err, errs, test.same, want, wantErr)
		}
	}
	for _, args := range [][]string{{"--no", "x"}, {"--files", "x"}, {"--count=1", "x"}, {"--max-count"}, {"--binary-files=odd", "x"}, {"--nonsense", "x"}} {
		if _, _, err := runAppletWithInput(t, input, "grep", args...); err == nil {
			t.Errorf("grep %q was taken", args)
		}
	}
}
