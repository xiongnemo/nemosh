package runtime

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"

	"github.com/xiongnemo/nemosh/internal/shellquote"
)

func (r Runtime) command(ctx context.Context, args []string) int {
	request, operands, err := parseCommandArgs(args)
	if err != nil {
		fmt.Fprintf(r.streams.Stderr, "%scommand: %v\n", r.diagnosticPrefix(), err)
		return 2
	}
	if request.defaultPath {
		r.searchPath = defaultSearchPath()
	}
	switch {
	case len(operands) == 0:
		return 0
	case request.describe != 0 && r.BashMode():
		// bash's describes every name, where busybox's stops at the first, and is 0 when it
		// found any, 1 when none: `command -v ZZZ echo` says echo, 0.
		status := 1
		for _, name := range operands {
			var found int
			if request.describe == 'v' {
				found = r.commandV([]string{name})
			} else {
				found = r.commandVerbose(name)
			}
			if found == 0 {
				status = 0
			}
		}
		return status
	case request.describe == 'v':
		return r.commandV(operands)
	case request.describe == 'V':
		return r.commandVerbose(operands[0])
	}
	return r.runCommandResolved(ctx, operands, false)
}

// commandV answers POSIX's `command -v`: a builtin, function, or applet is
// reported by name, and anything else by the pathname the shell would launch.
// The pathname half was missing, so `command -v git` said nothing and exited 1
// while plain `git` ran -- the two disagreeing about what the shell can do.
func (r *Runtime) commandV(args []string) int {
	if len(args) == 0 {
		return 0
	}
	name := args[0]
	// An alias is answered with the definition that makes it and a reserved word with its
	// name, as busybox answers them: `command -v for` and an alias were not found. Bash mode
	// quotes it as bash's alias listing does, `alias a='it'\''s'`.
	if value, ok := r.aliases[name]; ok {
		quoted := shellquote.Ash(value)
		if r.BashMode() {
			quoted = shellquote.SingleQuoted(value)
		}
		fmt.Fprintf(r.streams.Stdout, "alias %s=%s\n", name, quoted)
		return 0
	}
	if ReservedWord(name) || r.isKnownCommand(name) {
		fmt.Fprintln(r.streams.Stdout, name)
		return 0
	}
	// A name this shell refuses is refused here too. Dispatch never reaches PATH
	// for one, so reporting a PATH hit would promise something that cannot run.
	if isUnimplementedBuiltin(name) {
		return 127
	}
	// The same lookup dispatch uses, so the two cannot drift apart again. Not found is
	// busybox's 127; see command_options.go.
	resolved, err := r.externalCommandPath(name)
	if err != nil {
		return 127
	}
	fmt.Fprintln(r.streams.Stdout, filepath.ToSlash(resolved))
	return 0
}

func (r *Runtime) isKnownCommand(name string) bool {
	if isRuntimeBuiltin(name) {
		return true
	}
	// The function dispatch would call, as type asks it; a name with a slash is a path.
	if _, found := r.calledFunction(name); found {
		return true
	}
	_, ok := r.lookupApplet(name)
	return ok
}

// builtinNames is the one list of what this shell runs without consulting PATH.
// `help` prints it and isRuntimeBuiltin answers from it, so the two cannot
// disagree about what a builtin is.
//
// `return` belongs here even though it is dispatched from controlFlowBuiltin
// rather than the switch in runCommandResolved: this answers `command -v` and
// `type`, and leaving it out had them report a builtin that plainly works as
// absent.
var builtinNames = []string{
	":", ".", "alias", "bind", "break", "builtin", "caller", "cd", "command", "compgen", "complete", "compopt", "continue", "declare", "disown", "enable", "eval", "exec",
	"exit", "export", "fc", "getopts", "hash", "help", "history", "jobs", "let", "local", "logout",
	"pushd", "popd", "dirs", "mapfile", "readarray",
	"pwd", "read",
	"readonly", "return", "set", "shift", "shopt", "source", "time", "timeout", "times", "title", "trap", "type", "typeset",
	"flock", "watch",
	"kill", "umask", "unalias", "unset", "wait", "which",
	// bash-completion's helpers, which completion scripts call; see completion_helpers.go.
	"_get_comp_words_by_ref", "_init_completion", "_filedir", "__ltrim_colon_completions",
}

func isRuntimeBuiltin(name string) bool {
	for _, builtin := range builtinNames {
		if builtin == name {
			return true
		}
	}
	return false
}

// isSpecialBuiltin is whether name is a special builtin as busybox's ash marks one: POSIX's,
// times among them, and ash's own local, with source for `.`. An assignment in front of one
// stays, and an error in one, a redirection's too, ends a script. times and local were
// plain, so `E=x local v` left E unset and `local v 2>/no/such/dir` went on.
func isSpecialBuiltin(name string) bool {
	switch name {
	case ":", ".", "break", "continue", "eval", "exec", "exit", "export", "local", "readonly", "return", "set", "shift", "source", "times", "trap", "unset":
		return true
	default:
		return false
	}
}

// BuiltinNames exposes the builtin list for Tab completion, which runs in the
// CLI and cannot reach the unexported slice. Sorted, and a copy, so a caller
// cannot reorder what the shell dispatches from.
func BuiltinNames() []string {
	names := make([]string, len(builtinNames))
	copy(names, builtinNames)
	sort.Strings(names)
	return names
}
