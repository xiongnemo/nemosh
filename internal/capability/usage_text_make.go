package capability

// makeUsage is the help of make, which busybox-w32 has under two names; about says which this is.
func makeUsage(about string) Usage {
	return Usage{Summary: "Bring files up to date with what they are made from.", Operands: "[MACRO=VALUE]... [TARGET]...",
		Options: map[string]string{
			"C":     "go to this directory first",
			"f":     "read this makefile, - being standard input; more than one are read in order",
			"n":     "print the commands without running them, but for those with + or $(MAKE)",
			"k":     "go on after a failure with what does not depend on it",
			"i":     "take no notice of a command that fails",
			"s":     "do not print the commands",
			"q":     "run nothing, and say by the status, 1, that something is out of date",
			"t":     "touch what is out of date rather than make it",
			"e":     "let the environment win over the makefile",
			"r":     "leave out the built-in rules",
			"S":     "stop at a failure, which is the default; the later of -k and -S counts",
			"p":     "print every macro and target",
			"j":     "accepted: one command is run at a time",
			"x":     "allow one more thing in POSIX's mode: macro_name, target_name, command_comment, empty_suffix, windows, posix_2017",
			"posix": "be POSIX's make and no more; given first, or as .POSIX: at the top of the makefile",
		},
		Notes: []string{
			about,
			"With no -f it reads PDPmakefile, makefile or Makefile. Each command is run by sh -c, @ before it not to print it, - to go on when it fails, + to run it under -n too.",
			"It is busybox-w32's, pdpmake: POSIX's make with :=, +=, ?=, !=, ifdef and ifeq, include, double-colon rules, wildcards, $^ and $+, and inference rules, .c.o, that chain.",
			"GNU make's functions, $(wildcard) and $(shell) among them, and its pattern rules, %.o: %.c, are refused by name.",
		}}
}
