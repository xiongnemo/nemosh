package applets

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// tar, cpio and zip read every file they store, and opened each a second time to see whether it is a
// program, whose mode they store: tar of 2,300 files took a third longer than v1.9.0's.
//
// Not parallel: it counts through a package variable, which only a sequential test may swap.
func TestArchives_openAFileOnce(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for name, text := range map[string]string{"a": "text", "b": "#!/bin/sh\n", "empty": "", "c.txt": strings.Repeat("x", 3000)} {
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	heads := 0
	saved := readFileHead
	defer func() { readFileHead = saved }()
	readFileHead = func(handle windows.Handle) ([]byte, error) { heads++; return readHead(handle) }
	for _, test := range []struct {
		applet string
		args   []string
		stdin  string
	}{
		{"tar", []string{"cf", "-", "a", "b", "empty", "c.txt"}, ""},
		{"zip", []string{"-q", "-", "a", "b", "empty", "c.txt"}, ""},
		{"cpio", []string{"-o", "-H", "newc"}, "a\nb\nempty\nc.txt\n"},
	} {
		heads = 0
		stdout, stderr, status := runApplet(t, test.applet, test.args, test.stdin)
		if status != 0 || len(stdout) < 3000/100 {
			t.Fatalf("%s: status %d, %d bytes, %q", test.applet, status, len(stdout), stderr)
		}
		if heads != 0 {
			t.Errorf("%s opened %d files again to judge them, want none", test.applet, heads)
		}
	}
}

// Each file zip stored had a compressor of its own made for it, over a megabyte apiece.
func TestZip_compressesEveryFileWithOneCompressor(t *testing.T) {
	const files = 40
	dir := t.TempDir()
	t.Chdir(dir)
	for index := range files {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%d", index)), []byte(strings.Repeat("some text ", 20)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// The least of three: a TotalAlloc window counts what other goroutines allocate too.
	least := ^uint64(0)
	for range 3 {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		var out, errs bytes.Buffer
		if err := newZipApplet().Run(context.Background(), []string{"-qr", "-", "."}, strings.NewReader(""), &out, &errs); err != nil {
			t.Fatalf("zip: %v, %s", err, errs.String())
		}
		runtime.ReadMemStats(&after)
		least = min(least, after.TotalAlloc-before.TotalAlloc)
	}
	if least > 6<<20 {
		t.Errorf("zip of %d small files allocated %d KB, want a compressor's and little more", files, least>>10)
	}
}
