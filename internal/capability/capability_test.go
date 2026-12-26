package capability_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/xiongnemo/nemosh/internal/applets"
	"github.com/xiongnemo/nemosh/internal/capability"
	"github.com/xiongnemo/nemosh/internal/shell/runtime"
)

// refusedTheOption reports whether an applet turned the option down, as opposed
// to failing for some unrelated reason.
//
// Running an applet for real is the only way to bind a table to behaviour, and
// most of them fail here for reasons that are not about options: a missing
// operand, an unreadable file. Those are not the question. The question is
// narrow -- did it say it does not know this option -- so the wording each
// applet uses for that, and only that, is what is matched.
//
// The word "option" has to appear. Without that requirement `date -d <dir>` read
// as a refused option, when what it actually said was that a directory is not a
// date: the option was accepted and its argument was not. Matching the verb
// alone made this test report a table error that was not one.
func refusedTheOption(output string) bool {
	if !strings.Contains(output, "option") {
		return false
	}
	for _, verb := range []string{"unsupported", "invalid", "unrecognized", "unknown"} {
		if strings.Contains(output, verb) {
			return true
		}
	}
	return false
}

func runWithOption(t *testing.T, name, option string) string {
	t.Helper()
	applet, ok := applets.DefaultRegistry.Lookup(name)
	if !ok {
		t.Fatalf("applet %s is in the table but not in the registry", name)
	}
	var stdout, stderr bytes.Buffer
	// A temporary directory as the operand where one is wanted, so an applet
	// that reads or writes has something harmless to work on -- and as the working
	// directory, so one that writes beside it does so there. `ln -s DIR` links DIR
	// into the working directory, and that was this package's source tree.
	t.Chdir(t.TempDir())
	err := applet.Run(context.Background(), []string{option, t.TempDir()},
		strings.NewReader(""), &stdout, &stderr)
	reported := stderr.String()
	if err != nil {
		reported += err.Error()
	}
	return reported
}

// Every option the table claims must actually be accepted.
//
// This is what stops the table becoming a second, stale version of the truth.
// It runs the applet rather than reading its source, so an option removed from
// the code fails here even though both files still look consistent.
func TestDeclaredOptionsAreAccepted(t *testing.T) {
	for _, name := range appletNames(t) {
		if launchesSomething[name] {
			continue
		}
		command, _ := capability.Lookup(name)
		for _, flag := range command.Short {
			if runsUntilStopped[name+" -"+string(flag)] {
				continue
			}
			t.Run(name+" -"+string(flag), func(t *testing.T) {
				if reported := runWithOption(t, name, "-"+string(flag)); refusedTheOption(reported) {
					t.Fatalf("%s claims -%c and refused it: %s", name, flag, reported)
				}
			})
		}
		for _, long := range command.LongNames() {
			if runsUntilStopped[name+" --"+long] {
				continue
			}
			t.Run(name+" --"+long, func(t *testing.T) {
				if reported := runWithOption(t, name, "--"+long); refusedTheOption(reported) {
					t.Fatalf("%s claims --%s and refused it: %s", name, long, reported)
				}
			})
		}
	}
}

// Options this test must not run, because they do not return by themselves. `xargs -p`, and
// GNU's --interactive for it, asks at the console, which no test can answer, and opened it and
// waited there;
// TestXargs_asksAtTheConsole in internal/applets holds the claim instead, against a console of
// its own. `tail -F` follows a FILE until it is stopped, one it cannot open too, and a
// directory is such a FILE; TestTail_followsAsBusyboxDoes holds it, and stops it.
var runsUntilStopped = map[string]bool{"xargs -p": true, "xargs --interactive": true, "tail -F": true}

// Applets this test must not run, because running them starts a process.
//
// su launches something: -t starts a shell and waits for it, and -W or -c under
// the runas verb raises a consent dialog that no test can answer. Its options are
// held instead by TestPlanElevation_assemblesTheCommandLine and
// TestPlanElevation_refuses in internal/applets, which measure the same claims --
// every option accepted, -Z refused -- against the same code, without starting
// anything. The registry only carries su on Windows, so that entry is never
// consulted elsewhere.
//
// httpd does not launch a process; it *becomes* a server. `httpd -h DIR` is a
// complete, valid invocation, so with a directory as its operand it bound 8080
// and served until the 10-minute test timeout killed the package. Its options are
// held instead by TestHttpd_acceptsItsDeclaredOptions in internal/applets, which
// runs the same code against a context that is already cancelled.
//
// sudo launches Windows's sudo.exe where no SSH session lends elevation, given every argument, -Z
// among them, and itself where one does. Its options are held instead by TestSudo_* in
// internal/applets, against a runner that launches nothing.
//
// crond runs until it is told to stop, and crontab -e is an editor and -r removes a crontab. Their
// options are held by TestCrond_takesItsOptions and TestCrontab_* in internal/applets.
var launchesSomething = map[string]bool{"su": true, "httpd": true, "sudo": true, "crond": true, "crontab": true}

// And an option the table does not claim must be refused, or the claim is not
// saying anything. An applet that accepts everything would pass the test above
// while the table told the user nothing true.
//
// `-Z` is used because no applet here implements it and it is not a digit, so it
// cannot be mistaken for a count.
func TestUndeclaredOptionsAreRefused(t *testing.T) {
	// Applets that do not refuse an unknown option *as an option*, each for a
	// reason of its own, all of them recorded in docs/support-matrix.md's third
	// column. They claim no options either, so there is nothing to contradict --
	// this list exempts them from the contradiction test, not from the table.
	//
	// chmod, sed and pwd are here because measurement disagreed with that column
	// and measurement wins. chmod reads a word like `-Z` as its MODE, as busybox's
	// does, because `-w` is one, so `-Z` comes back as `invalid mode '-Z'`. sed has
	// no option parsing at all: the first operand is the script, so it is
	// `unsupported sed script: -Z`. `pwd -Z` simply succeeds, which the column does
	// say.
	noOptionParsing := map[string]bool{
		"echo": true, "printf": true, "yes": true, "true": true, "false": true,
		"test": true, "[": true, "sleep": true, "printenv": true,
		"posixpath": true, "winpath": true,
		"chmod": true, "pwd": true, "sed": true,
		// find refuses it, but as an unsupported *expression* rather than an
		// option, so the wording this test looks for is deliberately absent.
		"find": true,
		// expr has no options at all: every argument is a term of the
		// expression, so `-Z` is a string and the refusal is a syntax error
		// about the word after it. Which is the right refusal, just not the one
		// this test looks for.
		"expr": true,
		// dd has no options at all: every argument is a name=value operand, so `-Z` is
		// refused as an unrecognised operand rather than as an option. Which is the
		// right refusal, just not the one this test looks for.
		"dd": true,
		// sync reads no arguments at all, as busybox's plain one reads none: every one,
		// `-Z` too, is ignored, and that is said.
		"sync": true,
		// ttysize reads no options either: each operand is w, h or nothing, `-Z` among them.
		"ttysize": true,
		// reset reads no arguments, as busybox's reads none, and nor does pipe_progress.
		"reset": true, "pipe_progress": true,
		// nohup reads no options, as busybox's reads none: `-Z` is the command, not found.
		"nohup": true,
	}
	for _, name := range appletNames(t) {
		if noOptionParsing[name] || launchesSomething[name] {
			continue
		}
		command, _ := capability.Lookup(name)
		if command.AcceptsShort('Z') {
			continue
		}
		t.Run(name, func(t *testing.T) {
			if reported := runWithOption(t, name, "-Z"); !refusedTheOption(reported) {
				t.Fatalf("%s accepted -Z, which the table does not claim: %q", name, reported)
			}
		})
	}
}

// The table must cover exactly the applets that exist. A new applet with no row
// would be drawn as an unknown command and complete nothing.
func TestEveryAppletHasARow(t *testing.T) {
	for _, name := range applets.DefaultRegistry.Names() {
		if !capability.Known(name) {
			t.Errorf("applet %s has no row in the capability table", name)
		}
	}
}

// And exactly the builtins that exist, which is the half this package cannot
// measure and so must at least keep in step by name.
func TestEveryBuiltinHasARow(t *testing.T) {
	for _, name := range runtime.BuiltinNames() {
		if !capability.Known(name) {
			t.Errorf("builtin %s has no row in the capability table", name)
		}
	}
}

func TestOptionsAreOfferedWithTheirDashes(t *testing.T) {
	// When
	got := capability.Options("ls")

	// Then
	want := []string{"-a", "-A", "-l", "-h", "-C", "-1", "-x", "-t", "-S", "-U", "-r", "-R", "-d", "-F", "-p", "-g",
		"-n", "-i", "-s", "-Q", "-q", "-c", "-u", "-X", "-v", "-L", "-H", "-k", "-w", "-T", "-m", "-b", "-I", "-B", "-o", "-G", "-f", "-N",
		"--color", "--full-time", "--group-directories-first", "--time-style", "--sort", "--time", "--hide", "--format",
		"--indicator-style", "--file-type", "--block-size", "--si", "--zero", "--show-control-chars", "--all",
		"--almost-all", "--reverse", "--human-readable", "--recursive", "--directory", "--classify", "--inode",
		"--size", "--numeric-uid-gid", "--dereference", "--dereference-command-line", "--quote-name",
		"--hide-control-chars", "--escape", "--ignore", "--ignore-backups", "--no-group", "--literal", "--kibibytes", "--width", "--tabsize"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("Options(ls) = %v, want %v", got, want)
	}
	if capability.Options("no-such-command") != nil {
		t.Fatal("an unknown command offers no options")
	}
}

func TestOperandKind(t *testing.T) {
	for _, test := range []struct {
		name string
		want capability.OperandKind
	}{
		{name: "cd", want: capability.Directory},
		{name: "mkdir", want: capability.Directory},
		{name: "rmdir", want: capability.Directory},
		{name: "ls", want: capability.AnyPath},
		{name: "cat", want: capability.AnyPath},
		{name: "not-a-command", want: capability.AnyPath},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := capability.OperandKindOf(test.name); got != test.want {
				t.Fatalf("OperandKindOf(%q) = %v, want %v", test.name, got, test.want)
			}
		})
	}
}

func appletNames(t *testing.T) []string {
	t.Helper()
	names := applets.DefaultRegistry.Names()
	if len(names) == 0 {
		t.Fatal("the registry is empty")
	}
	return names
}

// The tests here run every applet with every option it has, so they are given a home of their own: crond's
// made a directory in the real one before this.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "nemosh-capability-home-*")
	if err != nil {
		panic(err)
	}
	for _, name := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME"} {
		os.Setenv(name, home)
	}
	status := m.Run()
	os.RemoveAll(home)
	os.Exit(status)
}

// Every row is a command this shell ships, and every one of them is measured.
//
// This used to allow one exception -- `ssh`, marked External, transcribed from
// its own usage output because nothing could run it to check. That row now lives
// in completions/ssh.toml, where unverifiable data belongs and carries its
// provenance. The test that pinned the exception at exactly [ssh] is this one,
// rewritten to say there are none: an escape hatch nobody uses is one nobody can
// widen.
func TestEveryRowIsMeasured(t *testing.T) {
	// Given: the names the drift tests above actually exercise.
	measured := map[string]bool{}
	for _, name := range appletNames(t) {
		measured[name] = true
	}

	// Then
	for _, name := range capability.Names() {
		command, _ := capability.Lookup(name)
		if command.Builtin || measured[name] || launchesSomething[name] {
			continue
		}
		t.Errorf("%s is neither an applet nor a builtin: nothing measures it, and a row nothing measures belongs in completions/", name)
	}
}

// An option that takes a file must take a value, and one that takes a value must
// be an option the command accepts. Two subsets, stated as such, so a letter
// cannot be claimed in the narrow column and missing from the wide one.
func TestValueAndFileOptionsAreSubsetsOfTheAcceptedOnes(t *testing.T) {
	for _, name := range capability.Names() {
		command, _ := capability.Lookup(name)
		t.Run(name, func(t *testing.T) {
			for _, flag := range command.ValueShort {
				if !command.AcceptsShort(flag) {
					t.Errorf("%s claims -%c takes a value but does not accept it", name, flag)
				}
			}
			for _, flag := range command.FileShort {
				if !command.TakesValue(flag) {
					t.Errorf("%s claims -%c takes a file but not a value", name, flag)
				}
			}
			for _, long := range command.ValueLong {
				if !command.AcceptsLong(long) {
					t.Errorf("%s claims --%s takes a value but does not accept it", name, long)
				}
			}
		})
	}
}
