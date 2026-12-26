package runtime

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/xiongnemo/nemosh/internal/applets"
)

func runMode(t *testing.T, bash bool, file, script string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	rt := New(applets.DefaultRegistry, Streams{Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr})
	rt.SetScriptFile(file)
	rt.SetArguments("sh", nil)
	if bash {
		rt.EnterBashMode()
	}
	status := rt.RunScript(context.Background(), script)
	return stdout.String(), stderr.String(), status
}

// `exec prog >log 2>&1` writes to log. The redirections of an exec with a command were passed over, so the
// last line of many a service's start script wrote where the shell did. A command that is not there ends a
// script with 127, its EXIT trap run, as both references end one, or under bash's execfail does not.
func TestExec_makesItsRedirections(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, bash := range []bool{false, true} {
		for _, test := range []struct {
			script, stdout, stderr string
			status                 int
		}{
			{"(exec echo hi >f); echo in; cat f", "in\nhi\n", "", 0},
			{"(exec sh -c 'echo a; echo b >&2' >f 2>&1); cat f", "a\nb\n", "", 0},
			{"exec cat <<E\nbody\nE\necho no", "body\n", "", 0},
			{"(x=1 exec printenv x >g); cat g", "1\n", "", 0},
			{"trap 'echo bye' EXIT; exec nosuchcommand 2>/dev/null; echo no", "bye\n", "", 127},
			{"exec nosuchcommand; echo no", "", "sh: line 1: exec: nosuchcommand: not found\n", 127},
			{"(exec nosuchcommand 2>f); echo $?; cat f", "127\nsh: line 1: exec: nosuchcommand: not found\n", "", 0},
		} {
			stdout, stderr, status := runMode(t, bash, "sh", test.script)
			if stdout != test.stdout || stderr != test.stderr || status != test.status {
				t.Errorf("bash mode %v, %q: %q, %q, %d; want %q, %q, %d", bash, test.script, stdout, stderr, status, test.stdout, test.stderr, test.status)
			}
		}
	}
	if stdout, _, _ := runMode(t, true, "sh", "shopt -s execfail; exec nosuchcommand 2>/dev/null; echo $?"); stdout != "127\n" {
		t.Errorf("execfail went on with %q", stdout)
	}
}
