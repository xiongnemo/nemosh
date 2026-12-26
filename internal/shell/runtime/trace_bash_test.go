package runtime

import (
	"bytes"
	"context"
	"testing"

	"github.com/xiongnemo/nemosh/internal/applets"
)

// The trace in bash mode, each want measured with Debian's 5.2.37: its quoting, a line for each assignment,
// a loop's turn and a case, a test's sides bare, and PS4's first character again for what an eval,
// a source, a trap or a substitution runs. As nemosh or sh the trace is busybox's.
func TestTrace_asBashWritesIt(t *testing.T) {
	for _, test := range []struct{ script, want string }{
		{`: 'a b' "c'd" '' plain a=b 'a"b' '~' 'a~' 'a:~' '#c' 'x#' '{a' '!' 中文 '\' '%' '^' ']'`,
			`+ : 'a b' 'c'\''d' '' plain a=b 'a"b' '~' a~ 'a:~' '#c' x# '{a' '!' 中文 '\' % '^' ']'` + "\n"},
		{`: $'t\tb' $'n\nl' $'e\ec' $'b\x01x' "it's"$'\n'`, "+ : 't\tb' 'n\nl' $'e\\Ec' $'b\\001x' 'it'\\''s\n'\n"},
		{`A=1 B='2 3' : x`, "+ A=1\n+ B='2 3'\n+ : x\n"},
		{`export Z='q r' Y; readonly R=1`, "+ export 'Z=q r' Y\n+ Z='q r'\n+ readonly R=1\n+ R=1\n"},
		{`e=; [[ 'a b' == a* ]]; [[ 'a*' == "a*" ]]; [[ x == "a b*"* ]]; [[ -z $e ]]; [[ abc =~ "a.c" ]]`,
			"+ e=\n+ [[ a b == a* ]]\n+ [[ a* == \\a\\* ]]\n+ [[ x == \\a\\ \\b\\** ]]\n+ [[ -z '' ]]\n+ [[ abc =~ a\\.c ]]\n"},
		{`l=k; for q in 'm n' $l; do :; done`, "+ l=k\n+ for q in 'm n' $l\n+ :\n+ for q in 'm n' $l\n+ :\n"},
		{`case 'a b' in a*) :;; esac`, "+ case 'a b' in\n+ :\n"},
		{`x=$(: a); eval ': b; eval ": c"'`, "++ : a\n+ x=\n+ eval ': b; eval \": c\"'\n++ : b\n++ eval ': c'\n+++ : c\n"},
		{`PS4='>> '; eval :`, "+ PS4='>> '\n>> eval :\n>>> :\n"},
		{`trap ': err' ERR; trap ': bye' EXIT; false`, "+ trap ': err' ERR\n+ trap ': bye' EXIT\n+ false\n++ : err\n+ : bye\n"},
		{`a=(1 '2 3'); a[1]='z z'`, "+ a=(1 '2 3')\n+ a[1]='z z'\n"},
	} {
		if _, stderr, _ := runBashMode(t, "set -x; "+test.script); stderr != test.want {
			t.Errorf("%s\n%swant\n%s", test.script, stderr, test.want)
		}
	}
	var stderr bytes.Buffer
	New(applets.DefaultRegistry, Streams{Stderr: &stderr}).RunScript(context.Background(), `set -x; A=1 : "c'd" '~'; for q in 1; do eval :; done`)
	if want := "+ A=1 : 'c'\"'\"'d' ~\n+ eval :\n+ :\n"; stderr.String() != want {
		t.Errorf("as nemosh the trace is\n%swant\n%s", stderr.String(), want)
	}
}
