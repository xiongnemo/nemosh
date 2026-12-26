package runtime

import (
	"strconv"
	"strings"

	"github.com/xiongnemo/nemosh/internal/proc"
)

// signalTrapTable is the signals a trap can run for, by number: the ones `kill` sends, less KILL,
// which nothing can catch. PIPE's trap runs for a write into a pipe too (pipe_trap.go), CHLD's as
// a child ends (child_trap.go) and WINCH's when the console changes size (window_trap.go).
var signalTrapTable = [...]struct {
	number int
	trap   trapName
}{
	{1, trapHUP}, {2, trapINT}, {3, trapQUIT}, {4, trapILL}, {8, trapFPE}, {10, "USR1"}, {11, trapSEGV},
	{12, "USR2"}, {13, trapPIPE}, {14, "ALRM"}, {15, trapTERM}, {childSignal, trapCHLD},
	{proc.AbortSignal, trapABRT}, {windowSignal, trapWINCH},
}

const (
	childSignal  = 17
	windowSignal = 28

	trapCHLD  trapName = "CHLD"
	trapWINCH trapName = "WINCH"
)

// signalTraps is the trap a signal number runs, if any.
func signalTraps(number int) (trapName, bool) {
	for _, row := range signalTrapTable {
		if row.number == number {
			return row.trap, true
		}
	}
	return "", false
}

// signalNumber is the number of the signal a trap name is for, or 0.
func signalNumber(name trapName) int {
	for _, row := range signalTrapTable {
		if row.trap == name {
			return row.number
		}
	}
	return 0
}

// unsentSignals are the rest of Linux's, which nothing on Windows ever sends and `kill` refuses. A
// trap for one is taken and listed, as KILL's is (trapKILL), and waits for what never comes: that
// is all it would do in most of the scripts that set one, and an empty one for TSTP, which asks for
// Ctrl-Z not to stop the script, is as good as done. Refusing it ended a `set -e` script at its first line.
// TTOU has the number 22 on Linux, which here is ABRT's; it is only listed there.
var unsentSignals = [...]struct {
	number int
	trap   trapName
}{
	{5, "TRAP"}, {7, "BUS"}, {16, "STKFLT"}, {18, "CONT"}, {19, "STOP"}, {20, "TSTP"}, {21, "TTIN"}, {22, "TTOU"},
	{23, "URG"}, {24, "XCPU"}, {25, "XFSZ"}, {26, "VTALRM"}, {27, "PROF"}, {29, "IO"}, {30, "PWR"}, {31, "SYS"},
}

// unsentSignal is the unsent signal an operand names, by its number or its name without SIG.
func unsentSignal(name string) (trapName, bool) {
	if name == "POLL" {
		name = "IO"
	}
	number, err := strconv.Atoi(name)
	for _, row := range unsentSignals {
		if err == nil && row.number == number || err != nil && string(row.trap) == name {
			return row.trap, true
		}
	}
	return "", false
}

// signalConditionName is the trap a signal's name or number is for. The second result is false for
// what is no signal at all; the name is empty for one that is but has none here, 32 to 64.
func signalConditionName(operand string) (trapName, bool) {
	name := strings.TrimPrefix(strings.ToUpper(operand), "SIG")
	if number, err := proc.ParseSignal(name); err == nil {
		if number == killSignal {
			return trapKILL, true
		}
		if trap, ok := signalTraps(number); ok {
			return trap, true
		}
	}
	if trap, ok := unsentSignal(name); ok {
		return trap, true
	}
	number, err := strconv.Atoi(operand)
	return "", err == nil && number >= 1 && number <= 64
}

const killSignal = 9
