package applets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// A file is given to the Administrators, whose files are root's to ls, and back; an ordinary session is
// told it may not, as Linux tells one. Windows alone decides which this is, so either is held to what
// ls then says.
func TestChown_givesAFileAway(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(applet string, args ...string) (string, error) {
		var stdout, stderr strings.Builder
		found, _ := DefaultRegistry.Lookup(applet)
		err := found.Run(t.Context(), append(args, path), strings.NewReader(""), &stdout, &stderr)
		return stdout.String() + stderr.String(), err
	}
	own := accountName()
	if said, err := run("chown", own); err != nil {
		t.Fatalf("a file of this session's: %q, %v", said, err)
	}
	before := fileOwnerName(path)
	said, err := run("chown", "-v", "root")
	if err != nil {
		if !strings.Contains(said, "chown: changing ownership of '") || !strings.HasSuffix(said, "': Operation not permitted\n") {
			t.Fatalf("a session that may not said %q", said)
		}
		if now := fileOwnerName(path); now != before {
			t.Errorf("it is %s's though that failed", now)
		}
		return
	}
	if now := fileOwnerName(path); now != "root" || !strings.HasSuffix(said, " to root\n") && !strings.Contains(said, "retained as root") {
		t.Errorf("given to root it is %s's, and chown said %q", now, said)
	}
	if said, err := run("chown", "-c", own+":root"); err != nil || fileOwnerName(path) != own {
		t.Errorf("given back it is %s's: %q, %v", fileOwnerName(path), said, err)
	}
}

func TestChown_refusesAWholeDrive(t *testing.T) {
	// A drive there is none of, so that a mistake here changes nothing.
	there, err := windows.GetLogicalDrives()
	if err != nil {
		t.Fatal(err)
	}
	drive := ""
	for letter := 25; letter > 2 && drive == ""; letter-- {
		if there&(1<<letter) == 0 {
			drive = string(rune('A'+letter)) + ":/"
		}
	}
	if drive == "" {
		t.Skip("every letter is a drive")
	}
	for _, args := range [][]string{{"chown", "-R", "root", drive}, {"rm", "-r", drive}} {
		var stderr strings.Builder
		applet, _ := DefaultRegistry.Lookup(args[0])
		if err := applet.Run(t.Context(), args[1:], strings.NewReader(""), &strings.Builder{}, &stderr); err == nil || !strings.Contains(stderr.String(), "dangerous") {
			t.Errorf("%q: %q, %v", args, stderr.String(), err)
		}
	}
}
