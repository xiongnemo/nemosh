package runtime

import (
	"strconv"
)

// shopt extdebug, what bash has a debugger ask for. bash-preexec and the like ask for it to look
// at a command before it runs and pass over it. It sets -E and -T, and here:
//
//   - BASH_ARGC and BASH_ARGV hold the arguments of each call going on, the innermost's first and
//     each's last first, the script's own at the end;
//   - declare -F name says the line and the file the function was defined at;
//   - a DEBUG trap that fails passes over the command it ran for, whose status is 0, and one that
//     answers 2 in a function or a sourced file returns from it.
//
// Calls that were going on when it was set are not in the arrays, as bash's are not reliable then.

// setExtDebug is the shopt's change, with the two options that go with it.
func (r *Runtime) setExtDebug(value bool) {
	r.options.extDebug, r.options.errTrace, r.options.funcTrace = value, value, value
}

// callArguments are BASH_ARGC and BASH_ARGV, both empty without extdebug.
func (r *Runtime) callArguments() (counts, values []string) {
	if !r.options.extDebug {
		return nil, nil
	}
	add := func(arguments []string) {
		counts = append(counts, strconv.Itoa(len(arguments)))
		for index := len(arguments) - 1; index >= 0; index-- {
			values = append(values, arguments[index])
		}
	}
	for frame := r.frames; frame != nil; frame = frame.outer {
		if frame.counted {
			add(frame.arguments)
		}
	}
	add(r.special.arguments)
	return counts, values
}

// debugVerdict is what the DEBUG trap's status does to the command it ran for under extdebug.
func (r *Runtime) debugVerdict(status int) (lineResult, bool) {
	if !r.options.extDebug || status == 0 {
		return lineResult{}, false
	}
	if status == 2 && (r.functionDepth > 0 || r.sourceDepth > 0) {
		return lineResult{status: status, control: flowReturn}, true
	}
	return lineResult{}, true
}
