package proc

import (
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"
)

// A signal a process catches reaches it, and Terminate then ends nothing. One it has stopped
// catching goes back to what it was, and here that is a refusal: USR1 ends nothing on Windows.
func TestTerminate_handsACaughtSignalOver(t *testing.T) {
	came := make(chan int, 4)
	events := NewSignalEvents(os.Getpid(), func(signal int) { came <- signal })
	defer events.Close()
	events.Catch([]int{10, 15})
	for _, signal := range []int{10, 15, 10} {
		if err := Terminate(os.Getpid(), signal); err != nil {
			t.Fatalf("sending %d: %v", signal, err)
		}
		select {
		case got := <-came:
			if got != signal {
				t.Errorf("%d arrived as %d", signal, got)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%d never arrived", signal)
		}
	}
	events.Catch([]int{15})
	deadline := time.Now().Add(10 * time.Second)
	for {
		err := Terminate(os.Getpid(), 10)
		if errors.Is(err, ErrNotCaught) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("a signal no longer caught answers %v, want %v", err, ErrNotCaught)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// USR1, USR2, ALRM, CHLD and WINCH are messages, and a program that takes none of them is not
// ended by one: `kill -USR1` asks a server to reopen its log. TERM ends it as ever.
func TestTerminate_refusesToEndAProgramByAMessage(t *testing.T) {
	program := exec.Command("cmd", "/c", "ping -n 30 127.0.0.1 >nul")
	if err := program.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- program.Wait() }()
	defer func() { _ = program.Process.Kill(); <-ended }()
	for _, signal := range []int{10, 12, 14, 17, 28} {
		if err := Terminate(program.Process.Pid, signal); !errors.Is(err, ErrNotCaught) {
			t.Errorf("signal %d answers %v, want %v", signal, err, ErrNotCaught)
		}
	}
	select {
	case err := <-ended:
		ended <- err
		t.Fatalf("it ended: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
}
