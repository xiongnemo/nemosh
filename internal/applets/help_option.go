package applets

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/xiongnemo/nemosh/internal/capability"
	"github.com/xiongnemo/nemosh/internal/version"
)

// `--help` for every applet, answered in one place.
//
// Not fifty-eight option parsers each learning a new flag. Every applet already
// rejected `--help` in its own words -- `ls: unsupported ls option: --help`,
// `du: invalid option -- '-'`, `xargs: invalid option -- '-'` -- which is the
// first thing anyone types and the last thing they expect to be told off for. The
// registry wrapper every applet already passes through is the one place that can
// answer for all of them.
//
// The text comes from internal/capability, where the option letters are measured
// and bound to behaviour. See capability/usage.go for why it is generated rather
// than written per applet.

// helpAsDataApplets are the applets that must not answer `--help`, because for them
// an argument is data rather than an option.
//
// Measured against busybox-w32, which is the reference here:
//
//	busybox echo --help    prints `--help`
//	busybox test --help    prints nothing and exits 0 -- it asked whether the
//	                       string `--help` is non-empty, and it is
//	busybox true --help    prints nothing
//	busybox false --help   prints nothing
//
// Everything else in busybox prints usage, including `printf --help` and
// `expr --help`, so those two follow it rather than GNU -- but only alone; see
// helpAloneApplets.
func helpAsDataApplets(key string) bool {
	switch key {
	case "echo", "test", "[", "true", "false":
		return true
	}
	return false
}

// helpAloneApplets are the applets that answer `--help` only as their one argument, as
// busybox's appletlib answers it for every applet that does not parse it as an option itself
// (`argc == 2`): after printf's format, and in expr's expression, it is data, and in find's it may be
// -exec's. `printf -v comp "%q" --help`, which cobra's completion scripts run on every option they
// offer, printed printf's usage into comp.
func helpAloneApplets(key string) bool {
	switch key {
	case "printf", "expr", "find":
		return true
	}
	return false
}

// optionsEndAtOperand are the applets whose first operand is a program to run, or awk's, and what
// follows it that program's: `env git --help` is git's.
func optionsEndAtOperand(key string) bool {
	switch key {
	case "awk", "env", "flock", "nice", "nohup", "sudo", "time", "timeout", "watch", "xargs":
		return true
	}
	return false
}

// optionAsked reports whether word, --help or --version, stands among the arguments where the applet
// would read an option.
//
// Only before `--`, and only as the whole word. `grep -- --help file` is searching
// for the string `--help`, and `grep --help-me` is a mistyped option that its own
// parser should complain about by name rather than have swallowed here. Nor is it asked where
// the word is another option's value, `grep -e --help`, which the capability table knows.
func optionAsked(name string, args []string, word string) bool {
	if !slices.Contains(args, word) || helpAsDataApplets(name) {
		return false
	}
	if helpAloneApplets(name) {
		return len(args) == 1
	}
	command, _ := capability.Lookup(name)
	for index := 0; index < len(args); index++ {
		switch arg := args[index]; {
		case arg == word:
			return true
		case arg == "--":
			return false
		case len(arg) < 2 || arg[0] != '-':
			if optionsEndAtOperand(name) {
				return false
			}
		case strings.HasPrefix(arg, "--"):
			if slices.Contains(command.ValueLong, arg[2:]) {
				index++
			}
		default:
			for at, letter := range arg[1:] {
				if !command.EndsWord(letter) {
					continue
				}
				if at+2 == len(arg) && command.TakesValue(letter) {
					index++
				}
				break
			}
		}
	}
	return false
}

// answersOption answers --help and --version for an applet, and reports whether one was asked for.
//
// NAME --version is a line and status 0, which is how a script asks whether a program is GNU's:
// `ls --version >/dev/null 2>&1`. busybox's tar has the same line, `tar (busybox) 1.38.0`, and its
// other applets take it for an unknown option. sed has busybox's own answer, which configure scripts
// look for.
func answersOption(name string, args []string, stdout io.Writer) bool {
	if optionAsked(name, args, "--help") && writeUsage(name, stdout) {
		return true
	}
	if !optionAsked(name, args, "--version") {
		return false
	}
	if command, _ := capability.Lookup(name); command.AcceptsLong("version") {
		return false
	}
	io.WriteString(stdout, VersionLine(name))
	return true
}

// VersionLine is what NAME --version prints.
func VersionLine(name string) string { return fmt.Sprintf("%s (nemosh) %s\n", name, version.Current()) }

// writeUsage answers a help request, and reports whether it could.
//
// An applet with no usage entry is not silently given an empty page: the usage test
// in internal/capability requires an entry for every non-builtin row, so a missing
// one is a failure there rather than a blank screen here.
func writeUsage(name string, stdout io.Writer) bool {
	text, ok := capability.UsageFor(name)
	if !ok {
		return false
	}
	// To stdout, and exit 0: `--help` is a request that was satisfied, so it
	// belongs where the answer to a question goes and `ls --help | head` works.
	// GNU coreutils and busybox both do this; only a *rejected* option is an error.
	_, _ = io.WriteString(stdout, strings.TrimRight(text, "\n")+"\n")
	return true
}
