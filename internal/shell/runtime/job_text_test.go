package runtime

import (
	"strings"
	"testing"
)

// In bash mode `jobs` writes the command after the state, in bash's columns and order; %NAME and %?TEXT
// find a job by it, and an & at the end of a line is the last command's: `if ...; fi & b &` was one job.
func TestJobs_nameTheirCommands(t *testing.T) {
	stdout, stderr, _ := runBashMode(t, `sleep 5 & if :; then sleep 5; fi & (echo a >/dev/null; sleep 5) & x=1 sleep 5 | cat &
jobs
kill %1 %?if %?x=1 "%(" 2>/dev/null; echo $?
wait
(exit 4) &
wait %1; echo $?
sleep 5 & sleep 5 &
jobs %sleep; echo $?; kill %1 %2
`)
	pad := strings.Repeat(" ", 20)
	want := "[1]   Running" + pad + "sleep 5 &\n[2]   Running" + pad + "if :; then sleep 5; fi &\n" +
		"[3]-  Running" + pad + "( echo a >/dev/null; sleep 5 ) &\n[4]+  Running" + pad + "x=1 sleep 5 | cat &\n0\n4\n2\n"
	if stdout != want {
		t.Errorf("it printed\n%s\nwant\n%s", stdout, want)
	}
	if !strings.Contains(stderr, "%sleep: no such job") {
		t.Errorf("it said %q of a name two jobs have", stderr)
	}
}

// busybox's script says nothing after the state, and lists the newest first.
func TestJobs_inShModeAreBusyboxs(t *testing.T) {
	stdout, _, _ := runMode(t, false, "sh", "sleep 5 & sleep 5 &\njobs; kill %1 %2")
	if stdout != padJobLine("[2]+  Running")+"\n"+padJobLine("[1]-  Running")+"\n" {
		t.Errorf("it printed %q", stdout)
	}
}
