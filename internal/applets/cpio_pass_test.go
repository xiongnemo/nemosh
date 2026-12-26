package applets_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// `find . | cpio -pdm ../copy` copies a tree, as GNU's -p does, the directories' times kept too: a
// file made in one after it was changed it, for -i as for -p.
func TestCpio_passesATreeThrough(t *testing.T) {
	dir := writeSmallFixture(t, map[string]string{"from/a.txt": "one", "from/sub/b.txt": "two", "to/a.txt": "old"})
	past := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, name := range []string{"from/a.txt", "from/sub/b.txt", "from/sub"} {
		if err := os.Chtimes(filepath.Join(dir, name), past, past); err != nil {
			t.Fatal(err)
		}
	}
	names := "sub\nsub/b.txt\na.txt\n"
	stdout, stderr, err := runSmall(t, filepath.Join(dir, "from"), names, "cpio", "-pdm", "../to")
	if err != nil || stdout != "" || !strings.HasSuffix(stderr, "a.txt exists; use -u to overwrite\n1 blocks\n") {
		t.Fatalf("cpio -pdm: %q, %q, %v", stdout, stderr, err)
	}
	for name, want := range map[string]string{"to/sub/b.txt": "two", "to/a.txt": "old"} {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(data) != want {
			t.Errorf("%s holds %q, %v; want %q", name, data, err, want)
		}
	}
	for _, name := range []string{"to/sub", "to/sub/b.txt"} {
		if info, err := os.Stat(filepath.Join(dir, name)); err != nil || !info.ModTime().Equal(past) {
			t.Errorf("%s is of %v, %v; want %v", name, info.ModTime(), err, past)
		}
	}
	if _, stderr, err := runSmall(t, filepath.Join(dir, "from"), "a.txt\n", "cpio", "-puv", "../to"); err != nil || !strings.HasPrefix(stderr, "a.txt\n") {
		t.Errorf("cpio -puv: %q, %v", stderr, err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "to", "a.txt")); string(data) != "one" {
		t.Errorf("-u left %q", data)
	}
	for _, args := range [][]string{{"-p"}, {"-p", "nosuch"}, {"-p", "a.txt"}, {"-pi", "../to"}} {
		if _, stderr, err := runSmall(t, filepath.Join(dir, "from"), "a.txt\n", "cpio", args...); err == nil {
			t.Errorf("cpio %q was accepted: %q", args, stderr)
		}
	}
}

// -R writes an owner into each member, a number or a name id knows, and -O and -I name the archive.
// The listing is busybox-w32's, as `-R 7:8` has it there.
func TestCpio_ownerAndArchiveNames(t *testing.T) {
	dir := writeSmallFixture(t, map[string]string{"f": "0123456789"})
	for spec, want := range map[string]string{"7:8": "7/8", "7": "7/7", "+3:+4": "3/4", "root:root": "0/0", "root:5": "0/5"} {
		if _, stderr, err := runSmall(t, dir, "f\n", "cpio", "-o", "-H", "newc", "-R", spec, "-O", "arc"); err != nil || stderr != "" {
			t.Fatalf("cpio -R %s: %q, %v", spec, stderr, err)
		}
		stdout, _, err := runSmall(t, dir, "", "cpio", "-tv", "-I", "arc")
		if fields := strings.Fields(stdout); err != nil || len(fields) < 3 || fields[1] != want || fields[2] != "10" {
			t.Errorf("-R %s lists as %q, %v; want %s", spec, stdout, err, want)
		}
	}
	if _, _, err := runSmall(t, dir, "f\n", "cpio", "-o", "-H", "newc", "--owner=nosuchuser"); err == nil || !strings.Contains(err.Error(), "unknown user/group nosuchuser") {
		t.Errorf("--owner=nosuchuser: %v", err)
	}
}

// -L archives what a link names, where the link itself is archived without it.
func TestCpio_dereferences(t *testing.T) {
	dir := writeSmallFixture(t, map[string]string{"f": "0123456789"})
	if err := os.Symlink("f", filepath.Join(dir, "link")); err != nil {
		t.Skipf("this session makes no symbolic links: %v", err)
	}
	for option, want := range map[string]string{"-oL": "-rw-r--r--", "-o": "lrwxrwxrwx"} {
		archive, _, err := runSmall(t, dir, "link\n", "cpio", option, "-H", "newc")
		if err != nil {
			t.Fatal(err)
		}
		if listing, _, err := runSmall(t, dir, archive, "cpio", "-tv"); err != nil || !strings.HasPrefix(listing, want) {
			t.Errorf("cpio %s lists as %q, %v; want %s", option, listing, err, want)
		}
	}
}
