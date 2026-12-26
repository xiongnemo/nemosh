package applets

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// make, which busybox-w32 has as Ron Yorston's pdpmake (miscutils/make.c), a POSIX make with some
// of GNU's: conditionals, `:=` and `+=`, include, double-colon rules, wildcards, inference rules
// that chain, $^ and $+. It is followed here: the names and rules a makefile is read into
// (make_names.go), macros (make_macro.go), the lines (make_read.go) and what they say
// (make_parse.go, make_targets.go), inference rules and make's own (make_infer.go), what is out
// of date (make_build.go), and running the commands (make_run.go). --posix, or .POSIX first in
// the makefile, is POSIX's make and no more, as there.
//
// Two things differ. What is GNU make's alone is refused by name, its functions and its pattern
// rules, where busybox's makes nothing of `$(wildcard *.c)` and a file called `%.o`. And the name
// is left to a make on PATH, which is GNU's, almost always, as most makefiles are: see
// YieldsToProgram. pdpmake, busybox's other name for its own, is always this one.

func newMakeApplet() Applet    { return makeApplet("make") }
func newPdpmakeApplet() Applet { return makeApplet("pdpmake") }

func makeApplet(name string) Applet {
	return simpleApplet{name: name, runContext: func(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
		m := &maker{ctx: ctx, view: ProcessViewFromContext(ctx), name: name, stdin: stdin, stdout: stdout, stderr: stderr,
			names: map[string]*makeName{}, macros: map[string]*makeMacro{}, environ: map[string]string{}}
		return m.run(args)
	}}
}

// YieldsToProgram is whether a program on PATH called name is run before the applet of that name:
// make, whose makefiles are GNU make's more often than not, so a machine that has GNU make keeps
// it and one that has none still has a make.
func YieldsToProgram(name string) bool { return name == "make" }

type maker struct {
	ctx            context.Context
	view           ProcessView
	name           string
	stdin          io.Reader
	stdout, stderr io.Writer
	makeOptions

	// directory is where -C went, and environ what make adds to its commands' environment.
	directory string
	environ   map[string]string

	names      map[string]*makeName
	nameOrder  []*makeName
	macros     map[string]*makeMacro
	macroOrder []*makeMacro
	// first is the target to make when none is asked for.
	first *makeName

	// source is the makefile being read, command the command being run, for what is said of them,
	// and conditions the ifdefs the line being read is inside.
	source     *makeSource
	command    *makeCommand
	conditions []makeCondition
	seenFirst  bool

	// including is set while an include's file is made, and recursive by expanding $(MAKE).
	including, recursive bool
}

func (m *maker) posix2017() bool { return m.posix && m.pragma.year2017 }

// at is the line a message is about: a command's, or the one being read.
func (m *maker) at() string {
	switch {
	case m.command != nil:
		return fmt.Sprintf("(%s:%d): ", m.command.makefile, m.command.line)
	case m.source != nil && !m.source.builtin:
		return fmt.Sprintf("(%s:%d): ", m.source.name, m.source.shown)
	}
	return ""
}

// failf is an error that ends make, status 2.
func (m *maker) failf(format string, args ...any) error {
	return ExitStatusMessage(2, fmt.Errorf("%s%s", m.at(), fmt.Sprintf(format, args...)))
}

// diagnose says on stderr what make goes on after, and warnf on stdout, as busybox's does.
func (m *maker) diagnose(format string, args ...any) {
	fmt.Fprintf(m.stderr, "%s: %s%s\n", m.name, m.at(), fmt.Sprintf(format, args...))
}

func (m *maker) warnf(format string, args ...any) {
	fmt.Fprintf(m.stdout, "%s: %s%s\n", m.name, m.at(), fmt.Sprintf(format, args...))
}

func (m *maker) run(args []string) error {
	arguments, err := m.readOptions(args)
	if err != nil {
		return err
	}
	if err := m.parse(&makeSource{rest: m.builtinRules(), builtin: true}, 0); err != nil {
		return err
	}
	m.setMacro("SHELL", "/bin/sh", makeBuiltin, false)
	m.setMacro("MAKE", m.itself(), makeBuiltin, false)
	if err := m.setCurrentDirectory(); err != nil {
		return err
	}
	if err := m.readMakefiles(); err != nil {
		return err
	}
	if m.printing {
		m.printAll()
	}
	m.markSpecial(".SILENT", &m.silent, func(name *makeName) { name.silent = true })
	m.markSpecial(".IGNORE", &m.ignoring, func(name *makeName) { name.ignore = true })
	m.markSpecial(".PRECIOUS", &m.precious, func(name *makeName) { name.precious = true })
	if !m.posix2017() {
		m.markSpecial(".PHONY", new(bool), func(name *makeName) { name.phony = true })
	}
	targets := []*makeName{}
	for _, argument := range arguments {
		if strings.Contains(argument, "=") {
			if m.posix && len(targets) > 0 {
				return m.failf("macro assignments must precede targets")
			}
			continue
		}
		target, err := m.intern(argument)
		if err != nil {
			return err
		}
		targets = append(targets, target)
	}
	if len(targets) == 0 {
		if m.first == nil {
			return m.failf("no targets defined")
		}
		targets = append(targets, m.first)
	}
	var result makeResult
	for _, target := range targets {
		made, err := m.make(target, 0)
		if err != nil {
			return err
		}
		result.add(made)
	}
	if result.failed {
		return ExitStatus(1)
	}
	return nil
}

// itself is $(MAKE): the name make was run by, or pdpmake where a program on PATH would answer to
// make instead of this.
func (m *maker) itself() string {
	if YieldsToProgram(m.name) {
		if _, found := programFor(m.ctx, m.name); found {
			return "pdpmake"
		}
	}
	return m.name
}

// setCurrentDirectory is $(CURDIR), and the environment's when it has one that is another's.
func (m *maker) setCurrentDirectory() error {
	if m.posix2017() {
		return nil
	}
	native, err := m.resolve(".")
	if err != nil {
		return err
	}
	directory := filepath.ToSlash(filepath.Clean(native))
	if inherited, set := m.view.LookupEnv("CURDIR"); set && !m.environmentWins && inherited != directory {
		m.environ["CURDIR"] = directory
	}
	m.setMacro("CURDIR", directory, makeBuiltin, false)
	return nil
}

// readMakefiles reads the ones -f names, `-` being standard input, or the first that is there of
// PDPmakefile, which POSIX's mode has not, makefile and Makefile.
func (m *maker) readMakefiles() error {
	if len(m.makefiles) == 0 {
		for _, name := range []string{"PDPmakefile", "makefile", "Makefile"} {
			if name == "PDPmakefile" && m.posix {
				continue
			}
			if data, err := m.readFile(name); err == nil {
				return m.parse(&makeSource{name: name, rest: data}, 0)
			}
		}
		return m.failf("no makefile found")
	}
	for _, name := range m.makefiles {
		var data string
		var err error
		if shown := name; name == "-" {
			name = "stdin"
			var read []byte
			read, err = io.ReadAll(contextReader{ctx: m.ctx, reader: m.stdin})
			data = string(read)
		} else if data, err = m.readFile(shown); err != nil {
			return cannotOpen(shown, err)
		}
		if err != nil {
			return err
		}
		if err := m.parse(&makeSource{name: name, rest: data}, 0); err != nil {
			return err
		}
	}
	return nil
}

// markSpecial marks each name a special target lists, or with none listed sets the option that
// does the same for all of them.
func (m *maker) markSpecial(name string, option *bool, mark func(*makeName)) {
	special := m.names[name]
	if special == nil || *option {
		return
	}
	marked := false
	for _, rule := range special.rules {
		for _, need := range rule.needs {
			mark(need)
			marked = true
		}
	}
	*option = !marked
}

// changeDirectory is -C, each from where the one before went.
func (m *maker) changeDirectory(name string) error {
	info, err := m.stat(name)
	if err == nil && !info.IsDir() {
		err = &os.PathError{Op: "chdir", Path: name, Err: os.ErrNotExist}
	}
	if err != nil {
		return fmt.Errorf("can't chdir to %s: %s", name, causeText(err))
	}
	native, err := m.resolve(name)
	if err == nil {
		m.directory = filepath.ToSlash(native)
	}
	return err
}
