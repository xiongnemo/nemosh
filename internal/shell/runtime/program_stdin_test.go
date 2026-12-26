package runtime_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A program reads the shell's stdin itself, so what it leaves is there for the command after it. It
// was given a copy, made to the end of the input whether or not it read any: a pipeline's loop that
// ran any program ran once, `cat list | while read f; do git add "$f"; done`, and a loop over a
// heredoc likewise. The program here reads nothing. Each answer is busybox-w32's and bash's.
func TestRuntime_aProgramLeavesTheRestOfItsInput(t *testing.T) {
	list := filepath.Join(t.TempDir(), "list")
	if err := os.WriteFile(list, []byte("1\n3\n2\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	const loop = "while read x; do echo $x; cmd.exe /c ver >/dev/null; done"
	for _, test := range []struct{ script, want string }{
		{"cat $list | " + loop, "1\n3\n2\n"},
		{loop + " < $list", "1\n3\n2\n"},
		{loop + " <<E\n1\n3\n2\nE", "1\n3\n2\n"},
		{loop + " <<< $'1\\n3\\n2'", "1\n3\n2\n"},
		{loop + " < <(cat $list)", "1\n3\n2\n"},
		{"cat $list | (cmd.exe /c ver >/dev/null; cat)", "1\n3\n2\n"},
		{"cat $list | (read a; cmd.exe /c ver >/dev/null; read b; echo $a $b; cat)", "1 3\n2\n"},
		{"cat $list | (env cmd.exe /c ver >/dev/null; cat)", "1\n3\n2\n"},
		{"cat $list | (x=$(cmd.exe /c ver); cat)", "1\n3\n2\n"},
		{"seq 1 100000 | (cmd.exe /c ver >/dev/null; wc -l)", "100000\n"},
		// A program that does read has it all, and the shell what is left, which is nothing.
		{"cat $list | (findstr.exe [0-9]; echo end; cat)", "1\n3\n2\nend\n"},
		{"(findstr.exe [a-z]; echo end; cat) <<E\nb\na\nE", "b\na\nend\n"},
		// One that ends before a writer that never does ends it.
		{"yes | cmd.exe /c ver >/dev/null; echo ${PIPESTATUS[0]}", "141\n"},
		// mapfile with a count and select read their lines and no more.
		{"cat $list | (mapfile -t -n 1 a; echo a=$a; cat)", "a=1\n3\n2\n"},
		{"(mapfile -t -n 1 a; echo a=$a; cat) < $list", "a=1\n3\n2\n"},
		{"cat $list | (select x in a b; do echo $x; break; done; cat) 2>/dev/null", "a\n3\n2\n"},
		{"cat $list | (select x in a b c; do echo $x; cmd.exe /c ver >/dev/null; done; echo $?) 2>/dev/null", "a\nc\nb\n\n1\n"},
	} {
		t.Run(test.script, func(t *testing.T) {
			stdout, _ := runScriptCapturing("list='" + filepath.ToSlash(list) + "'\n" + test.script + "\n")
			if got := strings.ReplaceAll(stdout, "\r\n", "\n"); got != test.want {
				t.Errorf("it printed %q, want %q", got, test.want)
			}
		})
	}
}
