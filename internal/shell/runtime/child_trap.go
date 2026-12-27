package runtime

import (
	"slices"
	"strings"
)

// CHLD's trap runs once for each child that ends, as bash 5.2 runs it: a program, a subshell, a
// command substitution, each stage of a pipeline and each background job. What bash would have
// forked for is counted, not what is a process here, where most commands are applets and a subshell
// is a goroutine: `trap 'echo child' CHLD; cat /dev/null` says child as it does there. The children
// of a subshell are its own and not the shell's.

// childrenEnded notes that count of them have. The trap's own do not run it again.
func (r *Runtime) childrenEnded(count int) {
	if r.signals == nil || !r.signals.children.Load() || r.trapRunning[trapCHLD] {
		return
	}
	for range count {
		r.signals.offer(childSignal)
	}
}

// childEnded is childrenEnded for a background job, which ends on a goroutine of its own.
func (b *signalInbox) childEnded() {
	if b != nil && b.children.Load() {
		b.offer(childSignal)
	}
}

// commandEnded notes the end of a command that bash forks for.
func (r *Runtime) commandEnded(name string) {
	if r.signals == nil || !r.signals.children.Load() || !bashForksFor(name) {
		return
	}
	r.childrenEnded(1)
}

// bashForksFor is whether name, which is no function's, is a program to bash. `/bin/echo` is one
// though echo is not. timeout, watch and flock are too, but what they run is counted instead.
func bashForksFor(name string) bool {
	switch name {
	case "[", "echo", "false", "printf", "test", "true":
		return false
	case "which":
		return true
	}
	return strings.Contains(name, "/") || !slices.Contains(builtinNames, name)
}
