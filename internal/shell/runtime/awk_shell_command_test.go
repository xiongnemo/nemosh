package runtime

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/xiongnemo/nemosh/internal/applets"
)

// awk's system(), `cmd | getline` and `print | cmd` hand the command to sh -c, as busybox's popen
// and system do, and so does gawk: the shell is this binary, run as sh, as busybox-w32 runs
// itself. They were refused for anything a shell would have to read -- a ;, a |, a $, a redirect
// -- and `system("exit 3")` looked for a program named exit. Measured against busybox-w32 and Git
// for Windows' bash and gawk, which agree on every line here: a variable the shell has not
// exported is not seen, as a new process sees only the environment.
func TestAwk_commandsRunThroughTheShell(t *testing.T) {
	var stdout, stderr bytes.Buffer
	rt := New(applets.DefaultRegistry, Streams{Stdout: &stdout, Stderr: &stderr})
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	rt.RunScript(ctx, `x=unexported
export Y=exported
awk 'BEGIN { system("echo a; echo b") }'
awk 'BEGIN { r = system("exit 3"); print "status", r }'
awk 'BEGIN { "echo [$x] [$Y]" | getline v; print v }'
awk 'BEGIN { print "b\na\nc" | "sort | head -2"; close("sort | head -2"); print "after" }'
awk 'BEGIN { r = system("nosuchcommand_xyz 2>/dev/null"); print "notfound", r }'
awk 'BEGIN { system("for i in 1 2; do echo i$i; done") }'
awk 'BEGIN { system("echo plain words") }'
`)
	want := "a\nb\nstatus 3\n[] [exported]\na\nb\nafter\nnotfound 127\ni1\ni2\nplain words\n"
	if stdout.String() != want || stderr.Len() != 0 {
		t.Errorf("awk printed\n%q\nwant\n%q\nand said %q", stdout.String(), want, stderr.String())
	}
}
