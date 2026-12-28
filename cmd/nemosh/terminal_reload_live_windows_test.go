package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// terminalUnderTest names the WindowsTerminal.exe of a portable Windows Terminal to start, which
// product.yml's terminal job downloads; anywhere else the test skips, since it starts a Terminal
// and a developer's own is running.
const terminalUnderTest = "NEMOSH_TERMINAL_UNDER_TEST"

// A Terminal that is running lists the profile at once, without starting again: the user's had
// been running for three days, and the profile an update added was in no new window, which is the
// same process. The Terminal is a copy of the one named, portable, its settings beside it and
// read with this run's USERPROFILE, so the fragment nemosh writes in its own LocalAppData is the
// one it reads. Terminal writes a profile's entry into its settings.json when it first loads a
// fragment's, and it loaded its settings when it started, before there was one; the fragment
// written alone is not listed in three seconds, and `nemosh --terminal-profile`, which also sets
// the time, has it listed. Measured on the runner, 2026-12-01: the run took 1.94 seconds without
// the control. Without LocalAppData it wrote no settings at all.
func TestTerminalProfile_aRunningTerminalLoadsItAtOnce(t *testing.T) {
	directory, settings := portableTerminal(t)
	terminal := exec.Command(filepath.Join(directory, "WindowsTerminal.exe"))
	if err := terminal.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- terminal.Wait() }()
	t.Cleanup(func() {
		_ = exec.Command("taskkill", "/T", "/F", "/PID", fmt.Sprint(terminal.Process.Pid)).Run()
		<-exited
	})
	profile := terminalProfileFor(releaseBuild())
	listed := func() string { contents, _ := os.ReadFile(settings); return string(contents) }
	if !settled(settings, 90*time.Second) {
		state := "still running"
		select {
		case err := <-exited:
			state = fmt.Sprintf("ended: %v", err)
			exited <- err
		default:
		}
		entries, _ := os.ReadDir(filepath.Dir(settings))
		t.Fatalf("Windows Terminal, %s, wrote no settings.json of its own in 90 seconds; its settings folder holds %v", state, entries)
	}
	if strings.Contains(listed(), `"`+profile.name+`"`) {
		t.Fatalf("listed %q before there was a fragment:\n%s", profile.name, listed())
	}
	// The control: the fragment written and no Terminal reached is not listed, so what lists it
	// next is the time set, and not a load of Terminal's own.
	alone := terminalProfileRun{stdout: io.Discard, stderr: io.Discard, folder: knownFragmentsBase,
		executable: os.Executable, release: releaseBuild()}
	if err := alone.run(nil); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * time.Second)
	if strings.Contains(listed(), `"`+profile.name+`"`) {
		t.Fatalf("listed %q with settings.json left alone, so a time set would prove nothing:\n%s", profile.name, listed())
	}

	var stdout, stderr bytes.Buffer
	if err := (command{stdout: &stdout, stderr: &stderr}).terminalProfile(nil); err != nil ||
		!strings.Contains(stdout.String(), "nemosh: Windows Terminal reads its settings again\n") {
		t.Fatalf("nemosh --terminal-profile: %v, %q, %q", err, stdout.String(), stderr.String())
	}
	deadline := time.Now().Add(30 * time.Second)
	for !strings.Contains(listed(), `"`+profile.name+`"`) {
		if time.Now().After(deadline) {
			t.Fatalf("a running Windows Terminal did not load %q in 30 seconds; its settings.json:\n%s", profile.name, listed())
		}
		time.Sleep(200 * time.Millisecond)
	}
	stdout.Reset()
	if err := (command{stdout: &stdout, stderr: &stderr}).terminalProfile([]string{"--remove"}); err != nil ||
		!strings.Contains(stdout.String(), "nemosh: Windows Terminal reads its settings again\n") {
		t.Fatalf("nemosh --terminal-profile --remove: %v, %q, %q", err, stdout.String(), stderr.String())
	}
}

// portableTerminal is a copy of the Terminal under test, its settings beside it, and the path of
// its settings.json, not yet written.
func portableTerminal(t *testing.T) (directory, settings string) {
	t.Helper()
	source := os.Getenv(terminalUnderTest)
	if source == "" {
		t.Skip(terminalUnderTest + " names no Windows Terminal to start; product.yml's terminal job sets it")
	}
	directory = filepath.Join(t.TempDir(), "terminal")
	if err := os.CopyFS(directory, os.DirFS(filepath.Dir(source))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, ".portable"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	// The folder a portable Terminal keeps its settings in, made as the one measured by hand was.
	settings = filepath.Join(directory, "settings", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	// And LocalAppData, which every machine has and this run's USERPROFILE, a directory of its
	// own, has not: Terminal asks for it as a known folder that must be there, and without it
	// loaded no settings, writing none in 90 seconds on the runner.
	localAppData, err := knownFragmentsBase(false)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(localAppData, 0o755); err != nil {
		t.Fatal(err)
	}
	return directory, settings
}

// settled is whether path came to exist and then went a second unwritten, within limit: Terminal
// writes its settings.json and state.json as it starts, and a time set while it is still writing
// proves nothing.
func settled(path string, limit time.Duration) bool {
	deadline := time.Now().Add(limit)
	var last time.Time
	steady := 0
	for time.Now().Before(deadline) {
		time.Sleep(250 * time.Millisecond)
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		if info.ModTime().Equal(last) {
			steady++
		} else {
			last, steady = info.ModTime(), 0
		}
		if steady >= 4 {
			return true
		}
	}
	return false
}
