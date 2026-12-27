package runtime_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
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
		{name: "-c for an applet", script: "export NEMOSH_EXEC_MARK=1\nexec -c env\n", bash: true},
		{name: "-c for an applet, with an assignment", script: "x=1 exec -c env\n", bash: true},
		{name: "-c", script: "export NEMOSH_EXEC_MARK=1\nexec -c -a foo " + helper + "\n", stdout: "foo\nempty\n", bash: true},
		{name: "without -c", script: "export NEMOSH_EXEC_MARK=1\nexec -a foo " + helper + "\n", stdout: "foo\ninherited\n", bash: true},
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
			if strings.Count(test.stdout, "\n") == 1 && strings.Count(got, "\n") == 2 {
				got = got[:strings.IndexByte(got, '\n')+1]
			}
			if got != test.stdout || status != test.status || !strings.Contains(stderr.String(), test.stderr) {
				t.Errorf("stdout %q, status %d, stderr %q; want %q, %d, %q", got, status, stderr.String(), test.stdout, test.status, test.stderr)
			}
		})
	}
}

// TestExecHelperProcess is the program exec runs above: it says its argv[0], and whether what the
// shell exported reached it, a variable of the test's and PATH. It answers to its arguments
// rather than to a variable, since -c leaves it none.
//
// It counted the variables it was given, and wanted 1: SYSTEMROOT, which os/exec puts back on
// Windows because a program cannot start without it. The windows-11-arm runner gave it 2, so -c
// is asserted by what it promises, that the shell's variables are gone, and not by what Windows
// adds.
func TestExecHelperProcess(t *testing.T) {
	for index, arg := range os.Args {
		if arg == "--" && index+1 < len(os.Args) && os.Args[index+1] == "exec-argv0" {
			environment := "empty"
			_, marked := os.LookupEnv("NEMOSH_EXEC_MARK")
			if _, path := os.LookupEnv("PATH"); marked || path {
				environment = "inherited"
			}
			os.Stdout.WriteString(os.Args[0] + "\n" + environment + "\n")
			os.Exit(0)
		}
	}
}
