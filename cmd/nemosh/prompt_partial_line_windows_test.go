//go:build windows

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// Where the prompt starts after a command that left its line unfinished, which only a real
// console can say: a program killed mid-line, or `printf abc`, left the next prompt after what
// was there, `>>> P> ` and `abcP> `. A host in a hidden console of its own runs this shell there,
// types three such commands -- one with the mark as it comes, one with PROMPT_EOL_MARK empty, one
// with NEMOSH_PROMPT_SP=off -- and reports the screen's rows. Nothing reaches the console this test
// runs in.

const partialLineRole = "NEMOSH_PARTIAL_ROLE"

// partialLineReport is what the host saw. Console is set when it had none to itself.
type partialLineReport struct {
	Console string   `json:"console,omitempty"`
	Err     string   `json:"error,omitempty"`
	Screen  []string `json:"screen"`
}

// TestPartialLineHelper is the host, run in a console of its own.
func TestPartialLineHelper(t *testing.T) {
	if os.Getenv(partialLineRole) != "host" {
		t.Skip("a helper the partial line test runs")
	}
	os.Exit(partialLineHost(os.Getenv("NEMOSH_PARTIAL_DIR"), os.Getenv("NEMOSH_PARTIAL_SHELL")))
}

func partialLineHost(dir, shellPath string) int {
	var report partialLineReport
	defer func() {
		written, _ := json.Marshal(report)
		_ = os.WriteFile(filepath.Join(dir, "report.json"), written, 0o644)
	}()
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
	shell := exec.Command(shellPath, "--norc", "-i")
	shell.Env = append(os.Environ(), "HOME="+dir, "ENV=", "NEMOSH_SHELL_INTEGRATION=never")
	shell.Stdin, shell.Stdout, shell.Stderr = input, output, output
	if err := shell.Start(); err != nil {
		report.Err = err.Error()
		return 0
	}
	exited := make(chan struct{})
	go func() { _ = shell.Wait(); close(exited) }()
	defer func() {
		typeIntoConsole(input, "exit\r")
		select {
		case <-exited:
		case <-time.After(10 * time.Second):
			_ = shell.Process.Kill()
			<-exited
		}
	}()
	for _, line := range []string{"PS1='P> '", "printf abc", "PROMPT_EOL_MARK=; printf def", "NEMOSH_PROMPT_SP=off; printf ghi"} {
		typeIntoConsole(input, line+"\r")
		time.Sleep(400 * time.Millisecond)
	}
	typeIntoConsole(input, fmt.Sprintf("echo >\"%s/done\"\r", filepath.ToSlash(dir)))
	if !awaitMarker(dir, "done", exited) {
		report.Err = "the last line never ran"
		return 0
	}
	time.Sleep(300 * time.Millisecond)
	report.Screen = consoleRows(output)
	return 0
}

// A line a command left unfinished is ended with a mark before the prompt, zsh's PROMPT_SP:
// the mark is a reversed %, PROMPT_EOL_MARK empty leaves only the line feed, and
// NEMOSH_PROMPT_SP=off leaves the prompt where the cursor is, as bash does.
func TestSession_endsALineLeftUnfinishedBeforeThePrompt(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the shell and runs it in a console of its own")
	}
	nemosh := buildCtrlCShell(t)
	dir := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	host := exec.CommandContext(ctx, self, "-test.run=^TestPartialLineHelper$")
	host.Env = append(os.Environ(), partialLineRole+"=host", "NEMOSH_PARTIAL_DIR="+dir, "NEMOSH_PARTIAL_SHELL="+nemosh)
	host.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE, HideWindow: true}
	if output, err := host.CombinedOutput(); err != nil {
		t.Fatalf("host: %v\n%s", err, output)
	}
	written, err := os.ReadFile(filepath.Join(dir, "report.json"))
	if err != nil {
		t.Fatalf("the host wrote no report: %v", err)
	}
	var report partialLineReport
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
	for _, want := range [][]string{
		{"abc%", "P> PROMPT_EOL_MARK=; printf def"},
		{"def", "P> NEMOSH_PROMPT_SP=off; printf ghi"},
	} {
		index := slices.Index(report.Screen, want[0])
		if index < 0 || index+1 >= len(report.Screen) || report.Screen[index+1] != want[1] {
			t.Errorf("want the rows %q; the screen:\n%s", want, screen)
		}
	}
	// Switched off, the next line is typed on ghi's row. (And over the prompt: the editor draws
	// the line from the prompt's width as if the prompt began the row, which is why ending the
	// line is the default.)
	if !slices.ContainsFunc(report.Screen, func(row string) bool { return strings.HasPrefix(row, "ghi") && len(row) > len("ghi") }) {
		t.Errorf("with NEMOSH_PROMPT_SP=off the prompt after printf ghi began a row of its own; the screen:\n%s", screen)
	}
}
