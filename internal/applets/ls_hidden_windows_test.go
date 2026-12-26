package applets_test

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// ls leaves out a file Windows calls hidden as it leaves out a name with a dot, as busybox-w32's
// does: NTUSER.DAT, AppData and the junctions Windows keeps in a home for old programs, which
// Explorer and dir leave out too. -a and -A list them, and the same letter twice, -aa or -AA,
// lists them but those that are System as well, desktop.ini's kind. A file named is listed
// whatever it is, and -R goes into no directory it leaves out. Measured against busybox-w32
// FRP-6075 on the same tree, 2026-12-27; nemosh listed every one.
func TestLs_leavesOutHiddenFilesAsBusyboxDoes(t *testing.T) {
	dir := writeSmallFixture(t, map[string]string{"visible.txt": "x", "hid.txt": "x", "hidsys.txt": "x",
		"sub/shid.txt": "x", "hdir/in.txt": "x"})
	for name, attributes := range map[string]uint32{
		"hid.txt":      syscall.FILE_ATTRIBUTE_HIDDEN,
		"hidsys.txt":   syscall.FILE_ATTRIBUTE_HIDDEN | syscall.FILE_ATTRIBUTE_SYSTEM,
		"hdir":         syscall.FILE_ATTRIBUTE_HIDDEN | syscall.FILE_ATTRIBUTE_DIRECTORY,
		"sub/shid.txt": syscall.FILE_ATTRIBUTE_HIDDEN,
	} {
		path, err := syscall.UTF16PtrFromString(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		if err := syscall.SetFileAttributes(path, attributes); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		// t.TempDir removes what it made, and a read-only or system file is no obstacle to that,
		// but the attributes go first all the same.
		for _, name := range []string{"hid.txt", "hidsys.txt", "hdir", "sub/shid.txt"} {
			if path, err := syscall.UTF16PtrFromString(filepath.Join(dir, filepath.FromSlash(name))); err == nil {
				syscall.SetFileAttributes(path, syscall.FILE_ATTRIBUTE_NORMAL)
			}
		}
	})
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"-1"}, "sub visible.txt"},
		{[]string{"-1", "hid.txt", "hidsys.txt"}, "hid.txt hidsys.txt"},
		{[]string{"-1A"}, "hdir hid.txt hidsys.txt sub visible.txt"},
		{[]string{"-1AA"}, "hdir hid.txt sub visible.txt"},
		{[]string{"-1a", "-a"}, ". .. hdir hid.txt sub visible.txt"},
		{[]string{"-1aA"}, ". .. hdir hid.txt hidsys.txt sub visible.txt"},
		{[]string{"-1", "sub"}, ""},
		{[]string{"-1A", "sub"}, "shid.txt"},
		{[]string{"-1R"}, ".: sub visible.txt  ./sub:"},
	} {
		stdout, stderr, err := runSmall(t, dir, "", "ls", test.args...)
		if got := strings.Join(strings.Split(strings.TrimSuffix(stdout, "\n"), "\n"), " "); got != test.want || err != nil {
			t.Errorf("ls %v = %q, %v (%s), want %q", test.args, got, err, stderr, test.want)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "hdir", "in.txt")); err != nil {
		t.Fatal(err)
	}
}
