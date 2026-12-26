package runtime

import (
	"bytes"
	"context"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/xiongnemo/nemosh/internal/applets"
)

func runBashMode(t *testing.T, script string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	rt := New(applets.DefaultRegistry, Streams{Stdout: &stdout, Stderr: &stderr})
	rt.SetScriptFile("script.sh")
	rt.SetArguments("script.sh", nil)
	rt.SetBashVersion()
	status := rt.RunScript(context.Background(), script)
	return stdout.String(), stderr.String(), status
}

// $BASHPID in a subshell, a substitution or a pipeline's stage is a number of its own, as each is
// a process in bash, and kill reaches that subshell by it: `kill $BASHPID` ended the whole shell.
// None is a multiple of four, which every pid of Windows' is, so it can be no other process's.
func TestBashPID_isEachSubshellsOwn(t *testing.T) {
	stdout, stderr, _ := runBashMode(t, `echo $BASHPID
(echo $BASHPID; echo $BASHPID; (echo $BASHPID))
x=$(echo $BASHPID); echo $x
echo $BASHPID | cat
echo $$
`)
	lines := strings.Fields(stdout)
	if len(lines) != 7 || stderr != "" {
		t.Fatalf("it printed %q and said %q", stdout, stderr)
	}
	shell := strconv.Itoa(os.Getpid())
	if lines[0] != shell || lines[6] != shell {
		t.Errorf("the shell's are %s and %s, want %s", lines[0], lines[6], shell)
	}
	if lines[1] != lines[2] {
		t.Errorf("one subshell answered %s and %s", lines[1], lines[2])
	}
	seen := map[string]bool{shell: true}
	for _, own := range []string{lines[1], lines[3], lines[4], lines[5]} {
		number, err := strconv.Atoi(own)
		if err != nil || number%4 == 0 || seen[own] {
			t.Errorf("%s is no subshell's own: %v", own, lines)
		}
		seen[own] = true
	}
}

func TestBashPID_killReachesTheSubshell(t *testing.T) {
	for _, test := range []struct{ script, want string }{
		{`(kill $BASHPID; echo no); echo "after $?"`, "after 143\n"},
		{`(kill -9 $BASHPID; echo no); echo "after $?"`, "after 137\n"},
		{`(trap 'echo caught' TERM; kill -TERM $BASHPID; echo on); echo "after $?"`, "caught\non\nafter 0\n"},
		{`(trap '' TERM; kill -TERM $BASHPID; echo on); echo "after $?"`, "on\nafter 0\n"},
		{`trap 'echo parent' TERM; (kill -TERM $BASHPID; echo no); echo "after $?"`, "after 143\n"},
		{`(kill -0 $BASHPID && echo there); echo "after $?"`, "there\nafter 0\n"},
		{`(p=$BASHPID; (kill $p); sleep 5; echo no); echo "after $?"`, "after 143\n"},
		{`x=$(echo a; kill $BASHPID; echo b); echo "$x $?"`, "a 143\n"},
		{`p=$(echo $BASHPID); kill -0 $p 2>/dev/null || echo gone`, "gone\n"},
		{`{ kill $BASHPID; echo no; } | cat; echo "${PIPESTATUS[*]}"`, "143 0\n"},
	} {
		if stdout, stderr, _ := runBashMode(t, test.script); stdout != test.want || stderr != "" {
			t.Errorf("%s\n%q, want %q; it said %q", test.script, stdout, test.want, stderr)
		}
	}
}

// bash's variables that this had not: BASH and BASH_ARGV0, HOSTTYPE and MACHTYPE as OSTYPE is
// spelled, DIRSTACK, GROUPS and HISTCMD.
func TestBashVariables(t *testing.T) {
	machine := bashMachine()
	for _, test := range []struct{ script, want string }{
		{`echo $HOSTTYPE $MACHTYPE $OSTYPE`, machine + " " + machine + "-pc-msys msys\n"},
		{`[ -x "$BASH" ] && echo runs`, "runs\n"},
		{`echo "$BASH_ARGV0"; BASH_ARGV0=other; echo "$0 $BASH_ARGV0"`, "script.sh\nother other\n"},
		{`a=$PWD; pushd / >/dev/null; [ "${DIRSTACK[1]}" = "$a" ] && echo "${#DIRSTACK[@]}"; [ "$DIRSTACK" = "$PWD" ] && echo here; popd >/dev/null; echo ${#DIRSTACK[@]}`, "2\nhere\n1\n"},
		{`[ "$GROUPS" = "$(id -g)" ] && echo "${#GROUPS[@]}"`, "1\n"},
		{`GROUPS='a b'; echo "$GROUPS"`, "a b\n"},
		{`echo $HISTCMD`, "0\n"},
	} {
		if stdout, stderr, _ := runBashMode(t, test.script); stdout != test.want || stderr != "" {
			t.Errorf("%s\n%q, want %q; it said %q", test.script, stdout, test.want, stderr)
		}
	}
	// As sh or nemosh there is no $BASH, which a script asks after to know bash.
	var stdout bytes.Buffer
	New(applets.DefaultRegistry, Streams{Stdout: &stdout, Stderr: &stdout}).RunScript(context.Background(), `echo "[$BASH]"`)
	if stdout.String() != "[]\n" {
		t.Errorf("as nemosh $BASH is %q", stdout.String())
	}
}
