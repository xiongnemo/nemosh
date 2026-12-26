package applets_test

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xiongnemo/nemosh/internal/applets"
)

// canLink is whether this machine lets this process make a symbolic link, which Windows does for
// an administrator and under Developer Mode: CI's runner is one, and most people's machine is not.
func canLink(t *testing.T) bool {
	t.Helper()
	return os.Symlink("nowhere", filepath.Join(t.TempDir(), "probe")) == nil
}

func tarOf(t *testing.T, headers ...tar.Header) []byte {
	t.Helper()
	var archive bytes.Buffer
	writer := tar.NewWriter(&archive)
	for _, header := range headers {
		body := ""
		if header.Typeflag == tar.TypeReg {
			body = "in " + header.Name
		}
		header.Size, header.Mode = int64(len(body)), 0o755
		if err := writer.WriteHeader(&header); err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return archive.Bytes()
}

func extractIn(t *testing.T, name, dir string, archive []byte, args ...string) (string, int) {
	t.Helper()
	applet, found := applets.DefaultRegistry.Lookup(name)
	if !found {
		t.Fatalf("no %s", name)
	}
	t.Chdir(dir)
	var stdout, stderr strings.Builder
	err := applet.Run(context.Background(), args, bytes.NewReader(archive), &stdout, &stderr)
	status := 0
	if err != nil {
		status = 1
		if code, carried := applets.StatusCode(err); carried {
			status = code
		} else {
			stderr.WriteString(err.Error())
		}
	}
	return stderr.String(), status
}

// A hard link in an archive is made, as busybox's tar makes it: each was skipped as an unsupported
// entry type, and tar exited 0 without the file. One to a file the archive does not hold is said,
// the rest extracted, and the status 1; one out of the directory is not made.
func TestTar_makesHardLinks(t *testing.T) {
	archive := tarOf(t,
		tar.Header{Name: "a", Typeflag: tar.TypeReg},
		tar.Header{Name: "d/", Typeflag: tar.TypeDir},
		tar.Header{Name: "d/hard", Typeflag: tar.TypeLink, Linkname: "a"},
		tar.Header{Name: "d/deep", Typeflag: tar.TypeLink, Linkname: "d/hard"},
		tar.Header{Name: "lost", Typeflag: tar.TypeLink, Linkname: "none"},
		tar.Header{Name: "evil", Typeflag: tar.TypeLink, Linkname: "../outside"},
		tar.Header{Name: "last", Typeflag: tar.TypeReg})
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "d", "hard"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	stderr, status := extractIn(t, "tar", dir, archive, "xf", "-")
	for name, want := range map[string]string{"a": "in a", "d/hard": "in a", "d/deep": "in a", "last": "in last"} {
		if got, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name))); string(got) != want {
			t.Errorf("%s holds %q, want %q", name, got, want)
		}
	}
	first, _ := os.Stat(filepath.Join(dir, "a"))
	second, _ := os.Stat(filepath.Join(dir, "d", "hard"))
	if first == nil || second == nil || !os.SameFile(first, second) {
		t.Error("d/hard is a copy of a, not a link to it")
	}
	if status != 1 || !strings.Contains(stderr, "cannot create link 'lost' to 'none': No such file or directory") {
		t.Errorf("status %d, said %q", status, stderr)
	}
	if _, err := os.Lstat(filepath.Join(dir, "evil")); err == nil {
		t.Error("a link out of the directory was made")
	}
}

// A symbolic link is made once everything else is, so its target is there and Windows is told
// whether it leads to a directory, and nothing in the archive is written through it. Where the
// machine does not allow one it is said, with why, the rest is extracted, and the status is 1:
// tar and unzip skipped it with status 0 or wrote the target's name as a file, and cpio too.
func TestArchives_makeSymbolicLinks(t *testing.T) {
	links := []struct{ name, target string }{{"chain", "way/f"}, {"way", "d"}, {"d/up", "../a"}, {"gone", "nothing"}}
	headers := []tar.Header{}
	var cpio []cpioTestEntry
	var zipped bytes.Buffer
	writer := zip.NewWriter(&zipped)
	for _, link := range links {
		headers = append(headers, tar.Header{Name: link.name, Typeflag: tar.TypeSymlink, Linkname: link.target})
		cpio = append(cpio, cpioTestEntry{name: link.name, content: link.target, mode: 0o120777})
		header := &zip.FileHeader{Name: link.name}
		header.SetMode(os.ModeSymlink | 0o777)
		entry, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprint(entry, link.target)
	}
	for _, name := range []string{"a", "d/f"} {
		headers = append(headers, tar.Header{Name: name, Typeflag: tar.TypeReg})
		cpio = append(cpio, cpioTestEntry{name: name, content: "in " + name})
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprint(entry, "in "+name)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	allowed := canLink(t)
	for _, test := range []struct {
		name    string
		archive []byte
		args    []string
	}{
		{"tar", tarOf(t, headers...), []string{"xf", "-"}},
		{"cpio", buildCpio(t, cpio), []string{"-id"}},
		{"unzip", nil, []string{"-q", "a.zip"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			if test.archive == nil {
				if err := os.WriteFile(filepath.Join(dir, "a.zip"), zipped.Bytes(), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			stderr, status := extractIn(t, test.name, dir, test.archive, test.args...)
			for _, name := range []string{"a", "d/f"} {
				if got, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name))); string(got) != "in "+name {
					t.Errorf("%s holds %q", name, got)
				}
			}
			if !allowed {
				if status != 1 || !strings.Contains(stderr, "cannot create symbolic link 'way' to 'd': Permission denied") ||
					strings.Count(stderr, "Developer Mode") != 1 {
					t.Errorf("status %d, said %q", status, stderr)
				}
				if _, err := os.Lstat(filepath.Join(dir, "gone")); err == nil {
					t.Error("something was written for a link that could not be made")
				}
				return
			}
			if status != 0 || strings.Contains(stderr, "link") {
				t.Errorf("status %d, said %q", status, stderr)
			}
			for _, link := range links {
				got, err := os.Readlink(filepath.Join(dir, filepath.FromSlash(link.name)))
				if err != nil || filepath.ToSlash(got) != link.target {
					t.Errorf("%s leads to %q (%v), want %q", link.name, got, err, link.target)
				}
			}
			if got, err := os.ReadFile(filepath.Join(dir, "chain")); string(got) != "in d/f" {
				t.Errorf("through chain and way it reads %q (%v)", got, err)
			}
		})
	}
}

// An entry is never written through a link the archive brought before it.
func TestTar_writesNothingThroughItsOwnLinks(t *testing.T) {
	outer := t.TempDir()
	dir := filepath.Join(outer, "in")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	archive := tarOf(t,
		tar.Header{Name: "here", Typeflag: tar.TypeSymlink, Linkname: "."},
		tar.Header{Name: "up", Typeflag: tar.TypeSymlink, Linkname: "here/.."},
		tar.Header{Name: "up/escaped", Typeflag: tar.TypeReg})
	extractIn(t, "tar", dir, archive, "xf", "-")
	if _, err := os.Lstat(filepath.Join(outer, "escaped")); err == nil {
		t.Error("a file was written outside the directory, through a link in the archive")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "up", "escaped")); string(got) != "in up/escaped" {
		t.Errorf("up/escaped holds %q", got)
	}
}
