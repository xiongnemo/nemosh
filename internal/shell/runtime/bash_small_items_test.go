package runtime_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Small things bash's scripts write, each measured against Git's bash 5.3 on 2026-12-27.
func TestBashSmallItems(t *testing.T) {
	for _, tc := range []struct{ name, script, stdout, stderr string }{
		{"a redirection of (( )) covers what is in it", "(( $(echo noise >&2; echo 1) + 1 )) 2>/dev/null; echo $?\nx=1; (( x++ )) >/dev/null; echo $x\n", "0\n2\n", ""},
		{"done with a named descriptor", "cd \"$DIR\"\nfor i in 1; do :; done {w}>log; echo x >&$w; cat log\nif true; then :; fi {v}<log; read l <&$v; echo got $l; exec {w}>&- {v}<&-\n", "x\ngot x\n", ""},
		{"&> takes no descriptor", "cd \"$DIR\"\necho hi 2&>1; cat 1\n", "hi 2\n", ""},
		{"a chain of names in arithmetic", "a1=7; for i in $(seq 2 200); do eval \"a$i=a$((i-1))\"; done; echo $((a200))\n", "7\n", ""},
		{"a conditional as a slice's offset", "s=abcdef; for c in 0 1; do echo ${s: c ? 2 : 0 : 1}; done; false; echo ${s:$?:1}; a=(1 2 3); echo ${a[@]: 0 ? 1 : 2}\n", "a\nc\nb\n3\n", ""},
		{"${n@a} is every attribute", "declare -ir n=5; echo ${n@a}; declare -lx m=A; echo ${m@a} $m\n", "ir\nxl a\n", ""},
		{"an array stays one", "a=(1); declare +a a; echo $?; readonly r=1; declare +r r; echo $?; declare +a plain=2; echo $plain\n", "1\n1\n2\n",
			"nemosh: line 1: declare: a: cannot destroy array variables in this way\nnemosh: line 1: declare: r: is read only\n"},
		{"compgen -k has time", "compgen -k ti\n", "time\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			directory := filepath.ToSlash(t.TempDir())
			_, stdout, stderr := runSetScript(t, strings.ReplaceAll(tc.script, "$DIR", directory))
			if stdout != tc.stdout || stderr != tc.stderr {
				t.Fatalf("got %q and %q, want %q and %q", stdout, stderr, tc.stdout, tc.stderr)
			}
		})
	}
}

// bash's options to hash, which busybox has not.
func TestHash_bashOptions(t *testing.T) {
	directory := t.TempDir()
	program := filepath.ToSlash(filepath.Join(directory, "a b", "tool"))
	if err := os.MkdirAll(filepath.Join(directory, "a b"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.FromSlash(program), []byte("#!/bin/sh\necho ran\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, stdout, stderr := runSetScript(t, strings.ReplaceAll(`hash -p "$P" mine
hash -t mine
cd /
hash -t mine; hash; hash -l
command -v mine
hash -t mine mine
hash -d mine; hash -t mine; echo $?
hash -t; echo $?
hash -p; echo $?
hash -r -p "$P" again; hash
`, "$P", program))
	quoted := "'" + program + "'"
	want := program + "\n" + program + "\n" + program + "\nbuiltin hash -p " + quoted + " mine\n" + program + "\n" +
		"mine\t" + program + "\nmine\t" + program + "\n1\n1\n2\n" + program + "\n"
	if stdout != want {
		t.Errorf("printed %q, want %q", stdout, want)
	}
	if want := "nemosh: line 7: hash: mine: not found\nnemosh: line 8: hash: -t: option requires an argument\nnemosh: line 9: hash: -p: option requires an argument\n"; stderr != want {
		t.Errorf("said %q, want %q", stderr, want)
	}
}

func TestHelp_bashOptionsAndTheGrammarsWords(t *testing.T) {
	for _, tc := range []struct{ script, stdout, stderr string }{
		{"help -s cd\n", "cd: cd [-L|-P] [DIRECTORY|-]\n", ""},
		{"help -d cd true\n", "cd - Change the working directory.\ntrue - Do nothing and succeed.\n", ""},
		{"help -s 'pus*'\n", "Shell commands matching keyword `pus*'\n\npushd: pushd [DIRECTORY|+N|-N]\n", ""},
		{"help if\n", "Usage: if COMMANDS; then COMMANDS; [elif COMMANDS; then COMMANDS;]... [else COMMANDS;] fi\n\nRun commands by the status of others.\n", ""},
		{"help -- while | head -n 1\n", "Usage: while COMMANDS; do COMMANDS; done\n", ""},
		{"help -x\necho $?\n", "2\n", "nemosh: line 1: help: -x: invalid option\nhelp: usage: help [-dms] [pattern ...]\n"},
		{"help 'zz*'\necho $?\n", "1\n", "nemosh: line 1: help: no help topics match `zz*'\n"},
	} {
		if _, stdout, stderr := runSetScript(t, tc.script); stdout != tc.stdout || stderr != tc.stderr {
			t.Errorf("%s: got %q and %q, want %q and %q", tc.script, stdout, stderr, tc.stdout, tc.stderr)
		}
	}
}
