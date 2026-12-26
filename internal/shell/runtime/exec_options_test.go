package runtime_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/xiongnemo/nemosh/internal/applets"
	"github.com/xiongnemo/nemosh/internal/shell/runtime"
)

// `exec -a NAME` runs a program with NAME for its argv[0], as busybox-w32's exec does and bash's;
// it was a command named -a, `-a: not found`. busybox's own applets choose themselves by their
// name whatever -a says, and an applet here does the same. busybox takes no other option, and
// calls -c illegal, which ends a script; bash mode takes bash's -c, an empty environment, and -l,
// a dash before argv[0], and calls another letter invalid, status 2, going on. Measured against
// busybox-w32 FRP-6075 and bash 5.3, 2026-12-27.
func TestExec_takesBusyboxAndBashOptions(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	helper := "'" + filepath.ToSlash(self) + "' -test.run=^TestExecHelperProcess$ -- exec-argv0"
	for _, test := range []struct {
		name, script, stdout, stderr string
		bash                         bool
		status                       int
	}{
		{name: "-a", script: "exec -a foo " + helper + "\n", stdout: "foo\n"},
		{name: "-aNAME", script: "exec -afoo " + helper + "\n", stdout: "foo\n"},
		{name: "-a then --", script: "exec -a foo -- " + helper + "\n", stdout: "foo\n"},
		{name: "an applet keeps its name", script: "exec -a foo echo hi\n", stdout: "hi\n"},
		{name: "-a and no command", script: "exec -a foo; echo \"after $?\"\n", stdout: "after 0\n"},
		{name: "-a and no name", script: "exec -a; echo after\n", stderr: "exec: no arg for -a option", status: 2},
		{name: "-c as nemosh", script: "exec -c true; echo after\n", stderr: "exec: illegal option -c", status: 2},
		{name: "-a in bash mode", script: "exec -a foo " + helper + "\n", stdout: "foo\n", bash: true},
		{name: "-l", script: "exec -l -a foo " + helper + "\n", stdout: "-foo\n", bash: true},
		{name: "-c", script: "exec -c -a foo " + helper + "\n", stdout: "foo\n1\n", bash: true},
		{name: "another letter in bash mode", script: "exec -x; echo \"after $?\"\n", stdout: "after 2\n",
			stderr: "exec: -x: invalid option\nexec: usage: exec [-cl] [-a name] [command [argument ...]] [redirection ...]", bash: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			rt := runtime.New(applets.DefaultRegistry, runtime.Streams{Stdout: &stdout, Stderr: &stderr})
			if test.bash {
				rt.EnterBashMode()
			}
			status := rt.RunScript(context.Background(), test.script)
			got := stdout.String()
			if test.name != "-c" && strings.Count(got, "\n") == 2 {
				got = got[:strings.IndexByte(got, '\n')+1]
			}
			if got != test.stdout || status != test.status || !strings.Contains(stderr.String(), test.stderr) {
				t.Errorf("stdout %q, status %d, stderr %q; want %q, %d, %q", got, status, stderr.String(), test.stdout, test.status, test.stderr)
			}
		})
	}
}

// TestExecHelperProcess is the program exec runs above: it says its argv[0] and how many
// variables it was given. It answers to its arguments rather than to a variable, since -c
// leaves it none.
func TestExecHelperProcess(t *testing.T) {
	for index, arg := range os.Args {
		if arg == "--" && index+1 < len(os.Args) && os.Args[index+1] == "exec-argv0" {
			os.Stdout.WriteString(os.Args[0] + "\n" + strconv.Itoa(len(os.Environ())) + "\n")
			os.Exit(0)
		}
	}
}
