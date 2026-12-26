package runtime

import (
	"strings"
	"testing"
)

const echoedScript = `# comment
echo one

set -v
# after
echo two; echo three
if true; then
  echo in
fi
f() {
  echo f
}
f
cat <<E
body
E
if :; then
  :
fi; echo joined
x=$(echo sub)
set +v
echo four
# end
`

// set -v writes a script's lines on standard error as they are read, what comes before a command with it:
// what busybox and bash write, measured, but for the text of eval and -c, which bash alone writes.
func TestSetVerbose_writesAScriptsLines(t *testing.T) {
	_, after, _ := strings.Cut(echoedScript, "set -v\n")
	want, _, _ := strings.Cut(after, "echo four")
	for _, bash := range []bool{false, true} {
		stdout, stderr, status := runMode(t, bash, "script.sh", echoedScript)
		if stdout != "one\ntwo\nthree\nin\nf\nbody\njoined\nfour\n" || stderr != want || status != 0 {
			t.Errorf("bash mode %v: %q, %q, %d; want %q", bash, stdout, stderr, status, want)
		}
		if _, stderr, _ := runMode(t, bash, "script.sh", "set -o verbose\necho a\n# last\n"); stderr != "echo a\n# last\n" {
			t.Errorf("bash mode %v: the end wrote %q", bash, stderr)
		}
		if _, stderr, _ := runMode(t, bash, "script.sh", "set -ev\nexit 0\necho never\n"); stderr != "exit 0\n" {
			t.Errorf("bash mode %v: past an exit it wrote %q", bash, stderr)
		}
	}
	command := "set -v\neval 'echo ev\necho ev2'\necho z"
	if _, stderr, _ := runMode(t, true, "", command); stderr != "eval 'echo ev\necho ev2'\necho ev\necho ev2\necho z\n" {
		t.Errorf("bash mode's -c wrote %q", stderr)
	}
	if _, stderr, _ := runMode(t, false, "", command); stderr != "" {
		t.Errorf("busybox's -c writes nothing, and this %q", stderr)
	}
}
