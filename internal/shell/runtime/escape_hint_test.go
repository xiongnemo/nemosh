package runtime

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"github.com/xiongnemo/nemosh/internal/applets"
)

// typedAtAPrompt runs line as a session reads it at a prompt, and answers what it wrote.
func typedAtAPrompt(t *testing.T, rt *Runtime, line string) {
	t.Helper()
	script, err := rt.ParseSessionInput(line + "\n")
	if err != nil {
		t.Fatalf("parse %q: %v", line, err)
	}
	rt.RunInteractive(context.Background(), script)
}

// `scp -r .\日志 host:` reached scp as .日志 and failed, typed at a prompt from the habit cmd and
// PowerShell teach, where a backslash is a path's: in a shell one outside quotes is an escape, as
// busybox-w32 and bash have it, and goes. At a prompt the shell says so before the command runs,
// once for each word it happened to, with how to write what was meant.
func TestSessionInput_saysWhatABackslashOutsideQuotesDropped(t *testing.T) {
	const dropped = `hint: a backslash outside quotes is an escape, so %s is %s; write %s for a path, or %s to keep the %s` + "\n"
	hint := func(word, is, path, kept, which string) string {
		return fmt.Sprintf(dropped, word, is, path, kept, which)
	}
	for _, test := range []struct {
		name, line, stdout, stderr string
		bash                       bool
	}{
		{name: "a relative path", line: `echo .\日志`, stdout: ".日志\n",
			stderr: hint(`.\日志`, `.日志`, `./日志`, `.\\日志`, "backslash")},
		{name: "a drive's", line: `echo C:\x\y`, stdout: "C:xy\n",
			stderr: hint(`C:\x\y`, `C:xy`, `C:/x/y`, `C:\\x\\y`, "backslashes")},
		{name: "a word with quotes of its own", line: `echo "a b"\c`, stdout: "a bc\n",
			stderr: hint(`"a b"\c`, `"a b"c`, `"a b"/c`, `"a b"\\c`, "backslash")},
		{name: "each word, in order, and one only once", line: `echo .\a b\c .\a`, stdout: ".a bc .a\n",
			stderr: hint(`.\a`, `.a`, `./a`, `.\\a`, "backslash") + hint(`b\c`, `bc`, `b/c`, `b\\c`, "backslash")},
		{name: "in a command substitution", line: `echo $(echo a\b)`, stdout: "ab\n",
			stderr: hint(`a\b`, `ab`, `a/b`, `a\\b`, "backslash")},
		{name: "in a compound command", line: `if true; then echo .\a; fi`, stdout: ".a\n",
			stderr: hint(`.\a`, `.a`, `./a`, `.\\a`, "backslash")},
		{name: "on a loop's second line", line: "for x in 1; do\necho .\\a\ndone", stdout: ".a\n",
			stderr: hint(`.\a`, `.a`, `./a`, `.\\a`, "backslash")},
		{name: "in bash mode, as the prompt's other hints are", line: `echo a\b`, stdout: "ab\n", bash: true,
			stderr: hint(`a\b`, `ab`, `a/b`, `a\\b`, "backslash")},
	} {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			rt := New(applets.DefaultRegistry, Streams{Stdout: &stdout, Stderr: &stderr})
			if test.bash {
				rt.EnterBashMode()
			}
			typedAtAPrompt(t, &rt, test.line)
			if stdout.String() != test.stdout || stderr.String() != test.stderr {
				t.Fatalf("stdout %q, stderr %q\nwant %q, %q", stdout.String(), stderr.String(), test.stdout, test.stderr)
			}
		})
	}
}

// A backslash that does something is not one to say anything of: before a character the shell
// would otherwise read, in quotes, in a heredoc or a comment, in the regular expression of a
// `[[ =~ ]]`, where it makes the character literal, and first in a word, which `\ls` writes to keep
// an alias from it.
func TestSessionInput_saysNothingOfABackslashThatDoesSomething(t *testing.T) {
	for _, test := range []struct{ name, line, stdout string }{
		{name: "first in a word", line: `\echo hi`, stdout: "hi\n"},
		{name: "in quotes", line: `echo '.\a' ".\b" "$(echo '.\c')"`, stdout: `.\a .\b .\c` + "\n"},
		{name: "ANSI-C quoting", line: `echo $'a\tb'`, stdout: "a\tb\n"},
		{name: "before a character the shell reads", line: `x=1; echo \* \$x a\\b \" \ c \~ \#`, stdout: `* $x a\b "  c ~ #` + "\n"},
		{name: "a regular expression", line: `[[ a.b =~ ^a\.b$ ]] && echo match`, stdout: "match\n"},
		{name: "a heredoc", line: "cat <<EOF\nC:\\x\nEOF", stdout: "C:\\x\n"},
		{name: "a comment", line: `echo hi # C:\x`, stdout: "hi\n"},
		{name: "quotes in compound commands", line: "if true; then echo '.\\a'; fi; case x in x) echo \".\\b\";; esac\nf() {\necho '.\\c'\n}; f",
			stdout: ".\\a\n.\\b\n.\\c\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			rt := New(applets.DefaultRegistry, Streams{Stdout: &stdout, Stderr: &stderr})
			typedAtAPrompt(t, &rt, test.line)
			if stdout.String() != test.stdout || stderr.String() != "" {
				t.Fatalf("stdout %q, stderr %q; want %q and nothing", stdout.String(), stderr.String(), test.stdout)
			}
		})
	}
}

// A script says nothing of it, as busybox-w32 and bash do not: its diagnostics stay its own, as
// the prompt's other hints leave them.
func TestScript_saysNothingOfABackslashOutsideQuotes(t *testing.T) {
	var stdout, stderr bytes.Buffer
	rt := New(applets.DefaultRegistry, Streams{Stdout: &stdout, Stderr: &stderr})
	rt.RunScript(context.Background(), "echo .\\a\n")
	if stdout.String() != ".a\n" || stderr.String() != "" {
		t.Fatalf("stdout %q, stderr %q", stdout.String(), stderr.String())
	}
}
