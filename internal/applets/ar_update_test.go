package applets_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// ar r puts a file in the place of the member of its name and adds the rest, q always adds, d takes out,
// and u puts in only what is newer; a name too long for a header goes in the table GNU's has.
func TestAr_changesAnArchive(t *testing.T) {
	dir := t.TempDir()
	long, longer := "a_name_longer_than_a_header.txt", "another_name_longer_than_a_header"
	for name, text := range map[string]string{"a": "one\n", "b": "two", long: "long\n", longer: "longer"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) string {
		t.Helper()
		stdout, stderr, err := runPermuted(t, permuteTestView{cwd: dir}, "", append([]string{"ar"}, args...)...)
		if err != nil {
			t.Fatalf("ar %q: %v, %s", args, err, stderr)
		}
		return stdout + stderr
	}
	run("rc", "t.a", "a", long)
	run("r", "t.a", "b", longer)
	names := "a\n" + long + "\nb\n" + longer + "\n"
	if got := run("t", "t.a"); got != names {
		t.Fatalf("it holds %q, want %q", got, names)
	}
	data, err := os.ReadFile(filepath.Join(dir, "t.a"))
	if err != nil || !strings.HasPrefix(string(data[8:]), "//                                              68        `\n"+long+"/\n"+longer+"/\n") {
		t.Errorf("the names are not GNU's table: %q", data[:min(len(data), 140)])
	}
	if err := os.WriteFile(filepath.Join(dir, "a"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := run("rv", "t.a", "a"); got != "r - a\n" {
		t.Errorf("rv said %q", got)
	}
	if got := run("t", "t.a"); got != names || run("p", "t.a", "a") != "changed\n" {
		t.Errorf("the replaced member moved or kept its data: %q", got)
	}
	if got := run("p", "t.a"); got != "changed\nlong\ntwolonger" {
		t.Errorf("the members read %q", got)
	}
	// u leaves a member as new as the file, or newer.
	old := time.Unix(1000, 0)
	if err := os.WriteFile(filepath.Join(dir, "a"), []byte("older\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(dir, "a"), old, old); err != nil {
		t.Fatal(err)
	}
	if run("ru", "t.a", "a"); run("p", "t.a", "a") != "changed\n" {
		t.Error("u put in an older file")
	}
	run("q", "t.a", "a")
	if got := run("t", "t.a"); got != names+"a\n" {
		t.Errorf("q left %q", got)
	}
	if run("d", "t.a", "a", long, "nothing"); run("t", "t.a") != "b\n"+longer+"\na\n" {
		t.Errorf("d left %q", run("t", "t.a"))
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*~")); len(left) > 0 {
		t.Errorf("%q was left behind", left)
	}
	// What cannot be put in leaves the archive as it was, and an index of symbols is not made.
	before, _ := os.ReadFile(filepath.Join(dir, "t.a"))
	for _, args := range [][]string{{"r", "t.a", "missing"}, {"r", "t.a", "."}, {"rcs", "t.a", "b"}, {"d", "missing.a", "b"}} {
		if _, _, err := runPermuted(t, permuteTestView{cwd: dir}, "", append([]string{"ar"}, args...)...); err == nil {
			t.Errorf("ar %q was taken", args)
		}
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "t.a")); string(after) != string(before) {
		t.Error("a failure changed the archive")
	}
}
