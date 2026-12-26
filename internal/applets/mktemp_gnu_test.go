package applets_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// mktemp takes GNU's --suffix and --tmpdir, and its long names, which busybox's has not, each
// case measured with Debian's coreutils 9.7. A template's suffix is what follows its last X, as
// GNU reads it, so `mktemp fooXXX.c` is foo, three characters and .c; busybox refuses that, and
// GNU's rule refuses nothing busybox takes. --suffix wants a template that ends in X, and a suffix
// with a directory in it is refused, -q or not, as GNU refuses it.
func TestMktemp_takesGNUSuffixes(t *testing.T) {
	for _, test := range []struct {
		args      []string
		name      string // a pattern for what is printed, the TMPDIR written as TMP
		directory bool
		absent    bool
	}{
		{args: []string{"--suffix=.txt", "fooXXX"}, name: `foo\w{3}\.txt`},
		{args: []string{"--suffix", ".txt", "fooXXXXXX"}, name: `foo\w{6}\.txt`},
		{args: []string{"--suf=.c", "fooXXX"}, name: `foo\w{3}\.c`},
		{args: []string{"--suffix=", "fooXXX"}, name: `foo\w{3}`},
		{args: []string{"fooXXX.c"}, name: `foo\w{3}\.c`},
		{args: []string{"XXXfoo"}, name: `\w{3}foo`},
		{args: []string{"dir/fooXXX.c"}, name: `dir/foo\w{3}\.c`},
		{args: []string{"--suffix=.txt"}, name: `TMP/tmp\.\w{6}\.txt`},
		{args: []string{"-t", "--suffix=.c", "fooXXX"}, name: `TMP/foo\w{3}\.c`},
		{args: []string{"--tmpdir", "fooXXX"}, name: `TMP/foo\w{3}`},
		{args: []string{"--tmpdir=dir", "fooXXX"}, name: `dir/foo\w{3}`},
		{args: []string{"-p", "dir", "--suffix=.x", "fooXXX"}, name: `dir/foo\w{3}\.x`},
		{args: []string{"--directory", "--suffix=.d", "fooXXX"}, name: `foo\w{3}\.d`, directory: true},
		{args: []string{"--dry-run", "--suffix=.z", "barXXX"}, name: `bar\w{3}\.z`, absent: true},
		{args: []string{"-u", "fooXXXbar"}, name: `foo\w{3}bar`, absent: true},
	} {
		dir := t.TempDir()
		temporary := filepath.Join(dir, "td")
		for _, sub := range []string{"td", "dir"} {
			if err := os.Mkdir(filepath.Join(dir, sub), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		view := permuteTestView{cwd: dir, env: map[string]string{"TMPDIR": filepath.ToSlash(temporary)}}
		stdout, stderr, err := runPermuted(t, view, "", append([]string{"mktemp"}, test.args...)...)
		if err != nil || stderr != "" {
			t.Errorf("mktemp %q: %q, %v", test.args, stderr, err)
			continue
		}
		printed := strings.TrimSuffix(stdout, "\n")
		want := strings.Replace(test.name, "TMP", regexp.QuoteMeta(filepath.ToSlash(temporary)), 1)
		if !regexp.MustCompile(`^` + want + `$`).MatchString(printed) {
			t.Errorf("mktemp %q printed %q, want %s", test.args, printed, want)
			continue
		}
		path := printed
		if !filepath.IsAbs(filepath.FromSlash(path)) {
			path = filepath.Join(dir, path)
		}
		info, statErr := os.Stat(path)
		switch {
		case test.absent && statErr == nil:
			t.Errorf("mktemp %q made %s", test.args, printed)
		case !test.absent && statErr != nil:
			t.Errorf("mktemp %q did not make %s: %v", test.args, printed, statErr)
		case !test.absent && info.IsDir() != test.directory:
			t.Errorf("mktemp %q made %s a directory: %v", test.args, printed, info.IsDir())
		}
	}
}

func TestMktemp_refusesSuffixesAsGNUDoes(t *testing.T) {
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"--suffix=.c", "fooXXX.d"}, "with --suffix, template 'fooXXX.d' must end in X"},
		{[]string{"-q", "--suffix=.c", "fooXXX.d"}, "with --suffix, template 'fooXXX.d' must end in X"},
		{[]string{"--suffix=a/b", "fooXXX"}, "invalid suffix 'a/b', contains directory separator"},
		{[]string{"--quiet", "--suffix=a/b", "fooXXX"}, "invalid suffix 'a/b', contains directory separator"},
		{[]string{"aXXX/b"}, "invalid suffix '/b', contains directory separator"},
		{[]string{"--suffix=.c", "fooXX"}, "too few X's in template 'fooXX'"},
		{[]string{"fooXXXbarXXbaz"}, "too few X's in template 'fooXXXbarXXbaz'"},
	} {
		dir := t.TempDir()
		view := permuteTestView{cwd: dir}
		_, _, err := runPermuted(t, view, "", append([]string{"mktemp"}, test.args...)...)
		if err == nil || err.Error() != test.want {
			t.Errorf("mktemp %q: %v, want %q", test.args, err, test.want)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Errorf("mktemp %q made %s", test.args, entries[0].Name())
		}
	}
}
