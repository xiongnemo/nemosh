package runtime

import (
	"os"
	"path/filepath"
	"strconv"

	"github.com/xiongnemo/nemosh/internal/applets"
)

// bash's variables that busybox has not, and that are neither a counter nor the call stack:
// see special_vars.go and call_stack.go for those. A script that sets a name of its own among
// them has what it set, except BASH_ARGV0, whose setting is what it is for.

// computedArray is a computed variable that is an array: the call stack's three, DIRSTACK, what
// dirs prints, and GROUPS, the groups' numbers, of which Windows' answer here is id -g's one.
func (r *Runtime) computedArray(name string) ([]string, bool) {
	switch name {
	case "DIRSTACK":
		return append([]string{r.WorkingDirectory()}, r.dirStack.below...), true
	case "GROUPS":
		return []string{strconv.Itoa(applets.CurrentGroupID())}, true
	case "BASH_ARGC":
		counts, _ := r.callArguments()
		return counts, true
	case "BASH_ARGV":
		_, values := r.callArguments()
		return values, true
	}
	return r.callStackArray(name)
}

// bashParameter is one that is computed and no array.
func (r *Runtime) bashParameter(name string) (string, bool) {
	switch name {
	case "DIRSTACK", "GROUPS":
		values, _ := r.computedArray(name)
		return values[0], true
	case "BASH_ARGV0":
		if r.params == nil {
			return "", false
		}
		return r.params.name, true
	case "HISTCMD":
		// The number the line being run has in the history, and 0 where there is none.
		if !r.interactive.session {
			return "0", true
		}
		return strconv.Itoa(len(r.history.list())), true
	}
	return "", false
}

// setMachineVariables is HOSTTYPE and MACHTYPE, in the words OSTYPE and BASH_VERSINFO have.
func (r *Runtime) setMachineVariables() {
	for name, value := range map[string]string{"HOSTTYPE": bashMachine(), "MACHTYPE": bashMachine() + "-pc-msys"} {
		if _, set := r.vars[name]; !set {
			r.vars[name] = value
		}
	}
}

// setBashPath is $BASH, this program's file, in bash mode alone: a script asks after it to know
// that it is bash which runs it. A command that is $BASH is run as bash; see runsAsBash.
func (r *Runtime) setBashPath() {
	if self, err := os.Executable(); err == nil {
		r.vars["BASH"] = filepath.ToSlash(self)
	}
}

// runsAsBash is whether a command names this shell by $BASH, `"$BASH" script`, which means bash
// whatever the file is called.
func (r *Runtime) runsAsBash(name string) bool {
	return r.BashMode() && name != "" && name == r.vars["BASH"]
}
