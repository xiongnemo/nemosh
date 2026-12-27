package runtime

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/xiongnemo/nemosh/internal/shellquote"
)

// hashOptions are bash's -d, -l, -p and -t, and the -r both references have.
type hashOptions struct {
	reset, forget, list, tell bool
	path                      string
}

// hashBuiltin is busybox's hashcmd (shell/ash.c:11914): with no operand it lists where the
// commands that ran were found, a path a line, starred where a `cd` since asks for one to be
// checked again; -r forgets them all, and names after it are not looked up; a name is
// forgotten and looked up again, and one that cannot be found is "not found", status 1 --
// what a script asks it, `hash git 2>/dev/null || die "git is needed"`. As in busybox, a
// function, a builtin or an applet is found, and a name with a slash is passed over. See
// command_hash.go for the table, which until it was kept made `hash` list nothing and
// `hash -r` forget nothing.
//
// bash's others: -t prints where a name was found, -d forgets it, -l writes each entry as the
// command that puts it back, and -p PATH says where a name is, which no `cd` puts in doubt.
func (r *Runtime) hashBuiltin(args []string) int {
	options, names, ok := r.parseHashOptions(args)
	if !ok {
		return 2
	}
	pathVariable := r.vars["PATH"]
	if options.reset {
		r.commands.reset()
		if options.path == "" {
			return 0
		}
	}
	switch {
	case options.path != "":
		return r.pinCommands(options.path, names)
	case options.tell, options.forget:
		return r.hashedCommands(options, names)
	case len(names) == 0:
		for _, entry := range r.commands.listing(pathVariable) {
			fmt.Fprintln(r.streams.Stdout, entry.text(options.list))
		}
		return 0
	}
	status := 0
	for _, name := range names {
		if strings.ContainsRune(name, '/') || r.isKnownCommand(name) {
			continue
		}
		r.commands.forget(pathVariable, name)
		if _, err := r.externalCommandPath(name); err != nil {
			status = r.notHashed(name)
		}
	}
	return status
}

func (r *Runtime) parseHashOptions(args []string) (hashOptions, []string, bool) {
	var options hashOptions
	index := 0
	for ; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			index++
			break
		}
		if len(arg) < 2 || arg[0] != '-' {
			break
		}
	letters:
		for position, letter := range arg[1:] {
			switch letter {
			case 'r':
				options.reset = true
			case 'd':
				options.forget = true
			case 'l':
				options.list = true
			case 't':
				options.tell = true
			case 'p':
				options.path = arg[position+2:]
				if options.path == "" && index+1 < len(args) {
					index++
					options.path = args[index]
				}
				if options.path == "" {
					fmt.Fprintf(r.streams.Stderr, "%shash: -p: option requires an argument\n", r.diagnosticPrefix())
					return options, nil, false
				}
				break letters
			default:
				fmt.Fprintf(r.streams.Stderr, "%shash: illegal option -%c\n", r.diagnosticPrefix(), letter)
				return options, nil, false
			}
		}
	}
	return options, args[index:], true
}

// pinCommands is -p: each name is at path, whatever PATH holds.
func (r *Runtime) pinCommands(path string, names []string) int {
	if len(names) == 0 {
		fmt.Fprintln(r.streams.Stderr, "hash: usage: hash [-lr] [-p pathname] [-dt] [name ...]")
		return 2
	}
	resolved, err := r.ResolveNemoshPath(path)
	if err != nil {
		fmt.Fprintf(r.streams.Stderr, "%shash: %s: %v\n", r.diagnosticPrefix(), path, err)
		return 1
	}
	for _, name := range names {
		r.commands.pin(r.vars["PATH"], name, resolved.Native)
	}
	return 0
}

// hashedCommands is -t and -d, which are about names the table holds and look for none.
func (r *Runtime) hashedCommands(options hashOptions, names []string) int {
	if len(names) == 0 {
		letter := "-t"
		if !options.tell {
			letter = "-d"
		}
		fmt.Fprintf(r.streams.Stderr, "%shash: %s: option requires an argument\n", r.diagnosticPrefix(), letter)
		return 1
	}
	status := 0
	for _, name := range names {
		entry, known := r.commands.entry(r.vars["PATH"], name)
		switch {
		case !known:
			status = r.notHashed(name)
		case !options.tell:
			r.commands.forget(r.vars["PATH"], name)
		case options.list:
			fmt.Fprintln(r.streams.Stdout, listedCommand{name: name, hashedCommand: entry}.text(true))
		case len(names) > 1:
			fmt.Fprintf(r.streams.Stdout, "%s\t%s\n", name, filepath.ToSlash(entry.native))
		default:
			fmt.Fprintln(r.streams.Stdout, filepath.ToSlash(entry.native))
		}
	}
	return status
}

func (r *Runtime) notHashed(name string) int {
	fmt.Fprintf(r.streams.Stderr, "%shash: %s: not found\n", r.diagnosticPrefix(), name)
	return 1
}

// listedCommand is an entry of the table and the name it is kept by.
type listedCommand struct {
	name string
	hashedCommand
}

// text is the entry's line: its path, starred when it is to be checked again, or, for reuse, the
// command that puts it back.
func (c listedCommand) text(reuse bool) string {
	path := filepath.ToSlash(c.native)
	if reuse {
		return "builtin hash -p " + shellquote.Reusable(path) + " " + c.name
	}
	if c.rehash {
		return path + "*"
	}
	return path
}
