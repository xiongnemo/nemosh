package runtime

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"syscall"

	"github.com/xiongnemo/nemosh/internal/shellquote"
)

// trap implements the POSIX `trap` builtin over the conditions this shell
// promises: EXIT and INT (docs/design/v0-readiness.md, P0.4); the rest of busybox-w32's
// signals, HUP, QUIT, ILL, FPE, SEGV, PIPE, TERM and ABRT, and Linux's USR1, USR2, ALRM,
// CHLD and WINCH, which `kill` can send a background job or the shell (signal_inbox.go);
// the rest of Linux's, which nothing sends (unsentSignals); and ERR, which is
// not a signal at all and so needs nothing Windows lacks -- busybox and bash both
// have it, and they agree on every case measured (errTrapTriggers).
//
//	trap                     list the armed handlers, re-readable as input
//	trap ACTION COND...      arm ACTION on each condition
//	trap - COND...           reset each condition to its default
//	trap COND...             the same reset: with one operand there is no
//	                         action word to read
//	trap '' COND...          ignore each condition
//
// The action-versus-condition rule and the lone-dash reset are busybox ash's,
// from trapcmd: the action is only taken from the front when another operand
// follows it, and `LONE_DASH(action)` clears the entry rather than storing a
// command named `-`. Storing it was the old behaviour, so `trap - EXIT` left
// the handler armed and printed `-: not found` when the shell exited.
func (r *Runtime) trap(args []string) int {
	switch {
	case len(args) > 0 && args[0] == "--":
		args = args[1:]
	case len(args) > 0 && args[0] == "-l":
		// bash's `trap -l` is `kill -l`, and so is this.
		return r.listKillSignals(nil)
	case len(args) > 0 && args[0] == "-p":
		return r.printTraps(args[1:])
	case len(args) > 0 && args[0] == "-P":
		return r.printTrapActions(args[1:])
	case len(args) > 0 && len(args[0]) > 1 && args[0][0] == '-':
		// Any other option is refused, as in both references, and ends the script as a
		// special builtin's usage error does in busybox. `trap -1 EXIT` armed EXIT with a
		// command named -1, which ran as the shell exited.
		fmt.Fprintf(r.streams.Stderr, "%strap: illegal option %s\n", r.diagnosticPrefix(), args[0])
		r.raiseShellError()
		return 2
	}
	if len(args) == 0 {
		return r.listTraps()
	}
	action, conditions := "-", args
	// An unsigned number first is a condition, not an action, and every operand is then one
	// to reset, as POSIX has it and both references read it: `trap 0 2` armed INT with a
	// command named 0.
	if len(args) > 1 && !isDigits(args[0]) {
		action, conditions = args[0], args[1:]
	}
	// One operand that names no condition is an action with none to arm, to bash: its usage,
	// status 2, which bash mode takes. busybox calls it an invalid signal specification.
	if _, ok := trapConditionName(args[0]); len(args) == 1 && !ok && r.BashMode() {
		fmt.Fprintln(r.streams.Stderr, "trap: usage: trap [-Plp] [[action] signal_spec ...]")
		return 2
	}
	status := 0
	for _, condition := range conditions {
		name, ok := trapConditionName(condition)
		if !ok {
			// bash's wording, which busybox copies deliberately.
			fmt.Fprintf(r.streams.Stderr, "%strap: %s: invalid signal specification\n", r.diagnosticPrefix(), condition)
			status = 1
			continue
		}
		if name == "" {
			// 32 to 64, which bash takes and which has no name here. Saying it is
			// invalid would send the reader hunting for a typo that is not there.
			fmt.Fprintf(r.streams.Stderr, "%strap: %s: not supported by this shell\n", r.diagnosticPrefix(), condition)
			status = 1
			continue
		}
		r.setTrap(name, action)
	}
	return status
}

// printTraps is bash's `trap -p [condition...]`: the armed handlers, re-readable, all of
// them or the ones named. busybox refuses the option; here it was taken for an action, so
// `trap -p RETURN` armed RETURN with a command named -p.
func (r *Runtime) printTraps(conditions []string) int {
	if len(conditions) == 0 {
		return r.writeTraps(true)
	}
	shown := r.shownTraps()
	for _, condition := range conditions {
		if name, ok := trapConditionName(condition); ok && name != "" {
			if action, set := shown[name]; set {
				r.writeTrap(name, action, true)
			}
		}
	}
	return 0
}

// listTraps lists the armed handlers as both references order them: EXIT, the signals by
// number, then bash's DEBUG, ERR and RETURN, of which busybox has ERR, last. They were in
// the order of their names, ERR before EXIT. Bash mode lists them as bash's trap does, as -p.
func (r *Runtime) listTraps() int { return r.writeTraps(r.BashMode()) }

func (r *Runtime) writeTraps(bash bool) int {
	shown := r.shownTraps()
	names := slices.Collect(maps.Keys(shown))
	sort.Slice(names, func(a, b int) bool { return trapRank(names[a]) < trapRank(names[b]) })
	for _, name := range names {
		r.writeTrap(name, shown[name], bash)
	}
	return 0
}

// writeTrap writes one handler as busybox's `trap` lists it, or with bash set as bash's `trap
// -p` does: a signal with SIG in front, `trap -- 'echo INT' SIGINT`, and the action quoted as
// `${x@Q}` quotes it. -p wrote busybox's bare names, which neither reference does for it.
func (r *Runtime) writeTrap(name trapName, command string, bash bool) {
	action, label := shellquote.Ash(command), string(name)
	if bash {
		action = shellquote.SingleQuoted(command)
		switch name {
		case trapExit, trapERR, trapDEBUG, trapRETURN:
		default:
			label = "SIG" + label
		}
	}
	fmt.Fprintf(r.streams.Stdout, "trap -- %s %s\n", action, label)
}

// trapRank is where a trap comes in the listing.
func trapRank(name trapName) int {
	switch name {
	case trapDEBUG:
		return 1000
	case trapERR:
		return 1001
	case trapRETURN:
		return 1002
	case trapKILL:
		return int(syscall.SIGKILL)
	}
	for _, unsent := range unsentSignals {
		if unsent.trap == name {
			return unsent.number
		}
	}
	return signalNumber(name)
}

// trapKILL is a trap for KILL, which busybox-w32's table has: `trap ACTION KILL` is taken there,
// and listed, and can never run, since nothing catches KILL, and bash takes it too. It was
// refused as a signal this shell does not deliver, status 1, so under `set -e` a script's
// `trap cleanup EXIT INT TERM KILL` ended it before its first command. Setting it leaves the
// signal inbox alone (signalNumber has no number for it), so `kill -9` still ends the shell.
const trapKILL trapName = "KILL"

// trapConditionName maps an operand to the condition it names. The second
// result distinguishes an operand that is not a signal at all from one that is
// a real signal this shell does not implement; the first is empty for the
// latter. POSIX allows the signal number as well as the name, and 0 for EXIT.
//
// A signal's name is read in any case, with SIG in front or not, as both references read it:
// `trap - int` left INT's trap armed. ERR and RETURN, which are not signals, only as written,
// as busybox has ERR; DEBUG, which busybox has not got, in any case but without SIG, as bash.
func trapConditionName(operand string) (trapName, bool) {
	switch operand {
	case "ERR":
		return trapERR, true
	case "RETURN":
		return trapRETURN, true
	}
	if strings.EqualFold(operand, "DEBUG") {
		return trapDEBUG, true
	}
	if name := strings.TrimPrefix(strings.ToUpper(operand), "SIG"); name == "EXIT" || name == "0" {
		return trapExit, true
	}
	return signalConditionName(operand)
}
