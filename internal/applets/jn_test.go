package applets_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/xiongnemo/nemosh/internal/applets"
)

// jn is busybox-w32's: a junction leads to its directory from wherever it is read, takes the place of
// nothing, and needs no privilege. Each answer is busybox-w32's, measured. The name was left out.
func TestJn_makesAJunction(t *testing.T) {
	root := writeSmallFixture(t, map[string]string{"d/f": "hi\n", "d/sub/g": "g\n", "file": "x\n", "e/keep": "k\n"})
	jn := func(args ...string) string {
		t.Helper()
		if stdout, stderr, err := runSmall(t, root, "", "jn", args...); err != nil || stdout != "" || stderr != "" {
			t.Fatalf("jn %q: %q, %q, %v", args, stdout, stderr, err)
		}
		stdout, _, err := runSmall(t, root, "", "readlink", strings.TrimSuffix(args[len(args)-1], "/"))
		if err != nil {
			t.Fatalf("readlink after jn %q: %v", args, err)
		}
		return strings.TrimSuffix(stdout, "\n")
	}
	directory := filepath.ToSlash(filepath.Join(root, "d"))
	if resolved, err := filepath.EvalSymlinks(directory); err == nil {
		directory = filepath.ToSlash(resolved)
	}
	for _, test := range [][]string{{"d", "j"}, {"--", "d", "e/in"}, {"./d/", "slash/"}, {"j", "through"}, {"d", "with a blank"}} {
		if got := jn(test...); !strings.EqualFold(got, directory) {
			t.Errorf("jn %q leads to %q, want %q", test, got, directory)
		}
	}
	if data, err := os.ReadFile(filepath.Join(root, "e", "in", "f")); err != nil || string(data) != "hi\n" {
		t.Errorf("a file through the junction: %q, %v", data, err)
	}
	for _, test := range []struct{ args, want string }{
		{"d j", "cannot create junction 'j' to 'd': File exists"},
		{"d e", "cannot create junction 'e' to 'd': File exists"},
		{"d file", "cannot create junction 'file' to 'd': File exists"},
		{"nodir j2", "cannot create junction 'j2' to 'nodir': No such file or directory"},
		{"file j3", "cannot create junction 'j3' to 'file': Not a directory"},
		{"d nodir/j5", "cannot create junction 'nodir/j5' to 'd': No such file or directory"},
		{"d", "a DIR and a JUNC are needed"}, {"d j4 x", "a DIR and a JUNC are needed"}, {"-s d j6", "unknown option -- s"},
	} {
		if _, _, err := runSmall(t, root, "", "jn", strings.Fields(test.args)...); err == nil || err.Error() != test.want {
			t.Errorf("jn %s: %v, want %s", test.args, err, test.want)
		}
	}
	for _, name := range []string{"j2", "j3", "j4", "j6"} {
		if _, err := os.Lstat(filepath.Join(root, name)); err == nil {
			t.Errorf("a refused jn left %s", name)
		}
	}
}

// A junction inside a tree is a link to whatever walks the tree: rm takes the junction and leaves what
// it leads to, and tar, cp -a and zip do not stop at it.
func TestJunctions_areLinksInATree(t *testing.T) {
	root := writeSmallFixture(t, map[string]string{"inner/precious/f": "keep\n", "inner/tree/a": "a\n", "inner/tree/z": "z\n"})
	inner := filepath.Join(root, "inner")
	run := func(name string, args ...string) string {
		t.Helper()
		stdout, stderr, err := runSmall(t, inner, "", name, args...)
		if err != nil {
			t.Errorf("%s %q: %v (%s)", name, args, err, stderr)
		}
		return stdout
	}
	run("jn", "precious", "tree/m")
	if got := strings.Fields(run("find", "tree")); !slices.Equal(got, []string{"tree", "tree/a", "tree/m", "tree/z"}) {
		t.Errorf("find went through the junction: %q", got)
	}
	run("tar", "cf", "t.tar", "tree")
	if got := run("tar", "tvf", "t.tar"); !strings.Contains(got, "tree/z") || !strings.Contains(got, "tree/m -> ") {
		t.Errorf("tar stored\n%s", got)
	}
	run("cp", "-a", "tree", "copy")
	for _, name := range []string{"copy/z", "copy/m/f"} {
		if _, err := os.Stat(filepath.Join(inner, filepath.FromSlash(name))); err != nil {
			t.Errorf("cp -a: %v", err)
		}
	}
	// -r follows a link, a junction too, and copies what is there; see newCpApplet.
	run("cp", "-r", "tree", "copy2")
	if info, err := os.Lstat(filepath.Join(inner, "copy2", "m")); err != nil || !info.IsDir() {
		t.Errorf("cp -r made %v, %v; want a directory of its own", info, err)
	}
	run("cp", "-d", "tree/m", "copy3")
	for _, name := range []string{"copy/m", "copy3"} {
		if got := strings.TrimSpace(run("readlink", name)); !strings.HasSuffix(got, "/inner/precious") {
			t.Errorf("%s leads to %q, want the junction copied as one", name, got)
		}
	}
	if got := run("find", "tree", "-type", "l"); got != "tree/m\n" {
		t.Errorf("find -type l found %q", got)
	}
	if got := run("find", "-L", "tree", "-type", "f"); got != "tree/a\ntree/m/f\ntree/z\n" {
		t.Errorf("find -L found %q", got)
	}
	if got := run("ls", "-F", "tree"); got != "a\nm@\nz\n" {
		t.Errorf("ls -F printed %q", got)
	}
	run("test", "-L", "tree/m")
	run("chmod", "-R", "a-w", "tree")
	if info, err := os.Stat(filepath.Join(inner, "precious", "f")); err != nil || info.Mode().Perm()&0o200 == 0 {
		t.Errorf("chmod -R went through the junction: %v, %v", info, err)
	}
	run("chmod", "-R", "u+w", "tree")
	run("zip", "-qr", "t.zip", "tree")
	if got := run("unzip", "-l", "t.zip"); !strings.Contains(got, "tree/m/f") || !strings.Contains(got, "tree/z") {
		t.Errorf("zip stored\n%s", got)
	}
	stdout, stderr, err := runSmall(t, inner, "tree\ntree/m\ntree/z\n", "cpio", "-o", "-H", "newc", "-F", "t.cpio")
	if err != nil {
		t.Errorf("cpio -o: %q %q %v", stdout, stderr, err)
	}
	if got := run("cpio", "-t", "-F", "t.cpio"); got != "tree\ntree/m\ntree/z\n" {
		t.Errorf("cpio stored %q", got)
	}
	if got := run("cpio", "-tv", "-F", "t.cpio"); !strings.Contains(got, " tree/m -> ") || !strings.HasSuffix(got, " tree/z\n") {
		t.Errorf("cpio -tv listed\n%s", got)
	}
	// A slash after a link's name is what it leads to.
	if got := run("find", "tree/m/"); got != "tree/m/\ntree/m/f\n" {
		t.Errorf("find tree/m/ found %q", got)
	}
	if got := run("ls", "-ld", "tree/m/"); !strings.HasPrefix(got, "d") {
		t.Errorf("ls -ld tree/m/ printed %q", got)
	}
	if got := run("ls", "-d", "--color=always", "tree/m", "tree"); got != "\x1b[1;34mtree\x1b[m\n\x1b[1;36mtree/m\x1b[m\n" {
		t.Errorf("ls --color printed %q", got)
	}
	run("rm", "-r", "tree", "copy", "copy2", "copy3")
	for _, name := range []string{"tree", "copy"} {
		if _, err := os.Lstat(filepath.Join(inner, name)); err == nil {
			t.Errorf("rm -r left %s", name)
		}
	}
	if data, err := os.ReadFile(filepath.Join(inner, "precious", "f")); err != nil || string(data) != "keep\n" {
		t.Fatalf("what the junction led to is %q, %v", data, err)
	}
}

// cp -r and cp -L follow a link, and one that leads to a directory above it is said rather than gone
// into again, for ever; the rest is copied. GNU's words.
func TestCp_stopsAtALinkBackToWhereItIs(t *testing.T) {
	root := writeSmallFixture(t, map[string]string{"tree/d/a": "a\n", "tree/z": "z\n"})
	if _, stderr, err := runSmall(t, root, "", "jn", "tree", "tree/d/up"); err != nil {
		t.Fatalf("jn: %v (%s)", err, stderr)
	}
	view := findTestProcessView{cwd: root}
	ctx, cancel := context.WithTimeout(applets.WithProcessView(context.Background(), view), 5*time.Second)
	defer cancel()
	cp, _ := applets.DefaultRegistry.Lookup("cp")
	var stdout, stderr bytes.Buffer
	err := cp.Run(ctx, []string{"-r", "tree", "copy"}, strings.NewReader(""), &stdout, &stderr)
	if status, ok := applets.StatusCode(err); !ok || status != 1 || stderr.String() != "cp: cannot copy cyclic symbolic link 'tree/d/up'\n" {
		t.Errorf("cp -r of a loop: %v, %.200q", err, stderr.String())
	}
	if got := extractedNames(t, filepath.Join(root, "copy")); !slices.Equal(got, []string{"d", "d/a", "z"}) {
		t.Errorf("the copy holds %d names, %.200q", len(got), strings.Join(got, " "))
	}
}
