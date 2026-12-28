//go:build windows

package applets

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/gdamore/tcell/v2"
	"golang.org/x/sys/windows"
)

// What a full-screen applet's screen makes of the key records a console holds, which only a real
// console can say: vi over ssh on 2026-11-29 took every key twice, `:q!` as `:qq!!`. The ConPTY
// sshd runs a session in turns each character the terminal sends into a pair of records, a press
// with no virtual key and a release with one, both carrying the character -- measured there with
// a probe -- and tcell 2.13.10 read a character from every key record, the release's too. A host in
// a hidden console of its own starts the screen as newConsoleScreen does, writes such pairs into
// its input, and reports the keys the screen gave; nothing reaches the console this test runs in.

var procWriteConsoleInputW = windows.NewLazySystemDLL("kernel32.dll").NewProc("WriteConsoleInputW")

// screenKeysReport is what the host saw. Console is set when it had none to itself.
type screenKeysReport struct {
	Console string `json:"console,omitempty"`
	Keys    string `json:"keys"`
	Size    string `json:"size"`
}

// TestConsoleScreenKeysHelper is the host, run in a console of its own.
func TestConsoleScreenKeysHelper(t *testing.T) {
	if os.Getenv("NEMOSH_SCREEN_KEYS_ROLE") != "host" {
		t.Skip("a helper the screen keys test runs")
	}
	var report screenKeysReport
	defer func() {
		written, _ := json.Marshal(report)
		_ = os.WriteFile(filepath.Join(os.Getenv("NEMOSH_SCREEN_KEYS_DIR"), "report.json"), written, 0o644)
		os.Exit(0)
	}()
	input, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
	if err != nil {
		report.Console = "CONIN$: " + err.Error()
		return
	}
	_ = os.Unsetenv("TERM")
	screen, err := newConsoleScreen(context.Background())
	if err == nil {
		err = screen.Init()
	}
	if err != nil {
		report.Console = "screen: " + err.Error()
		return
	}
	defer screen.Fini()
	keys, sizes := make(chan string, 1), make(chan string, 8)
	go func() {
		var typed []rune
		for {
			next := screen.PollEvent()
			if resize, ok := next.(*tcell.EventResize); ok {
				width, height := resize.Size()
				select {
				case sizes <- fmt.Sprintf("%dx%d", width, height):
				default:
				}
			}
			event, ok := next.(*tcell.EventKey)
			if !ok || event == nil {
				continue
			}
			if event.Rune() == 'z' {
				keys <- string(typed)
				continue
			}
			typed = append(typed, event.Rune())
		}
	}()
	time.Sleep(200 * time.Millisecond)
	// a and z as ConPTY puts them, the press with no virtual key; b as a keyboard does, both
	// with one; and after b a dash and an emoji as a paste of what no key types comes, in the
	// release of Alt. A console later than Windows 10's writes those out as text.
	var records []consoleRecord
	for _, pair := range []struct {
		character, virtual, pressVirtual uint16
	}{{'a', 0x41, 0}, {'b', 0x42, 0x42}, {'z', 0x5a, 0}} {
		if pair.character == 'z' {
			records = append(records, altTyped("—👍")...)
		}
		records = append(records,
			consoleRecord{eventType: windows.KEY_EVENT, keyDown: 1, repeat: 1, virtualKey: pair.pressVirtual, char: pair.character},
			consoleRecord{eventType: windows.KEY_EVENT, repeat: 1, virtualKey: pair.virtual, char: pair.character})
	}
	var written uint32
	_, _, _ = procWriteConsoleInputW.Call(input.Fd(), uintptr(unsafe.Pointer(&records[0])), uintptr(len(records)),
		uintptr(unsafe.Pointer(&written)))
	select {
	case report.Keys = <-keys:
	case <-time.After(3 * time.Second):
		report.Keys = "(no z within 3s)"
	}
	// The window made another size, by the sequence for it, which the console reports in a
	// record among the keys.
	output, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		report.Size = "CONOUT$: " + err.Error()
		return
	}
	_, _ = output.WriteString("\x1b[8;20;70t")
	for deadline := time.After(3 * time.Second); report.Size != "70x20"; {
		select {
		case report.Size = <-sizes:
		case <-deadline:
			report.Size += " (and not 70x20 within 3s)"
			return
		}
	}
}

func TestConsoleScreen_takesAKeyOnceForItsPressAndRelease(t *testing.T) {
	if testing.Short() {
		t.Skip("runs a console of its own")
	}
	dir := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	host := exec.CommandContext(ctx, self, "-test.run=^TestConsoleScreenKeysHelper$")
	host.Env = append(os.Environ(), "NEMOSH_SCREEN_KEYS_ROLE=host", "NEMOSH_SCREEN_KEYS_DIR="+dir)
	host.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE, HideWindow: true}
	if output, err := host.CombinedOutput(); err != nil {
		t.Fatalf("host: %v\n%s", err, output)
	}
	written, err := os.ReadFile(filepath.Join(dir, "report.json"))
	if err != nil {
		t.Fatalf("the host wrote no report: %v", err)
	}
	var report screenKeysReport
	if err := json.Unmarshal(written, &report); err != nil {
		t.Fatal(err)
	}
	if report.Console != "" {
		t.Skipf("no console to start a screen in: %s", report.Console)
	}
	if report.Size != "70x20" {
		t.Errorf("the window made 70x20 came to the screen as %q", report.Size)
	}
	if want := "ab—👍"; report.Keys != want {
		t.Errorf("a as ConPTY writes it, b as a keyboard does, and a dash and an emoji in Alt's release came to the screen as %q, want %q", report.Keys, want)
	}
}
