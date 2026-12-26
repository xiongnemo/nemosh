package applets_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xiongnemo/nemosh/internal/applets"
)

// `id USER` and `groups USER` answer for the two users busybox-w32's passwd has, root and the account
// the session is, and no other. Each was refused, but groups of oneself.
func TestID_answersForAUser(t *testing.T) {
	me := os.Getenv("USERNAME")
	if me == "" {
		t.Skip("USERNAME is not set, which is where the account's name is read from")
	}
	for _, test := range []struct{ command, want string }{
		{"id root", "uid=0(root) gid=0(root) groups=0(root)\n"},
		{"id -u root", "0\n"},
		{"id -un root", "root\n"},
		{"id " + me, "uid=4095(" + me + ") gid=4095(" + me + ") groups=4095(" + me + ")\n"},
		{"id -gn " + strings.ToUpper(me), me + "\n"},
		{"groups root", "root\n"},
		{"groups " + me, me + "\n"},
	} {
		words := strings.Fields(test.command)
		if stdout, stderr, err := runSmall(t, t.TempDir(), "", words[0], words[1:]...); stdout != test.want || err != nil {
			t.Errorf("%s: %q, %q, %v; want %q", test.command, stdout, stderr, err, test.want)
		}
	}
	for _, name := range []string{"id", "groups"} {
		if stdout, _, err := runSmall(t, t.TempDir(), "", name, "nosuchuser"); err == nil || !strings.Contains(err.Error(), "unknown user nosuchuser") || stdout != "" {
			t.Errorf("%s nosuchuser: %q, %v", name, stdout, err)
		}
	}
	if !applets.KnownUser("root") || applets.KnownUser("nosuchuser") {
		t.Error("KnownUser does not know root, or knows somebody who is not there")
	}
}

// httpd -d and -e turn a string from a URL's form and into a page's, busybox's, and serve nothing.
func TestHttpd_codesAString(t *testing.T) {
	for _, test := range []struct{ option, text, want string }{
		{"-d", "a%20b+c%41", "a b cA"},
		{"-d", "100%", "100%"},
		{"-d", "%zz%4", "%zz%4"},
		{"-e", `<a href="x">&'é_`, "&#60;a&#32;href&#61;&#34;x&#34;&#62;&#38;&#39;&#195;&#169;&#95;"},
	} {
		if stdout, stderr, err := runSmall(t, t.TempDir(), "", "httpd", test.option, test.text); stdout != test.want || err != nil {
			t.Errorf("httpd %s %q: %q, %q, %v; want %q", test.option, test.text, stdout, stderr, err, test.want)
		}
	}
}

// find -fstype and %F name the filesystem as Windows does, in small letters.
func TestFind_fstype(t *testing.T) {
	dir := writeSmallFixture(t, map[string]string{"d/f": "x"})
	kind, _, err := runSmall(t, dir, "", "find", "d/f", "-printf", "%F")
	if err != nil || kind == "" || kind != strings.ToLower(kind) {
		t.Fatalf("%%F is %q, %v", kind, err)
	}
	for operand, want := range map[string]string{kind: "d\nd/f\n", strings.ToUpper(kind): "d\nd/f\n", "ext4": ""} {
		if stdout, stderr, err := runSmall(t, dir, "", "find", "d", "-fstype", operand); filepath.ToSlash(stdout) != want || err != nil {
			t.Errorf("find -fstype %s: %q, %q, %v; want %q", operand, stdout, stderr, err, want)
		}
	}
}
