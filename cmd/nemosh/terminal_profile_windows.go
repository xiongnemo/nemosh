package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/xiongnemo/nemosh/internal/version"
	"golang.org/x/sys/windows"
)

// `nemosh --terminal-profile [--dry-run] [--remove] [--all-users]` gives Windows Terminal a
// profile that starts this nemosh, without editing the user's settings.json: it writes a JSON
// fragment, Terminal's way for a program to add one
// (https://learn.microsoft.com/windows/terminal/json-fragment-extensions), as Git for Windows adds
// Git Bash's. Every distribution reads the same folder -- the Store's and Windows 11's own, which
// are one package, the unpackaged one and the portable one, whose settings live beside it --
// LocalAppData's Microsoft\Windows Terminal\Fragments, or ProgramData's for every user. Measured
// on 2026-12-01: the portable 1.25 listed the profile, with this GUID, in the settings.json it
// wrote. Terminal reads fragments when it loads its settings, so a Terminal running is made to
// load them again; see terminal_reload_windows.go. --remove takes the fragment away, and Scoop's
// manifests run both, so installing nemosh is what adds the profile.
//
// A fragment can add a profile, not choose the default one: that is the user's, in Terminal's
// settings.

// terminalProfile is a fragment's folder, its profile's name, and the GUID Terminal gives a
// profile of that name from that folder: a version 5 UUID of the name in UTF-16LE, in the
// namespace of the folder's name, itself one in Terminal's namespace for fragments,
// {f65ddb7e-706b-4499-8a50-40313caf510a}. Written down rather than computed, since SHA-1 would
// bring crypto into every start; terminal_profile_windows_test.go computes them.
type terminalProfile struct{ folder, name, guid string }

// terminalProfileFor is the release's profile, or the nightly's, which is its own so that both
// can be installed and each removed without the other: Scoop's nemosh and nemosh-nightly.
func terminalProfileFor(release bool) terminalProfile {
	if release {
		return terminalProfile{"nemosh", "nemosh", "{408b06c3-03d1-5a0a-9bce-a63a033e4076}"}
	}
	return terminalProfile{"nemosh-nightly", "nemosh nightly", "{1d1ab3a3-ed0f-50f6-b4c3-4ad1f2ea17a9}"}
}

// terminalProfileRun is one --terminal-profile: where fragments go, what nemosh is, and what it says.
type terminalProfileRun struct {
	stdout, stderr io.Writer
	// folder is LocalAppData, or ProgramData for every user, as Terminal finds them.
	folder func(allUsers bool) (string, error)
	// executable is this nemosh, as it was started: Scoop's current, not the version behind it.
	executable func() (string, error)
	// release is a release build, whose version has no branch; any other build is a nightly's.
	release bool
	// asked is the file a session keeps its answer in (terminal_profile_offer_windows.go), which
	// a run by hand is: yes, and --remove no. --installer, Scoop's manifests' way, writes nothing
	// where it says no or own, and keeps nothing. Empty keeps nothing, as a session's own run does.
	asked string
	// terminals is the executable of each Windows Terminal running, whose settings.json is set to
	// be read again (terminal_reload_windows.go); nil reaches none.
	terminals func() []string
}

func (c command) terminalProfile(args []string) error {
	run := terminalProfileRun{stdout: c.stdout, stderr: c.stderr, folder: knownFragmentsBase, executable: os.Executable,
		release: releaseBuild(), asked: terminalProfileAskedFile(os.LookupEnv), terminals: runningTerminals}
	return run.run(args)
}

// terminalProfileAskedFile is where a session keeps its answer, from the environment, natively:
// $XDG_STATE_HOME/nemosh, or ~/.local/state/nemosh, under HOME or else USERPROFILE.
func terminalProfileAskedFile(lookup func(string) (string, bool)) string {
	home := migrateHome(lookup)
	if home == "" {
		return ""
	}
	return filepath.FromSlash(xdgBase(lookup, "XDG_STATE_HOME", home, ".local/state") + "/nemosh/" + terminalProfileAskedName)
}

// installerRefusal is why an installer adds no profile -- the user said no, or has one of their
// own -- and empty when it may.
func (t terminalProfileRun) installerRefusal() string {
	switch kept, _ := os.ReadFile(t.asked); strings.TrimSpace(string(kept)) {
	case "no":
		return "you said no; \"nemosh --terminal-profile\" adds it"
	case "own":
		return "a profile of yours starts nemosh"
	}
	return ""
}

// releaseBuild is whether this is a release, whose version has no branch, rather than a nightly.
func releaseBuild() bool { return !strings.Contains(version.Current().String(), "-") }

// knownFragmentsBase is the known folder Terminal looks under, whatever LOCALAPPDATA says. Not
// verified, so a folder not made yet is still named: Windows expands the %USERPROFILE% in the
// registry's User Shell Folders with this process's environment, and under a USERPROFILE of
// another directory, as the tests give theirs, LocalAppData is a folder there that nothing has
// made, which unverified failed as not found.
func knownFragmentsBase(allUsers bool) (string, error) {
	if allUsers {
		return windows.KnownFolderPath(windows.FOLDERID_ProgramData, windows.KF_FLAG_DONT_VERIFY)
	}
	return windows.KnownFolderPath(windows.FOLDERID_LocalAppData, windows.KF_FLAG_DONT_VERIFY)
}

func (t terminalProfileRun) run(args []string) error {
	var dryRun, remove, allUsers, installer bool
	for _, arg := range args {
		switch arg {
		case "--dry-run":
			dryRun = true
		case "--remove":
			remove = true
		case "--all-users":
			allUsers = true
		case "--installer":
			installer = true
		default:
			fmt.Fprintf(t.stderr, "nemosh: --terminal-profile takes --dry-run, --remove, --all-users and --installer, not %s\n", arg)
			return exitStatus(2)
		}
	}
	directory, path, err := t.fragmentPath(allUsers)
	if err != nil {
		fmt.Fprintf(t.stderr, "nemosh: --terminal-profile: %v\n", err)
		return exitStatus(1)
	}
	profile := terminalProfileFor(t.release)
	// A run by hand is the user's answer, kept once it is done.
	keep := func(answer string) {
		if t.asked != "" && !installer && !dryRun {
			rememberAsked(t.asked, answer)
		}
	}
	if remove {
		err := t.removeFragment(directory, path, dryRun)
		if err == nil {
			keep("no\n")
		}
		return err
	}
	if why := t.installerRefusal(); installer && t.asked != "" && why != "" {
		fmt.Fprintf(t.stdout, "nemosh: no Windows Terminal profile added: %s\n", why)
		return nil
	}
	executable, err := t.executable()
	if err != nil {
		fmt.Fprintf(t.stderr, "nemosh: --terminal-profile: %v\n", err)
		return exitStatus(1)
	}
	fragment := terminalFragmentJSON(profile, executable)
	if dryRun {
		fmt.Fprintf(t.stdout, "would write %s:\n%s", filepath.ToSlash(path), fragment)
		return nil
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		fmt.Fprintf(t.stderr, "nemosh: --terminal-profile: %v\n", err)
		return exitStatus(1)
	}
	if err := os.WriteFile(path, []byte(fragment), 0o644); err != nil {
		fmt.Fprintf(t.stderr, "nemosh: --terminal-profile: %v\n", err)
		return exitStatus(1)
	}
	keep("yes\n")
	fmt.Fprintf(t.stdout, "wrote %s\n", filepath.ToSlash(path))
	if t.reloadTerminals() {
		fmt.Fprintln(t.stdout, "nemosh: Windows Terminal reads its settings again")
	} else {
		fmt.Fprintf(t.stdout, "nemosh: Windows Terminal lists %q once it starts again\n", profile.name)
	}
	return nil
}

// fragmentPath is the folder nemosh's fragment goes in and the file, the user's or every user's.
func (t terminalProfileRun) fragmentPath(allUsers bool) (directory, path string, err error) {
	base, err := t.folder(allUsers)
	if err != nil {
		return "", "", err
	}
	directory = filepath.Join(base, "Microsoft", "Windows Terminal", "Fragments", terminalProfileFor(t.release).folder)
	return directory, filepath.Join(directory, "nemosh.json"), nil
}

// removeFragment removes the fragment and its folder, when that is left empty, and nothing above
// it. No fragment is nothing to do, not a failure, so an uninstall can always run it.
func (t terminalProfileRun) removeFragment(directory, path string, dryRun bool) error {
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintf(t.stdout, "nemosh: no Windows Terminal profile at %s\n", filepath.ToSlash(path))
		return nil
	}
	if dryRun {
		fmt.Fprintf(t.stdout, "would remove %s\n", filepath.ToSlash(path))
		return nil
	}
	if err := os.Remove(path); err != nil {
		fmt.Fprintf(t.stderr, "nemosh: --terminal-profile: %v\n", err)
		return exitStatus(1)
	}
	// os.Remove takes only an empty directory, so a file someone else put there keeps it.
	_ = os.Remove(directory)
	fmt.Fprintf(t.stdout, "removed %s\n", filepath.ToSlash(path))
	if t.reloadTerminals() {
		fmt.Fprintln(t.stdout, "nemosh: Windows Terminal reads its settings again")
	}
	return nil
}

// terminalFragmentJSON is the fragment, a profile starting nemosh as a login shell (-l, which
// reads /etc/profile and ~/.profile before ~/.nemoshrc) in the user's profile directory. The path
// is quoted only when it has to be, as Terminal's own profiles spell theirs.
func terminalFragmentJSON(profile terminalProfile, executable string) string {
	commandline := executable
	if strings.ContainsAny(commandline, " \t") {
		commandline = `"` + commandline + `"`
	}
	return "{\n  \"profiles\": [\n    {\n" +
		"      \"guid\": " + jsonString(profile.guid) + ",\n" +
		"      \"name\": " + jsonString(profile.name) + ",\n" +
		"      \"commandline\": " + jsonString(commandline+" -l") + ",\n" +
		"      \"startingDirectory\": \"%USERPROFILE%\"\n" +
		"    }\n  ]\n}\n"
}

// jsonString is s as a JSON string. encoding/json is not linked into nemosh, and a path needs
// only its backslashes, its quotes and any control character escaped.
func jsonString(s string) string {
	var quoted strings.Builder
	quoted.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			quoted.WriteByte('\\')
			quoted.WriteRune(r)
		case r < 0x20:
			fmt.Fprintf(&quoted, `\u%04x`, r)
		default:
			quoted.WriteRune(r)
		}
	}
	quoted.WriteByte('"')
	return quoted.String()
}
