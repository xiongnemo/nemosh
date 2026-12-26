package runtime_test

import (
	"testing"
	"time"
)

// timeout takes GNU's options, which busybox's has not, each answer measured with Debian's
// coreutils 9.7: --preserve-status answers as the command ended, 128 and the signal once it is
// timed out, --foreground is what timeout here always does, -v says which signal it sent, and
// --signal and --kill-after are -s and -k. A long option is any prefix of one.
func TestTimeout_takesGNUOptions(t *testing.T) {
	for index, test := range []struct{ script, want string }{
		{"timeout --preserve-status 0.1 sleep 10; echo st=$?", "st=143\n"},
		{"timeout --preserve-status -s KILL 0.1 sleep 10; echo st=$?", "st=137\n"},
		{"timeout --preserve-status -s INT 0.1 sleep 10; echo st=$?", "st=130\n"},
		{"timeout --preserve-status 5 false; echo st=$?", "st=1\n"},
		{"timeout --pre 0.1 sleep 10; echo st=$?", "st=143\n"},
		{"timeout --foreground 0.1 sleep 10; echo st=$?", "st=124\n"},
		{"timeout --foreground --preserve-status 0.1 sleep 10; echo st=$?", "st=143\n"},
		{"timeout -v 0.1 sleep 10 2>&1; echo st=$?", "timeout: sending signal TERM to command 'sleep'\nst=124\n"},
		{"timeout --verbose -s KILL 0.1 sleep 10 2>&1; echo st=$?", "timeout: sending signal KILL to command 'sleep'\nst=137\n"},
		{"timeout -vs9 0.1 sleep 10 2>&1; echo st=$?", "timeout: sending signal KILL to command 'sleep'\nst=137\n"},
		{"timeout -v 5 true 2>&1; echo st=$?", "st=0\n"},
		{"timeout --signal=INT 0.1 sleep 10; echo st=$?", "st=124\n"},
		{"timeout --kill-after=1 0.1 sleep 10; echo st=$?", "st=124\n"},
		{"timeout --kill-after 1 --signal KILL 0.1 sleep 10; echo st=$?", "st=137\n"},
		{"timeout --foo 1 true 2>&1; echo st=$?", "timeout: unknown option -- foo\nst=125\n"},
		{"timeout --preserve-status=1 1 true 2>&1; echo st=$?", "timeout: option does not take an argument -- preserve-status\nst=125\n"},
		{"timeout --signal 2>&1; echo st=$?", "timeout: option requires an argument -- signal\nst=125\n"},
	} {
		start := time.Now()
		stdout, status := runScriptCapturing(test.script + "\n")
		if stdout != test.want || status != 0 {
			t.Errorf("%d: %q: got %q/%d, want %q/0", index, test.script, stdout, status, test.want)
		}
		if elapsed := time.Since(start); elapsed > 5*time.Second {
			t.Errorf("%d: %q took %v; the timeout did not end the command", index, test.script, elapsed)
		}
	}
}
