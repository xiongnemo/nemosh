package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

// terminalProfileIn runs --terminal-profile with its known folder at a temporary directory, as
// if nemosh were the executable named, and answers the folder, stdout, stderr and the error.
func terminalProfileIn(t *testing.T, release bool, executable string, args ...string) (string, string, string, error) {
	t.Helper()
	base := t.TempDir()
	var stdout, stderr bytes.Buffer
	run := terminalProfileRun{
		stdout: &stdout, stderr: &stderr, release: release,
		folder: func(allUsers bool) (string, error) {
			if allUsers {
				return filepath.Join(base, "ProgramData"), nil
			}
			return filepath.Join(base, "LocalAppData"), nil
		},
		executable: func() (string, error) { return executable, nil },
	}
	err := run.run(args)
	return base, stdout.String(), stderr.String(), err
}

// terminalFragment is what Windows Terminal reads of a fragment: a list of profiles.
type terminalFragment struct {
	Profiles []map[string]string `json:"profiles"`
}

func readTerminalFragment(t *testing.T, path string) terminalFragment {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var fragment terminalFragment
	decoder := json.NewDecoder(bytes.NewReader(contents))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&fragment); err != nil {
		t.Fatalf("%s is not the JSON Windows Terminal reads: %v\n%s", path, err, contents)
	}
	return fragment
}

// `nemosh --terminal-profile` writes a JSON fragment where every Windows Terminal reads one --
// Store, Windows 11's own, unpackaged and portable alike read LocalAppData's Fragments -- with one
// profile that starts this nemosh as a login shell, quoted when its path has a space. The GUID is
// the one Terminal would compute for the fragment's folder and the profile's name.
func TestTerminalProfile_writesAFragmentEveryWindowsTerminalReads(t *testing.T) {
	for _, test := range []struct {
		release              bool
		executable, folder   string
		name, guid, starting string
	}{
		{true, `C:\Users\a b\scoop\apps\nemosh\current\nemosh.exe`, "nemosh", "nemosh", "{408b06c3-03d1-5a0a-9bce-a63a033e4076}", `"C:\Users\a b\scoop\apps\nemosh\current\nemosh.exe" -l`},
		{false, `C:\Users\nemo\scoop\apps\nemosh-nightly\current\nemosh.exe`, "nemosh-nightly", "nemosh nightly", "{1d1ab3a3-ed0f-50f6-b4c3-4ad1f2ea17a9}", `C:\Users\nemo\scoop\apps\nemosh-nightly\current\nemosh.exe -l`},
	} {
		base, stdout, stderr, err := terminalProfileIn(t, test.release, test.executable)
		path := filepath.Join(base, "LocalAppData", "Microsoft", "Windows Terminal", "Fragments", test.folder, "nemosh.json")
		if err != nil || stderr != "" || !strings.Contains(stdout, filepath.ToSlash(path)) {
			t.Fatalf("release %v: %q, %q, %v", test.release, stdout, stderr, err)
		}
		fragment := readTerminalFragment(t, path)
		want := map[string]string{"guid": test.guid, "name": test.name, "commandline": test.starting, "startingDirectory": "%USERPROFILE%"}
		if len(fragment.Profiles) != 1 || !sameStrings(fragment.Profiles[0], want) {
			t.Fatalf("release %v: %v, want %v", test.release, fragment.Profiles, want)
		}
	}
}

// The GUIDs are written down, so that a start does not link SHA-1; they are the ones Terminal
// computes, by the recipe its documentation gives and checks against Git Bash's.
func TestTerminalProfile_guidsAreTheOnesTerminalComputes(t *testing.T) {
	const fragments = "f65ddb7e-706b-4499-8a50-40313caf510a"
	if got := terminalGUID(terminalGUID(fragments, "Git"), "Git Bash"); got != "2ece5bfe-50ed-5f3a-ab87-5cd4baafed2b" {
		t.Fatalf("the documentation's example: %s", got)
	}
	for _, release := range []bool{true, false} {
		profile := terminalProfileFor(release)
		if want := "{" + terminalGUID(terminalGUID(fragments, profile.folder), profile.name) + "}"; profile.guid != want {
			t.Errorf("%s in %s: %s, want %s", profile.name, profile.folder, profile.guid, want)
		}
	}
}

// terminalGUID is a version 5 UUID of name, in UTF-16LE, in namespace, as Terminal makes one.
func terminalGUID(namespace, name string) string {
	space, err := hex.DecodeString(strings.ReplaceAll(namespace, "-", ""))
	if err != nil {
		panic(err)
	}
	data := append([]byte{}, space...)
	for _, unit := range utf16.Encode([]rune(name)) {
		data = append(data, byte(unit), byte(unit>>8))
	}
	sum := sha1.Sum(data)
	sum[6] = sum[6]&0x0f | 0x50
	sum[8] = sum[8]&0x3f | 0x80
	text := hex.EncodeToString(sum[:16])
	return text[:8] + "-" + text[8:12] + "-" + text[12:16] + "-" + text[16:20] + "-" + text[20:]
}

// --dry-run prints the fragment and where it would go, and writes nothing; --all-users puts it
// in ProgramData's Fragments, which Terminal reads for everyone.
func TestTerminalProfile_dryRunWritesNothing(t *testing.T) {
	base, stdout, stderr, err := terminalProfileIn(t, true, `C:\nemosh\nemosh.exe`, "--dry-run", "--all-users")
	path := filepath.Join(base, "ProgramData", "Microsoft", "Windows Terminal", "Fragments", "nemosh", "nemosh.json")
	if err != nil || stderr != "" || !strings.HasPrefix(stdout, "would write "+filepath.ToSlash(path)+":\n{") ||
		!strings.Contains(stdout, `"commandline": "C:\\nemosh\\nemosh.exe -l"`) {
		t.Fatalf("%q, %q, %v", stdout, stderr, err)
	}
	if entries, err := os.ReadDir(base); err != nil || len(entries) != 0 {
		t.Fatalf("--dry-run wrote %v, %v", entries, err)
	}
}

// --remove takes the fragment and the folder nemosh made for it, and leaves a fragment of anyone
// else's; with nothing there it says so and succeeds, so that an uninstall can always run it.
func TestTerminalProfile_removeTakesOnlyItsOwn(t *testing.T) {
	base := t.TempDir()
	var stdout, stderr bytes.Buffer
	run := terminalProfileRun{stdout: &stdout, stderr: &stderr, release: true,
		folder:     func(bool) (string, error) { return base, nil },
		executable: func() (string, error) { return `C:\nemosh\nemosh.exe`, nil }}
	fragments := filepath.Join(base, "Microsoft", "Windows Terminal", "Fragments")
	other := filepath.Join(fragments, "Git", "git-bash.json")
	if err := os.MkdirAll(filepath.Dir(other), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte(`{"profiles": []}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run.run(nil); err != nil {
		t.Fatalf("writing: %v, %q", err, stderr.String())
	}
	stdout.Reset()
	if err := run.run([]string{"--remove"}); err != nil || stderr.Len() != 0 || !strings.HasPrefix(stdout.String(), "removed ") {
		t.Fatalf("--remove: %v, %q, %q", err, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(filepath.Join(fragments, "nemosh")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("nemosh's folder is still there: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("Git's fragment went too: %v", err)
	}
	stdout.Reset()
	if err := run.run([]string{"--remove"}); err != nil || !strings.Contains(stdout.String(), "no Windows Terminal profile at ") {
		t.Fatalf("--remove again: %v, %q", err, stdout.String())
	}
}

// Anything else is refused before anything is looked at, and `nemosh --terminal-profile` is the
// option, reached ahead of the shell's own, which would call it invalid.
func TestTerminalProfile_refusesWhatItDoesNotTake(t *testing.T) {
	base, _, stderr, err := terminalProfileIn(t, true, `C:\nemosh\nemosh.exe`, "--force")
	var status exitStatus
	if !errors.As(err, &status) || status != 2 || !strings.Contains(stderr, "not --force") {
		t.Fatalf("--force: %q, %v", stderr, err)
	}
	if entries, _ := os.ReadDir(base); len(entries) != 0 {
		t.Fatalf("--force wrote %v", entries)
	}
	var stdout, viaRun bytes.Buffer
	cmd := command{stdin: strings.NewReader(""), stdout: &stdout, stderr: &viaRun}
	err = cmd.run(t.Context(), []string{"nemosh", "--terminal-profile", "--force"})
	if !errors.As(err, &status) || status != 2 || !strings.Contains(viaRun.String(), "--terminal-profile takes ") {
		t.Fatalf("nemosh --terminal-profile --force: %q, %v", viaRun.String(), err)
	}
}

func sameStrings(got, want map[string]string) bool {
	if len(got) != len(want) {
		return false
	}
	for key, value := range want {
		if got[key] != value {
			return false
		}
	}
	return true
}
