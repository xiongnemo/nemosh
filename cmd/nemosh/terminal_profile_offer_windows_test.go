package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/xiongnemo/nemosh/internal/proc"
	"golang.org/x/sys/windows"
)

const offerRole = "NEMOSH_OFFER_ROLE"

// offerReport is what the offer's host saw. Console is set when it had none to itself.
type offerReport struct {
	Console string   `json:"console,omitempty"`
	Err     string   `json:"error,omitempty"`
	Screen  []string `json:"screen"`
}

// TestOfferHelper is the host, run in a console of its own.
func TestOfferHelper(t *testing.T) {
	if os.Getenv(offerRole) != "host" {
		t.Skip("a helper the offer test runs")
	}
	os.Exit(offerHost(os.Getenv("NEMOSH_OFFER_DIR"), os.Getenv("NEMOSH_OFFER_SHELL")))
}

// offerHost runs three sessions in its console, as Windows Terminal would, one after the other:
// the first answered n with a command typed straight after it, the second, in the same home,
// only the command, and the third, in a home of its own, Ctrl+C at the question and then the
// command.
func offerHost(dir, shellPath string) int {
	var report offerReport
	defer func() {
		written, _ := json.Marshal(report)
		_ = os.WriteFile(filepath.Join(dir, "report.json"), written, 0o644)
	}()
	// The host survives the Ctrl+C it sends, as the Ctrl-C test's does: processing turned on,
	// which a runner's step may pass on turned off, and the interrupt taken.
	_, _, _ = procSetConsoleCtrlHandler.Call(0, 0)
	signal.Notify(make(chan os.Signal, 4), os.Interrupt)
	if processes, err := consoleProcesses(); err != nil || len(processes) != 1 {
		report.Console = fmt.Sprintf("the host is not alone on a console of its own: %v %v", processes, err)
		return 0
	}
	input, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
	if err != nil {
		report.Console = "CONIN$: " + err.Error()
		return 0
	}
	output, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		report.Console = "CONOUT$: " + err.Error()
		return 0
	}
	for _, session := range []struct {
		home, typed, marker string
		interrupt           bool
	}{{"one", "n\r", "first", false}, {"one", "", "second", false}, {"two", "y\r", "third", true}} {
		home := filepath.Join(dir, session.home)
		shell := exec.Command(shellPath, "--norc", "-i")
		shell.Env = append(os.Environ(), "HOME="+home, "ENV=", "NEMOSH_SHELL_INTEGRATION=never", "WT_SESSION=x")
		shell.Stdin, shell.Stdout, shell.Stderr = input, output, output
		if err := shell.Start(); err != nil {
			report.Err = err.Error()
			return 0
		}
		exited := make(chan struct{})
		go func() { _ = shell.Wait(); close(exited) }()
		if session.interrupt {
			// Once the question is there, which is when the console is reading a line for it.
			// Ctrl+C as the console makes it, to everything on it: a key record written into the
			// input is only a 0x03 in the line, which the console echoes as ^C and reads on past.
			// The event does not end the read either, as Ctrl+C typed does, so the y typed after
			// it is read as the answer, and the interrupt is what has to say no.
			time.Sleep(time.Second)
			if err := windows.GenerateConsoleCtrlEvent(windows.CTRL_C_EVENT, 0); err != nil {
				report.Console = "GenerateConsoleCtrlEvent: " + err.Error()
				return 0
			}
			time.Sleep(300 * time.Millisecond)
		}
		typeIntoConsole(input, session.typed+fmt.Sprintf("echo >\"%s/%s\"\r", filepath.ToSlash(dir), session.marker))
		ran := awaitMarker(dir, session.marker, exited)
		typeIntoConsole(input, "exit\r")
		select {
		case <-exited:
		case <-time.After(10 * time.Second):
			_ = shell.Process.Kill()
			<-exited
		}
		if !ran {
			report.Err = "the line typed in the " + session.marker + " session never ran"
			break
		}
	}
	report.Screen = consoleRows(output)
	return 0
}

// In a real console the question comes before the first prompt, its answer is read from the
// console, and what is typed after the answer goes to the prompt; the next session asks nothing.
// Ctrl+C at the question is no, whatever was typed, and the interrupt is not the first command's.
func TestSession_offersAWindowsTerminalProfileOnce(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the shell and runs it in a console of its own")
	}
	run := terminalProfileRun{folder: knownFragmentsBase}
	for _, allUsers := range []bool{false, true} {
		if _, path, err := run.fragmentPath(allUsers); err == nil {
			if _, err := os.Stat(path); err == nil {
				t.Skipf("this machine has a nightly's profile already, %s, so a session asks nothing", path)
			}
		}
	}
	nemosh := buildCtrlCShell(t)
	dir := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	host := exec.CommandContext(ctx, self, "-test.run=^TestOfferHelper$")
	host.Env = append(os.Environ(), offerRole+"=host", "NEMOSH_OFFER_DIR="+dir, "NEMOSH_OFFER_SHELL="+nemosh)
	host.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE, HideWindow: true}
	if output, err := host.CombinedOutput(); err != nil {
		t.Fatalf("host: %v\n%s", err, output)
	}
	written, err := os.ReadFile(filepath.Join(dir, "report.json"))
	if err != nil {
		t.Fatalf("the host wrote no report: %v", err)
	}
	var report offerReport
	if err := json.Unmarshal(written, &report); err != nil {
		t.Fatalf("report %q: %v", written, err)
	}
	if report.Console != "" {
		t.Skipf("no console to run the shell in: %s", report.Console)
	}
	screen := strings.Join(report.Screen, "\n")
	if report.Err != "" {
		t.Fatalf("%s; the screen:\n%s", report.Err, screen)
	}
	joined := strings.Join(report.Screen, "")
	question := `add "nemosh nightly"? (asked only once) [y/N] `
	notAdded := `nemosh: not added; "nemosh --terminal-profile" adds it`
	if strings.Count(joined, question) != 2 || !strings.Contains(joined, question+"n") || strings.Count(joined, notAdded) != 2 ||
		!slices.ContainsFunc(report.Screen, func(row string) bool { return strings.HasPrefix(row, notAdded) }) {
		t.Errorf("want the question twice, once in each home, answered n and Ctrl+C; the screen:\n%s", screen)
	}
	if strings.Contains(joined, "wrote ") {
		t.Errorf("Ctrl+C and then y added the profile; the screen:\n%s", screen)
	}
	for _, home := range []string{"one", "two"} {
		if got := readOrEmptyFile(filepath.Join(dir, home, ".local", "state", "nemosh", "terminal-profile-asked")); got != "no\n" {
			t.Errorf("%s remembered %q, want no", home, got)
		}
	}
}

// offerIn is a session's offer of a Windows Terminal profile, with the home, the known folders
// and the variables a test gives it, and reply what is typed in answer; it answers what the
// session said, and where the known folders are.
func offerIn(t *testing.T, variables map[string]string, reply func() string) (string, string) {
	t.Helper()
	base := t.TempDir()
	var said bytes.Buffer
	offer := terminalProfileOffer{
		lookup: func(name string) (string, bool) { value, ok := variables[name]; return value, ok },
		native: func(path string) (string, bool) { return filepath.FromSlash(path), true },
		profile: terminalProfileRun{stdout: &said, stderr: &said, release: true,
			folder: func(allUsers bool) (string, error) {
				return filepath.Join(base, map[bool]string{false: "Local", true: "Data"}[allUsers]), nil
			},
			executable: func() (string, error) { return `C:\nemosh\nemosh.exe`, nil }},
		reply:  reply,
		stderr: &said,
	}
	offer.offer()
	return said.String(), base
}

func readOrEmptyFile(path string) string {
	contents, _ := os.ReadFile(path)
	return string(contents)
}

// A session in Windows Terminal with no profile for nemosh asks, once, whether to add one, and
// remembers that it asked in $XDG_STATE_HOME/nemosh, or ~/.local/state/nemosh, before the answer:
// yes writes the fragment --terminal-profile writes, and anything else says how to add it later.
// A second session asks nothing, whatever the answer was.
func TestTerminalProfileOffer_asksOnceInWindowsTerminal(t *testing.T) {
	for _, test := range []struct {
		reply, state string
		added        bool
		says         string
	}{
		{reply: "y\r\n", added: true, says: "wrote "},
		{reply: "yes\r\n", state: "XDG_STATE_HOME", added: true, says: "wrote "},
		{reply: "\r\n", says: `"nemosh --terminal-profile" adds it`},
		{reply: "ls\r\n", says: `"nemosh --terminal-profile" adds it`},
	} {
		home := t.TempDir()
		variables := map[string]string{"WT_SESSION": "x", "HOME": home}
		marker := filepath.Join(home, ".local", "state", "nemosh", "terminal-profile-asked")
		if test.state != "" {
			variables[test.state] = filepath.Join(home, "state")
			marker = filepath.Join(home, "state", "nemosh", "terminal-profile-asked")
		}
		asked := 0
		said, base := offerIn(t, variables, func() string {
			asked++
			if readOrEmptyFile(marker) == "" {
				t.Errorf("%q: asked before the asking was remembered", test.reply)
			}
			return test.reply
		})
		fragment := filepath.Join(base, "Local", "Microsoft", "Windows Terminal", "Fragments", "nemosh", "nemosh.json")
		_, err := os.Stat(fragment)
		if asked != 1 || !strings.HasPrefix(said, `nemosh: Windows Terminal has no profile for nemosh; add "nemosh"? (asked only once) [y/N] `) ||
			!strings.Contains(said, test.says) || (err == nil) != test.added {
			t.Fatalf("%q: asked %d times, said %q, fragment %v", test.reply, asked, said, err)
		}
		if got := readOrEmptyFile(marker); got == "" {
			t.Fatalf("%q: the asking is not remembered at %s", test.reply, marker)
		}
		again, _ := offerIn(t, variables, func() string { t.Fatalf("%q: asked again", test.reply); return "" })
		if again != "" {
			t.Fatalf("%q: the second session said %q", test.reply, again)
		}
	}
}

// Ctrl+C ends the console's read with nothing, before the interrupt has reached the shell, so a
// reply with no Enter waits for it, and is no; one with Enter only takes one already there.
func TestTerminalProfileOffer_waitsForTheInterruptOfAReadCtrlCEnded(t *testing.T) {
	for _, test := range []struct {
		reply   string
		waited  bool
		pending bool
		says    string
	}{
		{reply: "", waited: true, pending: true, says: "\nnemosh: not added"},
		{reply: "y\r\n", waited: false, pending: true, says: "y"},
		{reply: "y\r\n", waited: false, pending: false, says: "wrote "},
	} {
		home := t.TempDir()
		var said bytes.Buffer
		var asked []bool
		offer := terminalProfileOffer{
			lookup: func(name string) (string, bool) {
				value, ok := map[string]string{"WT_SESSION": "x", "HOME": home}[name]
				return value, ok
			},
			native: func(path string) (string, bool) { return filepath.FromSlash(path), true },
			profile: terminalProfileRun{stdout: &said, stderr: &said, release: true,
				folder:     func(bool) (string, error) { return filepath.Join(home, "known"), nil },
				executable: func() (string, error) { return `C:\nemosh\nemosh.exe`, nil }},
			reply:       func() string { return test.reply },
			interrupted: func(wait bool) bool { asked = append(asked, wait); return test.pending },
			stderr:      &said,
		}
		offer.offer()
		if len(asked) != 1 || asked[0] != test.waited || !strings.Contains(said.String(), test.says) ||
			strings.Contains(said.String(), "wrote ") == test.pending {
			t.Errorf("%q, pending %v: asked %v, said %q", test.reply, test.pending, asked, said.String())
		}
	}
}

// A profile someone wrote into settings.json themselves has a GUID of their own, so it is known
// by what started the session: Windows Terminal itself, straight above this nemosh, or above a
// Scoop shim -- a nemosh.exe too -- or a nemosh it was typed in. A nemosh run from PowerShell's
// tab was not started by a profile of nemosh's, and a parent whose pid was used again, started
// after its child, is not the parent. The list has no entry for this nemosh, as proc.List has
// none for its caller: the first version looked itself up in it, passed a test that put it
// there, and in a real Terminal asked a profile of the user's anyway.
func TestStartedByWindowsTerminal(t *testing.T) {
	at := func(minute int) time.Time { return time.Date(2026, 12, 1, 9, minute, 0, 0, time.UTC) }
	for _, test := range []struct {
		name  string
		above []proc.Process
		want  bool
	}{
		{"a profile running nemosh", []proc.Process{{PID: 8, Name: "WindowsTerminal.exe", Created: at(1)}}, true},
		{"a profile running Scoop's shim", []proc.Process{
			{PID: 12, PPID: 8, Name: "nemosh.exe", Created: at(2)},
			{PID: 8, Name: "WindowsTerminal.exe", Created: at(1)}}, true},
		{"a nemosh typed in PowerShell's tab", []proc.Process{
			{PID: 12, PPID: 8, Name: "pwsh.exe", Created: at(2)},
			{PID: 8, Name: "WindowsTerminal.exe", Created: at(1)}}, false},
		{"a parent's pid used again", []proc.Process{{PID: 8, Name: "WindowsTerminal.exe", Created: at(9)}}, false},
		{"no parent", nil, false},
	} {
		parent := 3
		if len(test.above) > 0 {
			parent = test.above[0].PID
		}
		if got := startedByWindowsTerminal(test.above, parent, at(3)); got != test.want {
			t.Errorf("%s: %v, want %v", test.name, got, test.want)
		}
	}
}

// A session a profile of the user's started, beside which an install has added nemosh's -- the
// user never said yes to it -- takes the installed one away, the user's fragment, and says so once;
// it is kept as own, which an install respects. Every user's fragment is left, which only an
// administrator can remove.
func TestTerminalProfileOffer_removesWhatAnInstallAddedBesideTheUsersOwn(t *testing.T) {
	home, base := t.TempDir(), t.TempDir()
	fragment := filepath.Join(base, "Local", "Microsoft", "Windows Terminal", "Fragments", "nemosh", "nemosh.json")
	if err := os.MkdirAll(filepath.Dir(fragment), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fragment, []byte(`{"profiles": []}`), 0o644); err != nil {
		t.Fatal(err)
	}
	// The Terminal running, unpackaged, which reads its settings again and drops the profile.
	settings := filepath.Join(base, "Local", "Microsoft", "Windows Terminal", "settings.json")
	long := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.WriteFile(settings, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(settings, long, long); err != nil {
		t.Fatal(err)
	}
	var said bytes.Buffer
	offer := terminalProfileOffer{
		lookup: func(name string) (string, bool) {
			value, ok := map[string]string{"WT_SESSION": "x", "HOME": home, "WT_PROFILE_ID": "{11451412-4c18-5bf7-9570-28bf29888428}"}[name]
			return value, ok
		},
		native: func(path string) (string, bool) { return filepath.FromSlash(path), true },
		profile: terminalProfileRun{stdout: &said, stderr: &said, release: true,
			folder: func(allUsers bool) (string, error) {
				return filepath.Join(base, map[bool]string{false: "Local", true: "Data"}[allUsers]), nil
			},
			executable: func() (string, error) { return `C:\nemosh\nemosh.exe`, nil },
			terminals:  func() []string { return []string{filepath.Join(t.TempDir(), "WindowsTerminal.exe")} }},
		startedByProfile: func() bool { return true },
		reply:            func() string { t.Fatal("asked"); return "" },
		stderr:           &said,
	}
	offer.offer()
	asked := filepath.Join(home, ".local", "state", "nemosh", "terminal-profile-asked")
	if _, err := os.Stat(fragment); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the installed fragment is still there: %v", err)
	}
	if want := `nemosh: a profile of yours starts nemosh, so the "nemosh" an install added is taken away;`; !strings.HasPrefix(said.String(), want) ||
		strings.Count(said.String(), "\n") != 1 || readOrEmptyFile(asked) != "own\n" {
		t.Errorf("said %q, kept %q", said.String(), readOrEmptyFile(asked))
	}
	if info, err := os.Stat(settings); err != nil || !info.ModTime().After(long) {
		t.Errorf("the running Terminal's settings.json was not set to be read again: %v", err)
	}
}

// Nothing is asked outside Windows Terminal, or without a home to remember it in, which would
// ask at every start, and nothing is remembered either. A profile there already -- the session
// started by nemosh's, named by WT_PROFILE_ID, or a fragment, the user's or every user's -- is
// not asked about, and is remembered as present; and once anything is remembered, the fragments'
// folders, which load shell32 to find, are not even looked for.
func TestTerminalProfileOffer_asksNothingWhereThereIsNothingToAsk(t *testing.T) {
	never := func() string { t.Fatal("asked"); return "" }
	for _, test := range []struct {
		name      string
		terminal  bool
		home      bool
		profileID string
		fragment  string
		byProfile bool
		remember  string
	}{
		{name: "outside Windows Terminal", home: true},
		{name: "without a home", terminal: true},
		{name: "from nemosh's profile", terminal: true, home: true, profileID: "{408B06C3-03D1-5A0A-9BCE-A63A033E4076}", remember: "present\n"},
		{name: "from a profile of the user's", terminal: true, home: true, profileID: "{11451412-4c18-5bf7-9570-28bf29888428}", byProfile: true, remember: "own\n"},
		{name: "from a profile of the user's, every user's fragment there", terminal: true, home: true, byProfile: true, fragment: "Data", remember: "own\n"},
		{name: "with the user's fragment", terminal: true, home: true, fragment: "Local", remember: "present\n"},
		{name: "with every user's fragment", terminal: true, home: true, fragment: "Data", remember: "present\n"},
	} {
		home, base := t.TempDir(), t.TempDir()
		variables := map[string]string{}
		if test.terminal {
			variables["WT_SESSION"] = "x"
		}
		if test.home {
			variables["HOME"] = home
		}
		if test.profileID != "" {
			variables["WT_PROFILE_ID"] = test.profileID
		}
		if test.fragment != "" {
			fragment := filepath.Join(base, test.fragment, "Microsoft", "Windows Terminal", "Fragments", "nemosh", "nemosh.json")
			if err := os.MkdirAll(filepath.Dir(fragment), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(fragment, []byte(`{"profiles": []}`), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		looked := 0
		var said bytes.Buffer
		offer := terminalProfileOffer{
			lookup: func(name string) (string, bool) { value, ok := variables[name]; return value, ok },
			native: func(path string) (string, bool) { return filepath.FromSlash(path), true },
			profile: terminalProfileRun{stdout: &said, stderr: &said, release: true,
				folder: func(allUsers bool) (string, error) {
					looked++
					return filepath.Join(base, map[bool]string{false: "Local", true: "Data"}[allUsers]), nil
				},
				executable: func() (string, error) { return `C:\nemosh\nemosh.exe`, nil }},
			startedByProfile: func() bool { return test.byProfile },
			reply:            never, stderr: &said,
		}
		offer.offer()
		asked := filepath.Join(home, ".local", "state", "nemosh", "terminal-profile-asked")
		if said.Len() != 0 || readOrEmptyFile(asked) != test.remember {
			t.Errorf("%s: said %q, remembered %q, want %q", test.name, said.String(), readOrEmptyFile(asked), test.remember)
		}
		if test.remember == "" {
			if entries, _ := os.ReadDir(home); len(entries) != 0 {
				t.Errorf("%s: remembered in %s: %v", test.name, home, entries)
			}
			continue
		}
		looked = 0
		offer.offer()
		if looked != 0 || said.Len() != 0 {
			t.Errorf("%s: the next session looked for the fragments %d times, and said %q", test.name, looked, said.String())
		}
	}
}
