package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xiongnemo/nemosh/internal/proc"
)

// Each Windows Terminal reads its settings from a place of its own: the portable one, which a
// .portable file beside it marks, from the settings folder beside it; the Store's and Windows
// 11's own, from WindowsApps, from its package family's LocalState; the unpackaged one from
// LocalAppData's Microsoft\Windows Terminal. proc gives a path with forward slashes.
func TestTerminalSettingsFile_isWhereEachTerminalReadsIt(t *testing.T) {
	localAppData := `C:\Users\a\AppData\Local`
	portable, unpackaged := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(portable, ".portable"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ name, executable, want string }{
		{"portable", filepath.Join(portable, "WindowsTerminal.exe"), filepath.Join(portable, "settings", "settings.json")},
		{"portable, as proc spells it", filepath.ToSlash(filepath.Join(portable, "WindowsTerminal.exe")), filepath.Join(portable, "settings", "settings.json")},
		{"the Store's", `C:\Program Files\WindowsApps\Microsoft.WindowsTerminal_1.25.2733.0_x64__8wekyb3d8bbwe\WindowsTerminal.exe`,
			localAppData + `\Packages\Microsoft.WindowsTerminal_8wekyb3d8bbwe\LocalState\settings.json`},
		{"its preview", `C:/Program Files/WindowsApps/Microsoft.WindowsTerminalPreview_1.26.512.0_arm64__8wekyb3d8bbwe/WindowsTerminal.exe`,
			localAppData + `\Packages\Microsoft.WindowsTerminalPreview_8wekyb3d8bbwe\LocalState\settings.json`},
		{"unpackaged", filepath.Join(unpackaged, "WindowsTerminal.exe"), localAppData + `\Microsoft\Windows Terminal\settings.json`},
	} {
		if got := terminalSettingsFile(test.executable, localAppData); got != test.want {
			t.Errorf("%s: %s, want %s", test.name, got, test.want)
		}
	}
}

// A running Terminal reads fragments only when it loads its settings, and every window it opens
// is the one process: the user's had been running for three days when an update wrote nemosh's,
// and no new window listed it. It loads them again when settings.json's last-write time changes,
// so writing the fragment and taking it away set that time, once a file, and change nothing in
// it; a dry run sets nothing. With no Terminal to reach, it is listed once one starts again.
func TestTerminalProfile_hasARunningTerminalReadItsSettingsAgain(t *testing.T) {
	base, portable := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(portable, ".portable"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(portable, "settings", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	const contents = "{\n    // the user's\n    \"profiles\": {}\n}\n"
	if err := os.WriteFile(settings, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
	long := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	running := []string{filepath.ToSlash(filepath.Join(portable, "WindowsTerminal.exe")), filepath.Join(portable, "WindowsTerminal.exe"),
		filepath.Join(t.TempDir(), "WindowsTerminal.exe")}
	var stdout, stderr bytes.Buffer
	run := terminalProfileRun{stdout: &stdout, stderr: &stderr, release: true,
		folder:     func(bool) (string, error) { return filepath.Join(base, "LocalAppData"), nil },
		executable: func() (string, error) { return `C:\nemosh\nemosh.exe`, nil },
		terminals:  func() []string { return running }}
	for _, args := range [][]string{nil, {"--remove"}, {"--dry-run"}} {
		if err := os.Chtimes(settings, long, long); err != nil {
			t.Fatal(err)
		}
		stdout.Reset()
		if err := run.run(args); err != nil || stderr.Len() != 0 {
			t.Fatalf("%q: %v, %q", args, err, stderr.String())
		}
		info, err := os.Stat(settings)
		if err != nil {
			t.Fatal(err)
		}
		reread := strings.Contains(stdout.String(), "nemosh: Windows Terminal reads its settings again\n")
		if dryRun := len(args) > 0 && args[0] == "--dry-run"; dryRun == info.ModTime().After(long) || dryRun == reread {
			t.Errorf("%q: settings.json last written %v, said %q", args, info.ModTime(), stdout.String())
		}
		if got, _ := os.ReadFile(settings); string(got) != contents {
			t.Errorf("%q: settings.json became %q", args, got)
		}
	}
	run.terminals = func() []string { return nil }
	stdout.Reset()
	if err := run.run(nil); err != nil || !strings.Contains(stdout.String(), `lists "nemosh" once it starts again`) {
		t.Fatalf("with no Terminal running: %v, %q", err, stdout.String())
	}
}

// Every WindowsTerminal.exe the session may ask about is found with its path. On a machine with
// none running, CI's, there is nothing to find.
func TestRunningTerminals_findsEachWindowsTerminal(t *testing.T) {
	processes, err := proc.List()
	if err != nil {
		t.Skip(err)
	}
	found := runningTerminals()
	for _, process := range processes {
		if !strings.EqualFold(process.Name, "WindowsTerminal.exe") {
			continue
		}
		if path := proc.NewDetailCache().Lookup(process).Path; path != "" && !containsFold(found, path) {
			t.Errorf("pid %d, %s, is not among %q", process.PID, path, found)
		}
	}
	for _, path := range found {
		if !strings.EqualFold(filepath.Base(path), "WindowsTerminal.exe") {
			t.Errorf("%s is not a Windows Terminal", path)
		}
	}
}

func containsFold(list []string, s string) bool {
	for _, item := range list {
		if strings.EqualFold(item, s) {
			return true
		}
	}
	return false
}
