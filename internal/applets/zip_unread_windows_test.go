package applets_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/xiongnemo/nemosh/internal/applets"
)

// A file another program keeps to itself, as one writing a log may, is said and passed over, and the
// status is 18, Info-ZIP's; one the archive has already stays as it was. zip gave up at the first,
// made no archive, and left a temporary file beside it.
func TestZip_passesOverAFileItCannotRead(t *testing.T) {
	dir := writeSmallFixture(t, map[string]string{"d/a": "1", "d/log": "old", "d/z": "3"})
	run := func(args ...string) (string, int) {
		t.Helper()
		_, stderr, err := runSmall(t, dir, "", "zip", args...)
		status, _ := applets.StatusCode(err)
		return stderr, status
	}
	if stderr, status := run("-qr", "had.zip", "d"); status != 0 {
		t.Fatalf("zip -qr had.zip d: status %d, %s", status, stderr)
	}
	name, err := windows.UTF16PtrFromString(filepath.Join(dir, "d", "log"))
	if err != nil {
		t.Fatal(err)
	}
	held, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(held)
	for archive, want := range map[string]string{"new.zip": "d/= d/a=1 d/z=3", "had.zip": "d/= d/a=1 d/log=old d/z=3"} {
		stderr, status := run("-qr", archive, "d")
		if status != 18 || !strings.Contains(stderr, "zip warning: could not open for reading: d/log\n") {
			t.Errorf("zip -qr %s d: status %d, %q; want 18 and d/log said", archive, status, stderr)
		}
		data, err := os.ReadFile(filepath.Join(dir, archive))
		if err != nil {
			t.Error(err)
		} else if got := zipHeld(t, string(data)); got != want {
			t.Errorf("%s holds %s, want %s", archive, got, want)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "zi*")); len(left) != 0 {
		t.Errorf("zip left %v", left)
	}
}
