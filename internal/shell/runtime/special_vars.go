package runtime

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/xiongnemo/nemosh/internal/osrand"
)

// The variables the shell computes rather than stores: $RANDOM, $SRANDOM, $SECONDS, $PPID,
// $FUNCNAME, $LINENO, $EPOCHSECONDS and $EPOCHREALTIME, and the $PIPESTATUS array.
//
// All four were simply unset, which reads as the empty string, so `$RANDOM` in a
// script that wanted a temporary name produced the same name every time and
// `${PIPESTATUS[0]}` never reported anything about a pipeline. Unset is not a lie
// the way `read -r` was -- an unset variable *is* empty -- but it is the wrong
// answer to a question these names exist to answer.
//
// $LINENO is the line the running command starts on. Each command carries its line
// from the parser (line_numbers.go); it was unset, so `set -u` stopped any script that
// named it -- and naming it is what an error handler does.

// specialState holds what the computed variables need to be computed from.
//
// Shared by pointer like the rest of the shell's own state, so a subshell keeps
// counting from the same start rather than resetting $SECONDS to zero.
type specialState struct {
	// started is when the shell began, for $SECONDS.
	started time.Time
	// secondsOffset is what `SECONDS=n` set, so the count resumes from n rather
	// than from zero. bash allows the assignment and this follows it.
	secondsOffset int
	// random is seeded per shell rather than per read, so a script gets a
	// sequence rather than the same number twice.
	random *rand.Rand
	// pid and ppid are `$$` and `$PPID`, fixed when the shell starts, as bash fixes them.
	// A job process is given its shell's (job_state.go): `$$` in a job is the shell's pid
	// in both references, and only `$BASHPID` is the job's own.
	pid, ppid int
	// arguments are the script's own, for BASH_ARGV.
	arguments []string
	// subshells is each subshell's $BASHPID; see subshell_pid.go.
	subshells subshellPIDs
	// commands is how many commands the shell has read and run at its top level, a script's
	// lines or a session's, which a prompt's \# numbers; see promptFacts. Atomic, since a job
	// may draw a prompt while the shell counts on.
	commands atomic.Int64
}

func newSpecialState() *specialState {
	return &specialState{
		started: time.Now(),
		pid:     os.Getpid(),
		ppid:    parentProcessID(),
		// Seeded from the clock and the pid: two shells started in the same
		// millisecond should not agree, which is exactly the case a script using
		// $RANDOM for a temporary name runs into.
		random: rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), uint64(os.Getpid()))),
	}
}

// randomMaximum is bash's range for $RANDOM: 0 through 32767 inclusive.
const randomMaximum = 32768

// dynamicParameter answers the computed variables, and reports whether the name is
// one of them.
//
// Consulted after the ordinary variables, so a script that sets `RANDOM=` to
// disable something of its own still sees what it set. The one exception is that
// assigning to RANDOM or SECONDS is taken as a seed or a reset rather than stored;
// see assignSpecialVar.
func (r *Runtime) dynamicParameter(name string) (string, bool) {
	if r.special == nil {
		return "", false
	}
	switch name {
	case "RANDOM":
		return strconv.Itoa(r.special.random.IntN(randomMaximum)), true
	case "SRANDOM":
		// bash 5.1's: 32 bits from the system's generator each time, which nothing seeds.
		return strconv.FormatUint(uint64(secureRandom32()), 10), true
	case "SECONDS":
		elapsed := int(time.Since(r.special.started).Seconds())
		return strconv.Itoa(elapsed + r.special.secondsOffset), true
	case "PPID":
		return strconv.Itoa(r.special.ppid), true
	case "BASHPID":
		// The process running this, where `$$` is the shell's: bash's, which busybox has
		// not got. A job that is a process has its own, and a subshell a number; see
		// subshell_pid.go.
		return strconv.Itoa(r.processID()), true
	case "FUNCNAME":
		// The function running now, which is busybox's `$FUNCNAME` and the first
		// element of bash's array; empty, and so unset, outside one. It used to be
		// empty everywhere, with no error, so a `log()` that named its caller named
		// nothing.
		if r.params != nil && r.params.function != "" {
			return r.params.function, true
		}
		return "", false
	case "LINENO":
		return strconv.Itoa(r.currentLine()), true
	case "BASH_COMMAND":
		// bash's, which busybox has not got; see enterCommand.
		return r.bashCommand(), true
	case "BASH_SUBSHELL":
		return strconv.Itoa(r.subshellDepth), true
	case "SHELLOPTS", "BASHOPTS":
		return r.optionList(name), true
	case "BASH_SOURCE", "BASH_LINENO":
		// The first element, as a bare array name is; see call_stack.go.
		if stack, _ := r.callStackArray(name); len(stack) > 0 {
			return stack[0], true
		}
		return "", false
	case "EPOCHSECONDS":
		// Both references have these two, and a timestamp without forking `date` is
		// what they are for. EPOCHREALTIME has six decimal places, as both give it.
		return strconv.FormatInt(time.Now().Unix(), 10), true
	case "EPOCHREALTIME":
		now := time.Now()
		return fmt.Sprintf("%d.%06d", now.Unix(), now.Nanosecond()/1000), true
	case "$":
		// `$$`, the shell's own process id. Answered here rather than in either
		// expansion switch, because there are two of them -- the braced path and the
		// bare one -- and a special parameter that only one knows about is how `$$`
		// came to work inside `${...}` and not on its own.
		return strconv.Itoa(r.special.pid), true
	}
	return r.bashParameter(name)
}

// assignSpecialVar intercepts a write to one of the computed names, and reports
// whether it handled it.
//
// RANDOM reseeds and SECONDS resets, which is what bash does; storing the value
// instead would make the next read return a constant, and a `$RANDOM` that is
// always 4 is the kind of thing that gets noticed after the damage. PPID is
// read-only in bash, and in bash mode, through the ordinary readonly path so the
// diagnostic is the same one every other read-only name gets (setBashStartupVariables);
// busybox's takes an assignment, as nemosh's and sh's do.
func (r *Runtime) assignSpecialVar(name, value string) bool {
	if r.special == nil {
		return false
	}
	switch name {
	case "BASH_ARGV0":
		// bash's way to change $0.
		if r.params == nil {
			return false
		}
		r.params.name = value
		return true
	case "RANDOM":
		seed, err := strconv.ParseUint(value, 10, 64)
		if err != nil {
			return false
		}
		r.special.random = rand.New(rand.NewPCG(seed, seed))
		return true
	case "SECONDS":
		offset, err := strconv.Atoi(value)
		if err != nil {
			return false
		}
		r.special.started, r.special.secondsOffset = time.Now(), offset
		return true
	case "SRANDOM":
		// An assignment does nothing, as in bash: there is no seed to give it.
		return true
	}
	return false
}

// secureRandom32 is SRANDOM's number, from the system's random bytes, which do not fail.
func secureRandom32() uint32 {
	var bytes [4]byte
	_, _ = osrand.Read(bytes[:])
	return binary.LittleEndian.Uint32(bytes[:])
}

// recordPipeStatus fills $PIPESTATUS, which is the only way to find out that the
// first stage of `false | true` failed -- `$?` reports the last stage and always
// will.
//
// Set for a single command too, as a one-element array: bash does, and a script
// that reads `${PIPESTATUS[0]}` after a plain command should not get the leftovers
// of the pipeline before it.
func (r *Runtime) recordPipeStatus(statuses ...int) {
	if r.arrays == nil {
		return
	}
	// Written over where it holds as many, which is nearly every command after the first:
	// a new array and a map for it, every command, was most of what a loop's bookkeeping
	// allocated. The indices stay, so the order kept of them does.
	if array, ok := r.arrays.indexed["PIPESTATUS"]; ok && !array.unassigned && holdsIndicesUpTo(array, len(statuses)) {
		for index, status := range statuses {
			array.elements[int64(index)] = strconv.Itoa(status)
		}
		return
	}
	elements := make([]string, 0, len(statuses))
	for _, status := range statuses {
		elements = append(elements, strconv.Itoa(status))
	}
	r.arrays.set("PIPESTATUS", elements)
}

// holdsIndicesUpTo reports whether array is exactly the indices 0 to count-1.
func holdsIndicesUpTo(array *indexedArray, count int) bool {
	if len(array.elements) != count {
		return false
	}
	for index := range int64(count) {
		if _, ok := array.elements[index]; !ok {
			return false
		}
	}
	return true
}
