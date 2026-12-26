package applets_test

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// modeFixture is a directory with a script, a plain file and a read-only one, and its names as cpio
// reads them.
func modeFixture(t *testing.T) (string, string) {
	t.Helper()
	root := writeSmallFixture(t, map[string]string{"src/run": "#!/bin/sh\necho hi\n", "src/plain": "p\n", "src/ro": "r\n"})
	readOnly := filepath.Join(root, "src", "ro")
	if err := os.Chmod(readOnly, 0o444); err != nil {
		t.Fatal(err)
	}
	return root, "src\nsrc/plain\nsrc/ro\nsrc/run\n"
}

// An archive stores the mode stat prints, busybox-w32's: a script and a program can be run, a file
// is not everyone's to write. tar and zip stored Go's, 0666 and 0777 for a directory, which a tar
// run by root on Linux gives the files it makes, and cpio had no script that ran.
func TestArchives_storeTheModeStatPrints(t *testing.T) {
	root, names := modeFixture(t)
	want := map[string]int64{"src": 0o755, "src/plain": 0o644, "src/ro": 0o444, "src/run": 0o755}
	check := func(archive string, got map[string]int64) {
		t.Helper()
		for name, mode := range want {
			if stored, there := got[name]; !there || stored != mode {
				t.Errorf("%s stored %s with %o (there %v), want %o", archive, name, stored, there, mode)
			}
		}
	}

	if _, stderr, err := runSmall(t, root, "", "tar", "cf", "a.tar", "src"); err != nil {
		t.Fatalf("tar: %v (%s)", err, stderr)
	}
	data, err := os.ReadFile(filepath.Join(root, "a.tar"))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for reader := tar.NewReader(bytes.NewReader(data)); ; {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		got[strings.TrimSuffix(header.Name, "/")] = header.Mode
	}
	check("tar", got)

	if _, stderr, err := runSmall(t, root, "", "zip", "-qr", "a.zip", "src"); err != nil {
		t.Fatalf("zip: %v (%s)", err, stderr)
	}
	reader, err := zip.OpenReader(filepath.Join(root, "a.zip"))
	if err != nil {
		t.Fatal(err)
	}
	got = map[string]int64{}
	for _, file := range reader.File {
		got[strings.TrimSuffix(file.Name, "/")] = int64(file.Mode().Perm())
	}
	reader.Close()
	check("zip", got)

	if _, stderr, err := runSmall(t, root, names, "cpio", "-o", "-H", "newc", "-F", "a.cpio"); err != nil {
		t.Fatalf("cpio: %v (%s)", err, stderr)
	}
	listed, _, err := runSmall(t, root, "", "cpio", "-tv", "-F", "a.cpio")
	if err != nil {
		t.Fatal(err)
	}
	for name, mode := range map[string]string{"src": "drwxr-xr-x", "src/plain": "-rw-r--r--", "src/ro": "-r--r--r--", "src/run": "-rwxr-xr-x"} {
		found := false
		for _, line := range strings.Split(listed, "\n") {
			found = found || strings.HasPrefix(line, mode) && strings.HasSuffix(line, " "+name)
		}
		if !found {
			t.Errorf("cpio does not list %s as %s:\n%s", name, mode, listed)
		}
	}
}

// A file stored read-only is read-only where it is extracted, as busybox-w32 makes it, and an
// archive extracted over itself replaces it all the same. It was made writable.
func TestArchives_makeAReadOnlyFileReadOnly(t *testing.T) {
	root, names := modeFixture(t)
	for _, test := range []struct {
		create, extract []string
	}{
		{create: []string{"tar", "cf", "a.tar", "src"}, extract: []string{"tar", "xf", "../a.tar"}},
		{create: []string{"zip"}, extract: []string{"unzip", "-qo", "../a.zip"}},
		{create: []string{"cpio"}, extract: []string{"cpio", "-idu", "-F", "../a.cpio"}},
	} {
		target := tarTarget(t, root, "to-"+test.extract[0])
		switch test.create[0] {
		case "tar":
			if _, stderr, err := runSmall(t, root, "", test.create[0], test.create[1:]...); err != nil {
				t.Fatalf("tar: %v (%s)", err, stderr)
			}
		case "cpio":
			if _, stderr, err := runSmall(t, root, names, "cpio", "-o", "-H", "newc", "-F", "a.cpio"); err != nil {
				t.Fatalf("cpio: %v (%s)", err, stderr)
			}
		default:
			if _, stderr, err := runSmall(t, root, "", "zip", "-qr", "a.zip", "src"); err != nil {
				t.Fatalf("zip: %v (%s)", err, stderr)
			}
		}
		for _, pass := range []string{"first", "second"} {
			if _, stderr, err := runSmall(t, target, "", test.extract[0], test.extract[1:]...); err != nil {
				t.Fatalf("%v, %s time: %v (%s)", test.extract, pass, err, stderr)
			}
			for name, writable := range map[string]bool{"ro": false, "plain": true} {
				info, err := os.Stat(filepath.Join(target, "src", name))
				if err != nil {
					t.Fatal(err)
				}
				if got := info.Mode().Perm()&0o200 != 0; got != writable {
					t.Errorf("%v, %s time: %s writable is %v, want %v", test.extract, pass, name, got, writable)
				}
			}
		}
	}
}

// tar keeps a directory's time as it keeps a file's, set once what is in it has been written, and
// stores a time cut to its second, not rounded: a file changed at 10.7 was stored as of 11, and
// extracted newer than the one it came from.
func TestTar_keepsADirectorysTimeAndCutsSeconds(t *testing.T) {
	root := writeSmallFixture(t, map[string]string{"src/sub/a.txt": "a\n"})
	when := time.Date(2020, 1, 2, 3, 4, 5, 700_000_000, time.UTC)
	for _, name := range []string{"src/sub/a.txt", "src/sub", "src"} {
		if err := os.Chtimes(filepath.Join(root, filepath.FromSlash(name)), when, when); err != nil {
			t.Fatal(err)
		}
	}
	if _, stderr, err := runSmall(t, root, "", "tar", "cf", "a.tar", "src"); err != nil {
		t.Fatalf("tar cf: %v (%s)", err, stderr)
	}
	target := tarTarget(t, root, "out")
	if _, stderr, err := runSmall(t, target, "", "tar", "xf", "../a.tar"); err != nil {
		t.Fatalf("tar xf: %v (%s)", err, stderr)
	}
	for _, name := range []string{"src", "src/sub", "src/sub/a.txt"} {
		info, err := os.Stat(filepath.Join(target, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		if got := info.ModTime().UTC(); !got.Equal(when.Truncate(time.Second)) {
			t.Errorf("%s has %v, want %v", name, got, when.Truncate(time.Second))
		}
	}
	target = tarTarget(t, root, "now")
	if _, stderr, err := runSmall(t, target, "", "tar", "xmf", "../a.tar"); err != nil {
		t.Fatalf("tar xmf: %v (%s)", err, stderr)
	}
	if info, err := os.Stat(filepath.Join(target, "src")); err != nil || info.ModTime().Year() == 2020 {
		t.Errorf("-m gave the directory the archive's time: %v, %v", info, err)
	}
}
