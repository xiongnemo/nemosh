package capability

// appletUsageTextSystem is the help of the commands about processes and the system that came after the
// others.
func appletUsageTextSystem() map[string]Usage {
	return map[string]Usage{
		"nice": {Summary: "Run a command at a lower priority, or a higher one.", Operands: "[COMMAND [ARG]...]",
			Options: map[string]string{"n": "add this to the nice value, 10 without it; -N alone is the same", "adjustment": "the same as -n"},
			Notes: []string{
				"With no COMMAND it prints its own nice value.",
				"Windows has six priority classes: 12 to 19 is idle, 4 to 11 below normal, -4 to 3 normal, -12 to -5 above normal and -19 to -13 high. A nice value reads back as its class's own, 16, 8, 0, -8 or -16.",
			}},
		"renice": {Summary: "Change the priority of a running process.", Operands: "N PID...",
			Options: map[string]string{"n": "the nice value to give, which the first operand is without it", "p": "taken: an operand is a process id", "priority": "the same as -n", "relative": "add this to each process's own", "pid": "the same as -p"},
			Notes:   []string{"N is the value itself, as Debian's has it, where busybox's -n adds it. See nice for what a value is on Windows."}},
	}
}
