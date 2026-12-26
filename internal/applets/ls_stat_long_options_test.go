package applets_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// GNU's long options for ls, which busybox's has not and a Debian user types: --sort=WORD and
// --time=WORD, each the letter it stands for, with GNU's words and its refusal of any other, and
// the long names of the letters. -U and --sort=none leave the entries as the directory gives them.
// Measured against GNU coreutils' ls, Git for Windows'. Each was `unknown option`.
func TestLs_takesGNUsLongOptions(t *testing.T) {
	dir := writeSmallFixture(t, map[string]string{"a.txt": "hello", "b10.txt": "yyyyyyyyyy", "a2.txt": "yy", "c.md": "",
		".dot": ""})
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(filepath.Join(dir, "b10.txt"), old, old); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2][]string{
		{{"--sort=size"}, {"-S"}},
		{{"--sort", "time"}, {"-t"}},
		{{"--sort=extension", "--reverse"}, {"-X", "-r"}},
		{{"--sort=version"}, {"-v"}},
		{{"-l", "--time=ctime"}, {"-lc"}},
		{{"-l", "--time=birth"}, {"-lc"}},
		{{"--time=atime", "-t"}, {"-ut"}},
		{{"-l", "--time=mtime", "--sort=time"}, {"-lt"}},
		{{"--all"}, {"-a"}},
		{{"--almost-all", "--classify"}, {"-AF"}},
		{{"--human-readable", "--inode", "--size", "-l"}, {"-hisl"}},
		{{"--numeric-uid-gid"}, {"-n"}},
		{{"--directory", "--dereference", "."}, {"-dL", "."}},
		{{"--sort=size", "-t"}, {"-t"}},
	} {
		got, stderr, err := runSmall(t, dir, "", "ls", append([]string{"-1"}, pair[0]...)...)
		want, _, _ := runSmall(t, dir, "", "ls", append([]string{"-1"}, pair[1]...)...)
		if err != nil || got != want {
			t.Errorf("ls %q = %q, %v (%s); ls %q = %q", pair[0], got, err, stderr, pair[1], want)
		}
	}
	for _, args := range [][]string{{"-U"}, {"--sort=none"}} {
		got, _, err := runSmall(t, dir, "", "ls", append([]string{"-1"}, args...)...)
		if lines := strings.Fields(got); err != nil || len(lines) != 4 {
			t.Errorf("ls %q = %q, %v; want the four entries in any order", args, got, err)
		}
	}
	for _, test := range []struct{ args []string }{{[]string{"--sort=bogus"}}, {[]string{"--time=bogus"}}} {
		name, value, _ := strings.Cut(strings.TrimPrefix(test.args[0], "--"), "=")
		if _, _, err := runSmall(t, dir, "", "ls", test.args...); err == nil ||
			!strings.Contains(err.Error(), "invalid argument '"+value+"' for '--"+name+"'") {
			t.Errorf("ls %q: %v", test.args, err)
		}
	}
}

// stat's --printf is GNU's -c with its backslash escapes read and no newline added, and --format,
// --terse, --dereference and --file-system the letters they stand for. Measured against GNU
// coreutils' stat, Git for Windows': an escape it does not know is the character after the
// backslash, with a warning. Each was `unknown option`.
func TestStat_takesGNUsPrintf(t *testing.T) {
	dir := writeSmallFixture(t, map[string]string{"a.txt": "hello", "b.txt": "yy"})
	for _, test := range []struct {
		args         []string
		want, stderr string
	}{
		{[]string{`--printf=%n|%s\t[\x41\101\"]`, "a.txt"}, "a.txt|5\t[AA\"]", ""},
		{[]string{"--printf", `%n\n`, "a.txt", "b.txt"}, "a.txt\nb.txt\n", ""},
		{[]string{`--printf=\q|\e|%%|\0`, "a.txt"}, "q|\x1b|%|\x00", "stat: warning: unrecognized escape '\\q'\n"},
		{[]string{"--format=%n %s", "a.txt", "b.txt"}, "a.txt 5\nb.txt 2\n", ""},
		{[]string{"--format", `%n\t`, "a.txt"}, "a.txt\\t\n", ""},
	} {
		stdout, stderr, err := runSmall(t, dir, "", "stat", test.args...)
		if err != nil || stdout != test.want || stderr != test.stderr {
			t.Errorf("stat %q = %q, %q, %v; want %q, %q", test.args, stdout, stderr, err, test.want, test.stderr)
		}
	}
	for _, pair := range [][2][]string{{{"--terse", "a.txt"}, {"-t", "a.txt"}}, {{"--dereference", "a.txt"}, {"-L", "a.txt"}},
		// By a format of what does not change: a runner's disk had fewer blocks free in the second.
		{{"--file-system", "-c", "%T %s %b %i", "a.txt"}, {"-f", "-c", "%T %s %b %i", "a.txt"}}} {
		got, _, err := runSmall(t, dir, "", "stat", pair[0]...)
		want, _, _ := runSmall(t, dir, "", "stat", pair[1]...)
		if err != nil || got != want {
			t.Errorf("stat %q = %q, %v; stat %q = %q", pair[0], got, err, pair[1], want)
		}
	}
}
