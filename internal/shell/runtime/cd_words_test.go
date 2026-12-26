package runtime

import (
	"os"
	"strings"
	"testing"

	"github.com/xiongnemo/nemosh/internal/applets"
)

// With cdable_vars a word that is no directory is a variable that holds one, and what cd goes to is
// printed; extquote reads $'...' in a double-quoted default, on in bash mode.
func TestShopt_cdableVarsAndExtquote(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("target/deep", 0o755); err != nil {
		t.Fatal(err)
	}
	stdout, _, _ := runBashMode(t, `where=target/deep
cd where 2>/dev/null; echo $?
shopt -s cdable_vars; cd where | sed 's,.*/target,target,'; cd where >/dev/null; echo "$? ${PWD##*/target}"
cd nowhere 2>/dev/null; echo $?
echo "${u:-$'a\tb'}"; y="${u:-$'c\nd'}"; echo "$y"; shopt -u extquote; echo "${u:-$'a\tb'}"
`)
	if want := "1\ntarget/deep\n0 /deep\n1\na\tb\nc\nd\n$'a\\tb'\n"; stdout != want {
		t.Errorf("it printed %q, want %q", stdout, want)
	}
	if stdout, _, _ := runMode(t, false, "sh", `echo "${u:-$'a\tb'}"`); stdout != "$'a\\tb'\n" {
		t.Errorf("sh mode is busybox's: %q", stdout)
	}
}

// cdspell mends one slip in each part of a path, at a prompt.
func TestCdspell_mendsASlip(t *testing.T) {
	for _, test := range []struct {
		left, right string
		want        bool
	}{
		{"target", "tagret", true}, {"target", "targt", true}, {"target", "targget", true}, {"target", "tarket", true},
		{"target", "target", false}, {"target", "tarkke", false}, {"a", "b", true}, {"ab", "ba", true}, {"abc", "a", false},
	} {
		if got := oneSlipApart(test.left, test.right); got != test.want {
			t.Errorf("%s and %s: %v", test.left, test.right, got)
		}
	}
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("target/deep", 0o755); err != nil {
		t.Fatal(err)
	}
	rt := New(applets.DefaultRegistry, Streams{Stdout: &strings.Builder{}, Stderr: &strings.Builder{}})
	if found, ok := rt.respelledDirectory("tagret/dep"); !ok || found != "target/deep" {
		t.Errorf("tagret/dep is mended to %q, %v", found, ok)
	}
	if found, ok := rt.respelledDirectory("nothing/like/it"); ok {
		t.Errorf("nothing/like/it is mended to %q", found)
	}
}
