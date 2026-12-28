package applets_test

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xiongnemo/nemosh/internal/applets"
)

// zipHeld is what an archive in memory holds, `name=content` each, in its order.
func zipHeld(t *testing.T, archive string) string {
	t.Helper()
	reader, err := zip.NewReader(strings.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatalf("no archive in %d bytes: %v", len(archive), err)
	}
	var held []string
	for _, file := range reader.File {
		opened, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(opened)
		opened.Close()
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, file.Name+"="+string(data))
	}
	return strings.Join(held, " ")
}

// An archive named - is standard output, as Info-ZIP has it, `zip -r - dir | ssh host 'cat >a.zip'`,
// and what is said of it goes to stderr. It was a file named -.zip, with nothing on standard output and
// status 0. A NAME of - is what standard input holds.
func TestZip_writesToStandardOutput(t *testing.T) {
	dir := writeSmallFixture(t, map[string]string{"d/a": "1", "d/b": "2"})
	stdout, stderr, err := runSmall(t, dir, "", "zip", "-r", "-", "d")
	if err != nil {
		t.Fatalf("zip -r - d: %v (%s)", err, stderr)
	}
	if got := zipHeld(t, stdout); got != "d/= d/a=1 d/b=2" {
		t.Errorf("zip -r - d wrote %s", got)
	}
	if stderr != "  adding: d/ (stored 0%)\n  adding: d/a (stored 0%)\n  adding: d/b (stored 0%)\n" {
		t.Errorf("zip -r - d said %q on stderr", stderr)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("zip -r - d left %v", entries)
	}
	if stdout, stderr, err = runSmall(t, dir, "hello", "zip", "-q", "-", "-"); err != nil || stderr != "" {
		t.Fatalf("zip -q - -: %v (%s)", err, stderr)
	}
	if got := zipHeld(t, stdout); got != "-=hello" {
		t.Errorf("zip -q - - wrote %s", got)
	}
}

// -@ is Info-ZIP's: the names are on standard input, a line each, `find . -name '*.c' | zip a.zip -@`.
func TestZip_takesNamesFromStandardInput(t *testing.T) {
	dir := writeSmallFixture(t, map[string]string{"d/a": "1", "d/b c": "2", "e": "3"})
	if _, stderr, err := runSmall(t, dir, "d/a\r\n\nd/b c\n", "zip", "-q", "a.zip", "e", "-@"); err != nil {
		t.Fatalf("zip a.zip e -@: %v (%s)", err, stderr)
	}
	data, err := os.ReadFile(filepath.Join(dir, "a.zip"))
	if err != nil {
		t.Fatal(err)
	}
	if got := zipHeld(t, string(data)); got != "e=3 d/a=1 d/b c=2" {
		t.Errorf("a.zip holds %s", got)
	}
}

// A file named twice is stored once, and two files that would have one name, as -j can make them, are
// refused, as Info-ZIP has both. The archive held the name twice, of which unzip leaves the last.
func TestZip_storesANameOnce(t *testing.T) {
	dir := writeSmallFixture(t, map[string]string{"d1/x": "1", "d2/x": "2"})
	stdout, stderr, err := runSmall(t, dir, "", "zip", "-q", "-", "d1/x", "d2/x", "./d1/x")
	if err != nil {
		t.Fatalf("zip - d1/x d2/x ./d1/x: %v (%s)", err, stderr)
	}
	if got := zipHeld(t, stdout); got != "d1/x=1 d2/x=2" {
		t.Errorf("zip - d1/x d2/x ./d1/x wrote %s", got)
	}
	_, stderr, err = runSmall(t, dir, "", "zip", "-j", "a.zip", "d1/x", "d2/x")
	if status, _ := applets.StatusCode(err); status != 16 || !strings.Contains(fmt.Sprint(err), "cannot repeat names in zip file") || !strings.Contains(stderr, "repeated: x") {
		t.Errorf("zip -j a.zip d1/x d2/x = %v, %q", err, stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "a.zip")); err == nil {
		t.Error("zip -j a.zip d1/x d2/x made a.zip")
	}
}
