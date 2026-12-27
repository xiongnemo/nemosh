package applets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Two files with the same bytes in them are no difference whatever is asked, and are not read into
// lines to find it; files as long as each other that part anywhere are, and an ending that a line
// does not count is none still.
func TestDiff_theSameBytesAreNoDifference(t *testing.T) {
	long := strings.Repeat("a line of it\n", 20000)
	dir := t.TempDir()
	for name, text := range map[string]string{
		"a": long, "same": long, "last": long[:len(long)-2] + "X\n", "first": "X" + long[1:], "empty": "", "none": "",
		"lf": "one\ntwo\n", "crlf": "one\r\ntwo\r\n", "z1": "a\x00b\n", "z2": "a\x00b\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	for _, test := range []struct {
		args   string
		status int
		stdout string
	}{
		{"a same", 0, ""}, {"-s a same", 0, "Files a and same are identical\n"}, {"-s a a", 0, "Files a and a are identical\n"},
		{"-q a last", 1, "Files a and last differ\n"}, {"-q a first", 1, "Files a and first differ\n"},
		{"-s empty none", 0, "Files empty and none are identical\n"}, {"-q a empty", 1, "Files a and empty differ\n"},
		{"-s lf crlf", 0, "Files lf and crlf are identical\n"}, {"-s z1 z2", 0, "Files z1 and z2 are identical\n"},
		{"-y -W 20 lf lf", 0, "one\tone\ntwo\ttwo\n"},
	} {
		stdout, stderr, status := runApplet(t, "diff", strings.Fields(test.args), "")
		if stdout != test.stdout || status != test.status {
			t.Errorf("diff %s: %q, %q, status %d; want %q, %d", test.args, stdout, stderr, status, test.stdout, test.status)
		}
	}
	for _, test := range []struct {
		left, right string
		same        bool
	}{{"a", "same", true}, {"a", "last", false}, {"a", "first", false}, {"a", "-", false}, {"a", "missing", false}, {"empty", "none", true}, {".", ".", false}} {
		if got := (diffRequest{left: test.left, right: test.right}).sameFiles(t.Context()); got != test.same {
			t.Errorf("%s and %s: %v", test.left, test.right, got)
		}
	}
}
