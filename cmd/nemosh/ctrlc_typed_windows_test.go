//go:build windows

package main

import (
	"bytes"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// pseudoConsole runs a command line on a console of its own, whose other end this is: what is
// typed goes in as a terminal sends it, so \x03 is Ctrl-C pressed there, which ends a read that
// waits as well as interrupting. GenerateConsoleCtrlEvent, which the other tests press, only
// interrupts.
type pseudoConsole struct {
	t       *testing.T
	input   *os.File
	process windows.Handle
	mu      sync.Mutex
	shown   bytes.Buffer
}

func startPseudoConsole(t *testing.T, commandLine, directory string) *pseudoConsole {
	t.Helper()
	inputRead, inputWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	outputRead, outputWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	var console windows.Handle
	if err := windows.CreatePseudoConsole(windows.Coord{X: 100, Y: 25}, windows.Handle(inputRead.Fd()), windows.Handle(outputWrite.Fd()), 0, &console); err != nil {
		t.Skipf("no pseudo console: %v", err)
	}
	attributes, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		t.Fatal(err)
	}
	defer attributes.Delete()
	// The attribute's value is the handle itself, not where it is kept.
	if err := attributes.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, *(*unsafe.Pointer)(unsafe.Pointer(&console)), unsafe.Sizeof(console)); err != nil {
		t.Fatal(err)
	}
	startup := windows.StartupInfoEx{ProcThreadAttributeList: attributes.List()}
	startup.Cb = uint32(unsafe.Sizeof(startup))
	// With no handles named, a process whose parent's output is a pipe would be given that.
	startup.Flags = windows.STARTF_USESTDHANDLES
	command, err := windows.UTF16PtrFromString(commandLine)
	if err != nil {
		t.Fatal(err)
	}
	where, err := windows.UTF16PtrFromString(directory)
	if err != nil {
		t.Fatal(err)
	}
	var created windows.ProcessInformation
	if err := windows.CreateProcess(nil, command, nil, nil, false, windows.EXTENDED_STARTUPINFO_PRESENT, nil, where, &startup.StartupInfo, &created); err != nil {
		t.Fatal(err)
	}
	_ = windows.CloseHandle(created.Thread)
	inputRead.Close()
	outputWrite.Close()
	started := &pseudoConsole{t: t, input: inputWrite, process: created.Process}
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		buffer := make([]byte, 4096)
		for {
			read, err := outputRead.Read(buffer)
			started.mu.Lock()
			started.shown.Write(buffer[:read])
			started.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() {
		_ = windows.TerminateProcess(created.Process, 1)
		windows.ClosePseudoConsole(console)
		inputWrite.Close()
		<-drained
		outputRead.Close()
		_ = windows.CloseHandle(created.Process)
	})
	return started
}

func (c *pseudoConsole) output() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.shown.String()
}

// await waits for text to be shown.
func (c *pseudoConsole) await(text string) {
	c.t.Helper()
	for deadline := time.Now().Add(30 * time.Second); !strings.Contains(c.output(), text); {
		if time.Now().After(deadline) {
			c.t.Fatalf("%q was never shown: %q", text, c.output())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (c *pseudoConsole) press(keys string) {
	c.t.Helper()
	if _, err := c.input.WriteString(keys); err != nil {
		c.t.Fatal(err)
	}
}

// ended waits for the command to end, and gives what it showed after that.
func (c *pseudoConsole) ended() string {
	c.t.Helper()
	if event, err := windows.WaitForSingleObject(c.process, 30000); err != nil || event != windows.WAIT_OBJECT_0 {
		c.t.Fatalf("it did not end (%v %v): %q", event, err, c.output())
	}
	time.Sleep(200 * time.Millisecond)
	return c.output()
}

// Ctrl-C at a read stops the script, its INT trap run, as busybox-w32's does. The console ends the
// read before the interrupt is heard of, and that was taken for the end of input, so after `read -p
// 'Continue? '` the script went on to what it had asked about. Ctrl-Z is still the end of input.
func TestCtrlC_typedAtAReadStopsTheScript(t *testing.T) {
	shell := buildCtrlCShell(t)
	t.Setenv("ENV", "")
	for _, test := range []struct {
		name, script, keys string
		goesOn             bool
	}{
		{"read", `read -p 'ready? ' answer; echo WENT ON`, "\x03", false},
		{"read with text typed", `read -p 'ready? ' answer; echo WENT ON`, "ye\x03", false},
		{"read -e", `read -e -p 'ready? ' answer; echo WENT ON`, "ye\x03", false},
		{"cat", `printf 'ready? '; cat; echo WENT ON`, "\x03", false},
		{"cat in a substitution", `printf 'ready? '; x=$(cat); echo WENT ON`, "\x03", false},
		{"the end of input", `printf 'ready? '; cat; echo WENT ON`, "\x1a\r", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			script := `trap 'echo trapped' INT; ` + test.script
			console := startPseudoConsole(t, syscall.EscapeArg(shell)+" -c "+syscall.EscapeArg(script), t.TempDir())
			// Without its blank, which Windows 10's draws by moving the cursor.
			console.await("ready?")
			time.Sleep(200 * time.Millisecond)
			console.press(test.keys)
			shown := console.ended()
			if went := strings.Contains(shown, "WENT ON"); went != test.goesOn {
				t.Errorf("the script went on: %v, want %v; it showed %q", went, test.goesOn, shown)
			}
			if trapped := strings.Contains(shown, "trapped"); trapped == test.goesOn {
				t.Errorf("the INT trap ran: %v; it showed %q", trapped, shown)
			}
		})
	}
}
