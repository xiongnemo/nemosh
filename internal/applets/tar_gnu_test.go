package applets_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xiongnemo/nemosh/internal/applets"
)

// tarGNUFixture is a source tree with a repository in it, all of 2020, archived as p.tar.
func tarGNUFixture(t *testing.T) string {
	t.Helper()
	files := map[string]string{
		"src/a.txt": "a\n", "src/sub/b.log": "b\n", "src/.git/config": "c\n", "src/.gitignore": "x\n", "d.txt": "d\n",
	}
	root := writeSmallFixture(t, files)
	for _, name := range []string{"src/a.txt", "src/sub/b.log", "src/.git/config", "src/.gitignore", "d.txt", "src/sub", "src/.git", "src"} {
		if err := os.Chtimes(filepath.Join(root, filepath.FromSlash(name)), tarFixtureTime, tarFixtureTime); err != nil {
			t.Fatal(err)
		}
	}
	tarIn(t, root, "tar", "cf", "p.tar", "src")
	return root
}

// utcView is a shell whose TZ is UTC, so a time listed is the same wherever the test runs.
type utcView struct{ findTestProcessView }

func (utcView) LookupEnv(name string) (string, bool) { return "UTC", name == "TZ" }

// tarIn runs tar in UTC where it must succeed, and answers with what it printed.
func tarIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	found, ok := applets.DefaultRegistry.Lookup(args[0])
	if !ok {
		t.Fatalf("%s is not registered", args[0])
	}
	var stdout, stderr bytes.Buffer
	ctx := applets.WithProcessView(context.Background(), utcView{findTestProcessView{cwd: dir}})
	if err := found.Run(ctx, args[1:], strings.NewReader(""), &stdout, &stderr); err != nil {
		t.Fatalf("%q: %v (%s)", args, err, stderr.String())
	}
	return stdout.String()
}

// GNU's options in choosing what is listed, stored and extracted, each answer Debian's. busybox has
// none of them but -p.
func TestTar_takesGNUsSelection(t *testing.T) {
	root := tarGNUFixture(t)
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"tar", "tf", "p.tar", "--wildcards", "*.log"}, "src/sub/b.log\n"},
		{[]string{"tar", "tf", "p.tar", "--wildcards", "src/*.txt"}, "src/a.txt\n"},
		{[]string{"tar", "tf", "p.tar", "--wildcards", "src/s*"}, "src/sub/\nsrc/sub/b.log\n"},
		{[]string{"tar", "tf", "p.tar", "--wildcards", "--no-anchored", "sub"}, "src/sub/\nsrc/sub/b.log\n"},
		{[]string{"tar", "tf", "p.tar", "--exclude-vcs"}, "src/\nsrc/a.txt\nsrc/sub/\nsrc/sub/b.log\n"},
		{[]string{"tar", "cvf", "v.tar", "--exclude-vcs", "src"}, "src/\nsrc/a.txt\nsrc/sub/\nsrc/sub/b.log\n"},
	} {
		if got := tarIn(t, root, test.args...); got != test.want {
			t.Errorf("%q printed %q, want %q", test.args, got, test.want)
		}
	}
	if _, stderr, err := runSmall(t, root, "", "tar", "tf", "p.tar", "--wildcards", "sub"); err == nil || !strings.Contains(stderr+err.Error(), "sub: not found in archive") {
		t.Errorf("an anchored pattern found sub: %v (%s)", err, stderr)
	}
	stdout, stderr, err := runSmall(t, root, "d.txt\x00src/a.txt\x00", "tar", "cvf", "n.tar", "--null", "-T", "-")
	if err != nil || stdout != "d.txt\nsrc/a.txt\n" {
		t.Errorf("--null -T - stored %q: %v (%s)", stdout, err, stderr)
	}
}

// -p is busybox's, taken and already so. It was an unknown option, in `tar xpzf` too.
func TestTar_takesDashP(t *testing.T) {
	root := tarGNUFixture(t)
	tarIn(t, root, "tar", "czpf", "p.tgz", "src")
	for index, args := range [][]string{
		{"tar", "xpzf", "../p.tgz"}, {"tar", "xf", "../p.tar", "--preserve-permissions"}, {"tar", "xf", "../p.tar", "--same-permissions"},
		{"tar", "xf", "../p.tar", "--no-acls", "--no-selinux", "--no-xattrs"},
	} {
		target := tarTarget(t, root, "p"+string(rune('0'+index)))
		tarIn(t, target, args...)
		if _, err := os.Stat(filepath.Join(target, "src", "sub", "b.log")); err != nil {
			t.Errorf("%q: %v", args, err)
		}
	}
}

// -r adds to the end of an archive and -u what is newer than the archive's own copy, both making an
// archive that is not there. A compressed one cannot be added to, and is left as it was.
func TestTar_addsToAnArchive(t *testing.T) {
	root := tarGNUFixture(t)
	count := func(archive, name string) int {
		t.Helper()
		found := 0
		for _, line := range strings.Split(tarIn(t, root, "tar", "tf", archive), "\n") {
			if line == name {
				found++
			}
		}
		return found
	}
	tarIn(t, root, "tar", "cf", "r.tar", "src/a.txt")
	if got := tarIn(t, root, "tar", "rvf", "r.tar", "d.txt"); got != "d.txt\n" {
		t.Errorf("rvf printed %q", got)
	}
	tarIn(t, root, "tar", "--append", "-f", "r.tar", "d.txt")
	if got := count("r.tar", "d.txt"); got != 2 {
		t.Errorf("r.tar holds d.txt %d times, want 2", got)
	}
	if got := tarIn(t, root, "tar", "uvf", "r.tar", "src", "d.txt"); got != "src/\nsrc/.git/\nsrc/.git/config\nsrc/.gitignore\nsrc/sub/\nsrc/sub/b.log\n" {
		t.Errorf("uvf added %q", got)
	}
	later := tarFixtureTime.Add(time.Hour)
	if err := os.Chtimes(filepath.Join(root, "d.txt"), later, later); err != nil {
		t.Fatal(err)
	}
	if got := tarIn(t, root, "tar", "uvf", "r.tar", "src", "d.txt"); got != "d.txt\n" {
		t.Errorf("a second uvf added %q, want the file touched", got)
	}
	for _, letter := range []string{"r", "u"} {
		tarIn(t, root, "tar", letter+"f", letter+"new.tar", "d.txt")
		if got := count(letter+"new.tar", "d.txt"); got != 1 {
			t.Errorf("tar %sf made an archive with d.txt %d times", letter, got)
		}
	}

	tarIn(t, root, "tar", "czf", "p.tgz", "src")
	before, err := os.ReadFile(filepath.Join(root, "p.tgz"))
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"tar", "rzf", "p.tgz", "d.txt"}, {"tar", "rf", "p.tgz", "d.txt"}, {"tar", "uf", "p.tgz", "d.txt"}} {
		_, stderr, err := runSmall(t, root, "", args[0], args[1:]...)
		if err == nil || !strings.Contains(stderr+err.Error(), "cannot update compressed archives") {
			t.Errorf("%q: %v (%s)", args, err, stderr)
		}
	}
	after, err := os.ReadFile(filepath.Join(root, "p.tgz"))
	if err != nil || string(after) != string(before) {
		t.Errorf("a compressed archive was changed: %v", err)
	}
	for args, want := range map[string]string{"tar rf d.txt src": "invalid tar archive", "tar r d.txt": "need an archive file", "tar crf r.tar d.txt": "exactly one of"} {
		words := strings.Fields(args)
		if _, stderr, err := runSmall(t, root, "", words[0], words[1:]...); err == nil || !strings.Contains(stderr+err.Error(), want) {
			t.Errorf("%s: %v (%s), want %q", args, err, stderr, want)
		}
	}
	if data, err := os.ReadFile(filepath.Join(root, "d.txt")); err != nil || string(data) != "d\n" {
		t.Errorf("tar rf d.txt changed a file that is no archive: %q, %v", data, err)
	}
}

// What a release script says to make the same archive of the same files twice, and to put them
// under a directory of the release's name.
func TestTar_dressesWhatItStores(t *testing.T) {
	root := tarGNUFixture(t)
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"--sort=name", "--owner=0", "--group=0", "--numeric-owner", "--mtime=2021-01-01 00:00:00"}, "-rw-r--r-- 0/0               2 2021-01-01 00:00:00 d.txt\n"},
		{[]string{"--owner=bob:5", "--group=dev:77", "--mtime=@0"}, "-rw-r--r-- bob/dev           2 1970-01-01 00:00:00 d.txt\n"},
		{[]string{"--owner", "bob:5", "--group", "dev:77", "--mtime", "@0", "--numeric-owner"}, "-rw-r--r-- 5/77              2 1970-01-01 00:00:00 d.txt\n"},
		{[]string{"--mtime=2021-01-01", "--clamp-mtime"}, "-rw-r--r-- 0/0               2 2020-01-02 03:04:05 d.txt\n"},
		{[]string{"--mtime=2019-01-01", "--clamp-mtime"}, "-rw-r--r-- 0/0               2 2019-01-01 00:00:00 d.txt\n"},
		{[]string{"--mtime=./src/a.txt"}, "-rw-r--r-- 0/0               2 2020-01-02 03:04:05 d.txt\n"},
		{[]string{"--format=ustar", "--transform", "s,^,rel-1.0/,"}, "-rw-r--r-- 0/0               2 2020-01-02 03:04:05 rel-1.0/d.txt\n"},
		{[]string{"--xform=s/D/e/i;s/\\(.*\\)txt/\\1md/"}, "-rw-r--r-- 0/0               2 2020-01-02 03:04:05 e.md\n"},
		{[]string{"--xform=s/(d)(.)/\\2\\1/x"}, "-rw-r--r-- 0/0               2 2020-01-02 03:04:05 .dtxt\n"},
	} {
		tarIn(t, root, append(append([]string{"tar", "cf", "s.tar"}, test.args...), "d.txt")...)
		if got := tarIn(t, root, "tar", "tvf", "s.tar"); strings.Join(strings.Fields(got), " ") != strings.Join(strings.Fields(test.want), " ") {
			t.Errorf("%q stored %q, want %q", test.args, got, test.want)
		}
	}
	tarIn(t, root, "tar", "cf", "s.tar", "--owner=bob:5", "--group=dev:77", "d.txt")
	if got := tarIn(t, root, "tar", "tvf", "s.tar", "--numeric-owner"); !strings.Contains(got, " 5/77 ") {
		t.Errorf("--numeric-owner listed %q", got)
	}
	if got := tarIn(t, root, "tar", "cvf", "s.tar", "--transform=s,^src,dst,", "src/sub"); got != "src/sub/\nsrc/sub/b.log\n" {
		t.Errorf("-v named %q, want the names as given", got)
	}
	if got := tarIn(t, root, "tar", "tf", "s.tar"); got != "dst/sub/\ndst/sub/b.log\n" {
		t.Errorf("--transform stored %q", got)
	}
	target := tarTarget(t, root, "x")
	tarIn(t, target, "tar", "xf", "../p.tar", "--transform", "s,^src/,a/b/,", "--strip-components=1", "src/sub")
	if _, err := os.Stat(filepath.Join(target, "b", "sub", "b.log")); err != nil {
		t.Errorf("--transform and then --strip-components: %v", err)
	}
	for _, args := range [][]string{{"--sort=inode"}, {"--mtime=bogus"}, {"--format=v7"}, {"--transform=y/a/b/"}, {"--transform=s/a/b/q"}, {"--mtime=./nope"}} {
		if _, _, err := runSmall(t, root, "", "tar", append(append([]string{"cf", "bad.tar"}, args...), "d.txt")...); err == nil {
			t.Errorf("tar took %q", args)
		}
		if _, err := os.Stat(filepath.Join(root, "bad.tar")); err == nil {
			t.Errorf("%q was refused after the archive was made", args)
		}
	}
}

// A file already there is passed over by --skip-old-files, and by --keep-newer-files unless the
// archive's is newer; --remove-files takes away what was stored, once the archive is whole.
func TestTar_leavesAndRemovesFiles(t *testing.T) {
	root := tarGNUFixture(t)
	target := tarTarget(t, root, "out")
	tarIn(t, target, "tar", "xf", "../p.tar")
	file := filepath.Join(target, "src", "a.txt")
	read := func() string {
		t.Helper()
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if err := os.WriteFile(file, []byte("mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, option := range []string{"--skip-old-files", "--keep-newer-files"} {
		tarIn(t, target, "tar", "xf", "../p.tar", option)
		if got := read(); got != "mine\n" {
			t.Errorf("%s replaced the file with %q", option, got)
		}
	}
	if _, _, err := runSmall(t, target, "", "tar", "xf", "../p.tar", "--keep-old-files"); err == nil {
		t.Error("--keep-old-files did not stop at the file")
	}
	older := tarFixtureTime.Add(-time.Hour)
	if err := os.Chtimes(file, older, older); err != nil {
		t.Fatal(err)
	}
	tarIn(t, target, "tar", "xf", "../p.tar", "--keep-newer-files")
	if got := read(); got != "a\n" {
		t.Errorf("--keep-newer-files left an older file as %q", got)
	}

	if _, _, err := runSmall(t, root, "", "tar", "cf", "m.tar", "--remove-files", "src/sub", "d.txt", "nope"); err == nil {
		t.Error("a name that is not there did not fail")
	}
	for name, there := range map[string]bool{"src/sub": false, "d.txt": false, "src/a.txt": true} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(name))); (err == nil) != there {
			t.Errorf("%s there is %v after --remove-files, want %v", name, err == nil, there)
		}
	}
}

// A long option is any beginning of it that no other shares, as getopt_long has it: --strip=1 is
// what people type.
func TestTar_takesALongOptionByItsBeginning(t *testing.T) {
	root := tarGNUFixture(t)
	for _, args := range [][]string{{"--strip=1"}, {"--strip", "1"}} {
		target := tarTarget(t, root, "s"+string(rune('0'+len(args))))
		tarIn(t, target, append([]string{"tar", "xf", "../p.tar"}, args...)...)
		if _, err := os.Stat(filepath.Join(target, "a.txt")); err != nil {
			t.Errorf("%q: %v", args, err)
		}
	}
	if _, stderr, err := runSmall(t, root, "", "tar", "tf", "p.tar", "--no"); err == nil || !strings.Contains(stderr+err.Error(), "ambiguous option -- no") {
		t.Errorf("--no: %v (%s)", err, stderr)
	}
}
