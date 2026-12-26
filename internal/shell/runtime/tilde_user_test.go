package runtime_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// `~NAME` is the home of the two users `id` knows, this session's account and root, the profile
// directory Windows gives the account whatever HOME says, as busybox-w32's is, and in every place a
// tilde expands. It was left as written, as the name of no user still is.
func TestRuntime_tildeOfAUser(t *testing.T) {
	me := os.Getenv("USERNAME")
	home, err := windows.GetCurrentProcessToken().GetUserProfileDirectory()
	if me == "" || err != nil {
		t.Skipf("no account to ask about: %q, %v", me, err)
	}
	home = filepath.ToSlash(home)
	script := strings.ReplaceAll("HOME=/elsewhere\necho ~ME ~root ~ME/x\nx=~ME/a:~root/b; echo $x\necho \"~ME\" ~nosuch '~root' a~ME\n", "ME", me)
	want := home + " " + home + " " + home + "/x\n" + home + "/a:" + home + "/b\n~" + me + " ~nosuch ~root a~" + me + "\n"
	if stdout, status := runScriptCapturing(script); stdout != want || status != 0 {
		t.Errorf("it printed %q, %d; want %q", stdout, status, want)
	}
}
