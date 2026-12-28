//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Text copied and pasted in a Windows Terminal that is running, with the clipboard and the keys a
// person has: the console tests in paste_console_windows_test.go say what a terminal sends, and
// here Terminal sends it. It takes the desktop's clipboard and keyboard, so it runs in product.yml's
// terminal job and nowhere else.

var (
	liveUser32           = windows.NewLazySystemDLL("user32.dll")
	procSendInput        = liveUser32.NewProc("SendInput")
	procMapVirtualKey    = liveUser32.NewProc("MapVirtualKeyW")
	procFindWindow       = liveUser32.NewProc("FindWindowW")
	procForegroundWindow = liveUser32.NewProc("GetForegroundWindow")
	procSetForeground    = liveUser32.NewProc("SetForegroundWindow")
)

const (
	virtualShift   = 0x10
	virtualControl = 0x11
	virtualAlt     = 0x12
	virtualEnter   = 0x0d
)

// keyboardInput is an INPUT holding a KEYBDINPUT, the union in it as long as its longest member.
type keyboardInput struct {
	kind uint32
	key  struct {
		virtual, scan uint16
		flags, time   uint32
		extra         uintptr
	}
	_ [8]byte
}

// liveTerminal is a Windows Terminal running one command.
type liveTerminal struct {
	t      *testing.T
	window uintptr
	exited chan error
}

// startLiveTerminal runs commandLine in a Terminal of its own, in directory, and has it in front.
func startLiveTerminal(t *testing.T, commandLine, directory string) *liveTerminal {
	t.Helper()
	folder, settings := portableTerminal(t)
	const profile = "{6b1f3a52-7f0e-4c36-9d5c-0d8f6f4c1a11}"
	written, err := json.Marshal(map[string]any{
		// Terminal asks before it pastes several lines, or more than 5 KiB.
		"warning.multiLinePaste": "never", "warning.largePaste": false, "warning.confirmCloseAllTabs": false,
		"initialCols": 100, "initialRows": 30, "defaultProfile": profile,
		"profiles": map[string]any{"list": []any{map[string]any{
			"guid": profile, "name": "paste", "commandline": commandLine, "startingDirectory": directory, "closeOnExit": "always",
			// The test's HOME, which reading the environment afresh from the registry would lose.
			"compatibility.reloadEnvironmentVariables": false,
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, written, 0o644); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(filepath.Join(folder, "WindowsTerminal.exe"))
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	terminal := &liveTerminal{t: t, exited: make(chan error, 1)}
	go func() { terminal.exited <- command.Wait() }()
	t.Cleanup(func() {
		if t.Failed() {
			terminal.photograph()
		}
		_ = exec.Command("taskkill", "/T", "/F", "/PID", fmt.Sprint(command.Process.Pid)).Run()
		<-terminal.exited
	})
	class, _ := windows.UTF16PtrFromString("CASCADIA_HOSTING_WINDOW_CLASS")
	for deadline := time.Now().Add(60 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		terminal.window, _, _ = procFindWindow.Call(uintptr(unsafe.Pointer(class)), 0)
		if front, _, _ := procForegroundWindow.Call(); terminal.window != 0 && front == terminal.window {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("Windows Terminal's window, %#x, did not come to the front in 60 seconds", terminal.window)
		}
		if terminal.window != 0 {
			// Windows lets a process that had the last key put a window in front.
			terminal.press(virtualAlt)
			_, _, _ = procSetForeground.Call(terminal.window)
		}
	}
	return terminal
}

// press presses the keys together, the first of them first, and lets them go.
func (l *liveTerminal) press(keys ...uint16) {
	l.t.Helper()
	inputs := make([]keyboardInput, 0, 2*len(keys))
	add := func(virtual uint16, flags uint32) {
		scan, _, _ := procMapVirtualKey.Call(uintptr(virtual), 0)
		input := keyboardInput{kind: 1}
		input.key.virtual, input.key.scan, input.key.flags = virtual, uint16(scan), flags
		inputs = append(inputs, input)
	}
	for _, key := range keys {
		add(key, 0)
	}
	for index := len(keys) - 1; index >= 0; index-- {
		add(keys[index], 2)
	}
	sent, _, err := procSendInput.Call(uintptr(len(inputs)), uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(inputs[0]))
	if int(sent) != len(inputs) {
		l.t.Fatalf("SendInput took %d of %d keys: %v", sent, len(inputs), err)
	}
	time.Sleep(300 * time.Millisecond)
}

// ended waits for the command to end, and Terminal with it.
func (l *liveTerminal) ended() {
	l.t.Helper()
	select {
	case err := <-l.exited:
		l.exited <- err
	case <-time.After(30 * time.Second):
		l.t.Fatal("the command, and Windows Terminal with it, did not end in 30 seconds")
	}
}

// photograph keeps what the desktop showed, where the job uploads it from.
func (l *liveTerminal) photograph() {
	folder := os.Getenv("NEMOSH_TERMINAL_PICTURES")
	if folder == "" {
		return
	}
	name := strings.NewReplacer("/", "-", " ", "-", ",", "").Replace(l.t.Name()) + ".png"
	output, err := exec.Command("powershell", "-NoProfile", "-Command", `Add-Type -AssemblyName System.Windows.Forms, System.Drawing
$area = [Windows.Forms.SystemInformation]::VirtualScreen
$picture = New-Object Drawing.Bitmap $area.Width, $area.Height
[Drawing.Graphics]::FromImage($picture).CopyFromScreen($area.Location, [Drawing.Point]::Empty, $area.Size)
$picture.Save('`+filepath.Join(folder, name)+`')`).CombinedOutput()
	l.t.Logf("the desktop is in %s: %v %s", name, err, output)
}

func setClipboard(t *testing.T, text string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "clipboard.txt")
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command("powershell", "-NoProfile", "-Command", "Set-Clipboard -Value ([IO.File]::ReadAllText('"+file+"'))").CombinedOutput(); err != nil {
		t.Fatalf("Set-Clipboard: %v %s", err, output)
	}
}

func clipboard(t *testing.T) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "clipboard.txt")
	if output, err := exec.Command("powershell", "-NoProfile", "-Command", "[IO.File]::WriteAllText('"+file+"', (Get-Clipboard -Raw))").CombinedOutput(); err != nil {
		t.Fatalf("Get-Clipboard: %v %s", err, output)
	}
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// liveShell is the shell to run in a Terminal, with a home and a prompt of its own.
func liveShell(t *testing.T) string {
	t.Helper()
	if os.Getenv(terminalUnderTest) == "" {
		t.Skip(terminalUnderTest + " names no Windows Terminal to start; product.yml's terminal job sets it")
	}
	shell := buildCtrlCShell(t)
	pasteHome(t)
	return shell
}

func TestPasteLive_isWholeInNano(t *testing.T) {
	shell := liveShell(t)
	texts := pastedLines()
	texts["many lines"] = pastedText()
	for name, text := range texts {
		t.Run(name, func(t *testing.T) {
			directory := t.TempDir()
			setClipboard(t, text)
			terminal := startLiveTerminal(t, syscall.EscapeArg(shell)+" nano pasted.txt", directory)
			time.Sleep(2 * time.Second)
			terminal.press(virtualControl, virtualShift, 'V')
			time.Sleep(time.Second)
			terminal.press(virtualControl, 'O')
			terminal.press(virtualEnter)
			terminal.press(virtualControl, 'X')
			terminal.ended()
			checkPasted(t, filepath.Join(directory, "pasted.txt"), text)
		})
	}
}

// A line longer than the window, pasted at the prompt, copied off the screen again, and pasted into
// nano: what the prompt draws and what the command prints are each one line to Terminal, however
// many rows they take, so the copy has no line break and no gap in it.
func TestPasteLive_isWholeCopiedOffTheScreen(t *testing.T) {
	shell := liveShell(t)
	directory := t.TempDir()
	line := pastedLines()["a long one"][:600] + "END"
	setClipboard(t, "echo '"+line+"'")
	// Without WT_SESSION, which has a first session ask whether to add a profile to Terminal.
	terminal := startLiveTerminal(t, syscall.EscapeArg(shell)+" env -u WT_SESSION "+syscall.EscapeArg(shell)+" -i", directory)
	time.Sleep(2 * time.Second)
	terminal.press(virtualControl, virtualShift, 'V')
	terminal.press(virtualEnter)
	time.Sleep(time.Second)
	terminal.press(virtualControl, virtualShift, 'A')
	terminal.press(virtualControl, virtualShift, 'C')

	copied := clipboard(t)
	if count := strings.Count(copied, line); count != 2 {
		t.Errorf("the line is in what was copied %d times, want 2, as typed and as printed:\n%q", count, copied)
	}

	// Without the rows below the last, which are selected with the rest.
	copied = strings.TrimRight(copied, " \r\n")
	setClipboard(t, copied)
	for _, key := range "NANO" {
		terminal.press(uint16(key))
	}
	terminal.press(' ')
	terminal.press('P')
	terminal.press(virtualEnter)
	time.Sleep(time.Second)
	terminal.press(virtualControl, virtualShift, 'V')
	time.Sleep(time.Second)
	terminal.press(virtualControl, 'O')
	terminal.press(virtualEnter)
	terminal.press(virtualControl, 'X')
	for _, key := range "EXIT" {
		terminal.press(uint16(key))
	}
	terminal.press(virtualEnter)
	terminal.ended()
	checkPasted(t, filepath.Join(directory, "p"), strings.ReplaceAll(copied, "\r\n", "\n"))
}
