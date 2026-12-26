package runtime

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xiongnemo/nemosh/internal/applets"
)

// runListening runs script as cmd/nemosh runs one, with signals other processes send arriving: a
// job here is a process, and its `kill $$` is one of those.
func runListening(t *testing.T, script string, input io.Reader) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	rt := New(applets.DefaultRegistry, Streams{Stdin: input, Stdout: &stdout, Stderr: &stderr})
	rt.EnterBashMode()
	ctx, stop := rt.ReceiveSignals(context.Background(), nil, false)
	defer stop()
	status := rt.RunScript(ctx, script)
	return stdout.String(), stderr.String(), status
}

// Each answer is Debian's bash 5.2.37's. USR1 and the rest were a signal this shell does not
// support, status 1, which under `set -e` ended a script at the line that set the trap.
func TestTrap_runsForLinuxsOtherSignals(t *testing.T) {
	for _, test := range []struct {
		script, stdout string
		status         int
	}{
		{"trap 'echo got' USR1; echo set $?; kill -USR1 $$; echo after", "set 0\ngot\nafter\n", 0},
		{"trap 'echo got' SIGUSR2; kill -s USR2 $$; echo after", "got\nafter\n", 0},
		{"trap 'echo got' 14; kill -ALRM $$; echo after", "got\nafter\n", 0},
		{"trap 'echo got' WINCH; kill -28 $$; echo after", "got\nafter\n", 0},
		{"trap '' USR1; kill -USR1 $$; echo after", "after\n", 0},
		{"kill -USR1 $$; echo after", "", 138},
		{"kill -WINCH $$; echo after", "after\n", 0},
		{"trap 'echo got' 6; trap; kill -6 $$; kill -l 6", "trap -- 'echo got' SIGABRT\ngot\nABRT\n", 0},
		{"kill -l 10; kill -l USR1; kill -l 138; kill -l CHLD", "USR1\n10\nUSR1\n17\n", 0},
		{"set -e; trap 'echo bye' EXIT INT TERM HUP USR1 USR2 QUIT; echo in", "in\nbye\n", 0},
		// These never come, and a script that sets a trap for one goes on.
		{"set -e; trap '' TSTP TTIN TTOU; trap 'echo x' STOP CONT 5; trap",
			"trap -- 'echo x' SIGTRAP\ntrap -- 'echo x' SIGCONT\ntrap -- 'echo x' SIGSTOP\n" +
				"trap -- '' SIGTSTP\ntrap -- '' SIGTTIN\ntrap -- '' SIGTTOU\n", 0},
		{"trap 'echo x' TTOU; trap - TTOU; trap; echo none", "none\n", 0},
		{"sleep 5 & kill -USR1 $!; wait $!; echo st $?", "st 138\n", 0},
		{"sleep 0.3 & kill -WINCH $!; echo k $?; wait $!; echo st $?", "k 0\nst 0\n", 0},
		{"(trap 'echo got; exit 3' USR1; : > $d/ready; sleep 5 & wait) & until [ -e $d/ready ]; do sleep 0.05; done; kill -USR1 $!; wait $!; echo st $?",
			"got\nst 3\n", 0},
	} {
		t.Run(test.script, func(t *testing.T) {
			stdout, stderr, status := runListening(t, "d='"+filepath.ToSlash(t.TempDir())+"'\n"+test.script+"\n", nil)
			if stdout != test.stdout || status != test.status {
				t.Fatalf("it printed %q, status %d, and said %q; want %q, %d", stdout, status, stderr, test.stdout, test.status)
			}
		})
	}
}

// A job is a process here, so its `kill $$` comes from outside the shell, and ended it with no
// trap run. In `wait` the trap runs at once, and wait answers 128 and the signal; a command in
// progress finishes first.
func TestTrap_runsForASignalFromAnotherProcess(t *testing.T) {
	for _, test := range []struct {
		name, script, stdout string
		status               int
	}{
		// The job is still there once wait has answered.
		{"wait is ended by it", "trap 'echo got' USR1; (kill -USR1 $$; sleep 60) & wait; echo st $?; kill -0 $! && echo alive; kill -9 $!",
			"got\nst 138\nalive\n", 0},
		{"wait PID and wait -n too", "trap 'echo got' TERM; (kill $$; sleep 60) & wait $!; echo st $?; (kill $$; sleep 60) & wait -n; echo st $?; kill -9 %1 %2",
			"got\nst 143\ngot\nst 143\n", 0},
		{"a command finishes", "trap 'echo got' USR1; (kill -USR1 $$) & sleep 2; echo after", "got\nafter\n", 0},
		{"the EXIT trap runs for one nothing catches", "trap 'echo bye' EXIT; (kill $$) & sleep 60; echo after", "bye\n", 143},
		{"a time limit", "trap 'echo late; exit 9' ALRM; (sleep 0.3; kill -ALRM $$) & while :; do sleep 0.1; done", "late\n", 9},
	} {
		t.Run(test.name, func(t *testing.T) {
			started := time.Now()
			stdout, stderr, status := runListening(t, test.script+"\n", nil)
			if stdout != test.stdout || status != test.status {
				t.Fatalf("it printed %q, status %d, and said %q; want %q, %d", stdout, status, stderr, test.stdout, test.status)
			}
			if took := time.Since(started); took > 50*time.Second {
				t.Errorf("it took %v, waiting for what the signal should have ended", took)
			}
		})
	}
}

// The trap runs while read waits, and read goes on with what it had; one that ends the script ends
// it there. It waited for the line, which for `trap cleanup TERM; read x` is for ever.
func TestTrap_runsWhileReadWaits(t *testing.T) {
	input, typed := io.Pipe()
	ran := filepath.Join(t.TempDir(), "ran")
	go func() {
		_, _ = typed.Write([]byte("ab"))
		for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
			if _, err := os.Stat(ran); err == nil {
				break
			}
		}
		_, _ = typed.Write([]byte("cd\n"))
	}()
	stdout, stderr, _ := runListening(t, "trap 'echo got; : > "+filepath.ToSlash(ran)+"' USR1; (sleep 0.3; kill -USR1 $$) & read x; echo \"$? $x\"\n", input)
	if stdout != "got\n0 abcd\n" {
		t.Errorf("it printed %q and said %q", stdout, stderr)
	}
	never, _ := io.Pipe()
	stdout, stderr, status := runListening(t, "trap 'echo bye; exit 4' TERM; (sleep 0.3; kill $$) & read x; echo after\n", never)
	if stdout != "bye\n" || status != 4 {
		t.Errorf("it printed %q, status %d, and said %q; want bye and 4", stdout, status, stderr)
	}
}

// What a child is, is what bash forks for. Each count was measured there.
func TestTrap_CHLDRunsOnceForEachChild(t *testing.T) {
	for _, test := range []struct{ script, stdout string }{
		{"(exit 3); echo \"after $?\"", "child 3\nafter 3\n"},
		{"cat /dev/null; echo after", "child 0\nafter\n"},
		{":; echo b; test a = a; echo after", "b\nafter\n"},
		{"/bin/echo hi; echo after", "hi\nchild 0\nafter\n"},
		{"x=$(echo a); echo after $x", "child 0\nafter a\n"},
		{"cat /dev/null | cat | cat; echo after", "child 0\nchild 0\nchild 0\nafter\n"},
		{"f() { cat /dev/null; echo in; }; f; echo after", "child 0\nin\nafter\n"},
		{"(cat /dev/null; echo in); echo after", "in\nchild 0\nafter\n"},
		{"(exit 3) & wait $!; echo after $?", "child 3\nafter 3\n"},
		{"sleep 0.1 & sleep 2; echo after", "child 0\nchild 0\nafter\n"},
		{"trap 'cat /dev/null; echo mine' CHLD; cat /dev/null; echo after", "mine\nafter\n"},
		{"trap 'echo once; trap - CHLD' CHLD; cat /dev/null; cat /dev/null; echo after", "once\nafter\n"},
		{"trap '' CHLD; (exit 3) & wait $!; echo after $?", "after 3\n"},
	} {
		t.Run(test.script, func(t *testing.T) {
			stdout, stderr, _ := runListening(t, "trap 'echo child $?' CHLD\n"+test.script+"\n", nil)
			if stdout != test.stdout || stderr != "" {
				t.Fatalf("it printed %q and said %q, want %q", stdout, stderr, test.stdout)
			}
		})
	}
	// `wait` for two goes on after the first, whose trap has run by then.
	stdout, _, _ := runListening(t, "trap 'echo child' CHLD; sleep 0.1 & (sleep 2; echo second) & wait; echo after $?\n", nil)
	if stdout != "child\nsecond\nchild\nafter 0\n" {
		t.Errorf("wait for two printed %q", stdout)
	}
}

// WINCH comes when the console is another size, after the command it changed during or while read
// waits. Nothing sent it before.
func TestTrap_WINCHRunsWhenTheConsoleChangesSize(t *testing.T) {
	asked := 0
	was := consoleWindowSize
	t.Cleanup(func() { consoleWindowSize = was })
	consoleWindowSize = func() (windowSize, bool) {
		asked++
		return windowSize{80 + asked/4, 25}, true
	}
	stdout, stderr, _ := runListening(t, "trap 'echo sized' WINCH\n:\n:\n:\n:\necho after\n", nil)
	if got := strings.Count(stdout, "sized\n"); got != 1 && got != 2 || stderr != "" {
		t.Errorf("it printed %q and said %q", stdout, stderr)
	}
}
