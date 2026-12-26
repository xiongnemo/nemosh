package proc

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// The signals this build can name, for `kill`, `pkill` and `killall` alike.
//
// **One table.** There were two -- one in the kill builtin, one beside pkill -- and they agreed
// on the one thing both had wrong: each listed STOP and CONT, and each delivered them the only
// way anything is delivered here, by terminating the target. So `kill -STOP` ended the process
// it was meant to pause. busybox-w32's table has neither name (`kill -STOP` there is "bad
// signal name"), and that is the line this draws too: see ErrCannotSuspend.
//
// Short, deliberately. Windows has no signals, so each of these is a behaviour Terminate
// reproduces rather than a number a kernel understands, and a name listed here is a promise.
// It is busybox-w32's table, which has ILL, FPE, SEGV, PIPE and ABRT besides: they were an
// invalid signal to `kill` and one `trap` did not support. ABRT is AbortSignal, 22 on Windows.
//
// USR1, USR2, ALRM, CHLD and WINCH are Linux's besides, which busybox-w32 has not got, having no
// way to run a trap for any signal. This shell has one (signal_event_windows.go), so a script can
// be sent them; see Message.
var signalNumbers = [...]Signal{
	{"HUP", 1}, {"INT", 2}, {"QUIT", 3}, {"ILL", 4}, {"FPE", 8}, {"KILL", 9}, {"USR1", 10}, {"SEGV", 11},
	{"USR2", 12}, {"PIPE", 13}, {"ALRM", 14}, {"TERM", 15}, {"CHLD", 17}, {"ABRT", AbortSignal}, {"WINCH", 28},
}

// Message is whether signal is one that says something rather than ends something. A script or a
// job of this shell's that has no trap for USR1, USR2 or ALRM is still ended by it, as on Linux;
// a program that is not one has no way to be told, and `kill -USR1` of a server, which asks it to
// reopen its log, must not end it. So Terminate refuses these where nothing catches them.
func Message(signal int) bool {
	switch signal {
	case 10, 12, 14, 17, 28:
		return true
	}
	return false
}

// Ignored is whether signal does nothing to what has no trap for it.
func Ignored(signal int) bool { return signal == 17 || signal == 28 }

// signalWords are what a job ended by each signal is reported as -- `Terminated`, not
// `Done(143)` -- in the words bash and busybox on Linux both use, libc's. busybox-w32 has its
// own table, which names all but KILL and TERM bare, `SEGV`.
func signalWords(key int) (string, bool) {
	switch key {
	case 1:
		return "Hangup", true
	case 2:
		return "Interrupt", true
	case 3:
		return "Quit", true
	case 4:
		return "Illegal instruction", true
	case 8:
		return "Floating point exception", true
	case 9:
		return "Killed", true
	case 10:
		return "User defined signal 1", true
	case 11:
		return "Segmentation fault", true
	case 12:
		return "User defined signal 2", true
	case 13:
		return "Broken pipe", true
	case 14:
		return "Alarm clock", true
	case 15:
		return "Terminated", true
	case AbortSignal:
		return "Aborted", true
	}
	var zero string
	return zero, false
}

// suspendSignals are the stop-and-continue family, by name and by the Linux number a script
// written there would use.
var suspendSignals = [...]Signal{{"CONT", 18}, {"STOP", 19}, {"TSTP", 20}, {"TTIN", 21}, {"TTOU", 22}}

// ErrCannotSuspend refuses the stop-and-continue signals.
//
// Nothing beneath this shell can pause a process and resume it later: Windows has no SIGSTOP,
// NtSuspendProcess is undocumented, and SuspendThread deadlocks a target caught holding its
// heap lock (support-matrix.md, "Process control"). A STOP delivered the way every other signal
// is would *end* the target, and a CONT has nothing it could ever resume. Refusing both by name
// is the honest answer; the error says why, so it is not mistaken for a typo.
var ErrCannotSuspend = errors.New("nothing here can suspend a process, so there is no STOP and nothing for CONT to resume")

// ErrNotCaught refuses a message to a process that takes none; see Message.
var ErrNotCaught = errors.New("it catches no such signal, and Windows has none to send it")

// ErrUnknownSignal is a spec that names no signal at all.
var ErrUnknownSignal = errors.New("invalid signal")

// ParseSignal reads a signal written as a number or a name, with or without `SIG`: `9`,
// `KILL` and `SIGKILL` are the same. A script writes the number and a person writes the name.
//
// Zero is accepted. It is no signal at all: it asks whether the target exists, which is what
// `kill -0 $pid` is written for -- see Terminate.
func ParseSignal(spec string) (int, error) {
	if number, err := strconv.Atoi(spec); err == nil {
		// ABRT everywhere but Windows, which is the number a script writes.
		if number == 6 {
			return AbortSignal, nil
		}
		if number < 0 {
			return 0, fmt.Errorf("%w: %s", ErrUnknownSignal, spec)
		}
		// The table first, since 22 is ABRT on Windows and TTOU only where ABRT is 6.
		if number == 0 || isSignalNumber(number) {
			return number, nil
		}
		for _, suspend := range suspendSignals {
			if number == suspend.Number {
				return 0, fmt.Errorf("%d is SIG%s: %w", number, suspend.Name, ErrCannotSuspend)
			}
		}
		// A number is a signal only if the table has it, as busybox-w32 has it: `kill -9999`
		// was accepted, and ended its target as though by a signal of that number, status
		// 10127.
		return 0, fmt.Errorf("%w: %s", ErrUnknownSignal, spec)
	}
	name := strings.TrimPrefix(strings.ToUpper(spec), "SIG")
	for _, signal := range signalNumbers {
		if signal.Name == name {
			return signal.Number, nil
		}
	}
	for _, suspend := range suspendSignals {
		if suspend.Name == name {
			return 0, fmt.Errorf("%s: %w", name, ErrCannotSuspend)
		}
	}
	return 0, fmt.Errorf("%w: %s", ErrUnknownSignal, spec)
}

// isSignalNumber reports a number the table has.
func isSignalNumber(number int) bool {
	for _, known := range signalNumbers {
		if known.Number == number {
			return true
		}
	}
	return false
}

// Signal is one entry of the table, for listing.
type Signal struct {
	Name   string
	Number int
}

// Signals lists the table in number order, which is how `kill -l` is read.
func Signals() []Signal {
	signals := signalNumbers
	sort.Slice(signals[:], func(i, j int) bool { return signals[i].Number < signals[j].Number })
	return signals[:]
}

// SignalWord is how something ended by signal is reported: `Killed`, `Terminated`.
func SignalWord(signal int) string {
	if word, ok := signalWords(signal); ok {
		return word
	}
	return fmt.Sprintf("Signal %d", signal)
}
