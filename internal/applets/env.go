package applets

import (
	"context"
	"fmt"
	"io"
	"strings"
)

type envApplet struct{}

type envAssignment struct {
	name  string
	value string
}

type envInvocation struct {
	ignoreEnvironment bool
	// unset is each -u NAME, in order; one holding `=` sets instead, as busybox's putenv does.
	unset []string
	// null is -0: the environment printed with a NUL after each entry.
	null bool
	// directory is -C's, GNU's.
	directory   string
	assignments []envAssignment
	command     []string
}

func newEnvApplet() Applet     { return envApplet{} }
func (envApplet) Name() string { return "env" }

func (envApplet) Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	args, err := envSplitWords(args, ProcessViewFromContext(ctx).LookupEnv)
	if err != nil {
		return err
	}
	invocation, err := parseEnvInvocation(args)
	if err != nil {
		return err
	}
	view := deriveProcessView(ProcessViewFromContext(ctx), invocation)
	ctx = WithProcessView(ctx, view)
	if invocation.directory != "" {
		if len(invocation.command) == 0 {
			fmt.Fprintln(stderr, "env: must specify command with --chdir (-C)")
			return ExitStatus(125)
		}
		moved, native, err := enterDirectory(view, invocation.directory)
		if err != nil {
			fmt.Fprintf(stderr, "env: %v\n", err)
			return ExitStatus(125)
		}
		ctx = WithLaunchDirectory(WithProcessView(ctx, moved), native)
	}
	if len(invocation.command) == 0 {
		return printEnvironment(stdout, view.Environ(), lineEnd(invocation.null))
	}
	applet, ok := commandFor(ctx, invocation.command[0])
	if !ok {
		return commandNotFound(invocation.command[0])
	}
	return applet.Run(ctx, invocation.command[1:], stdin, stdout, stderr)
}

// parseEnvInvocation reads busybox's `env [-i0] [-u NAME]... [-] [NAME=VALUE]... [PROG ARGS]`
// (coreutils/env.c), its options in order up to the first word that is none, and
// --ignore-environment, --null and --unset for their letters. A lone `-` is -i. It took -i
// alone and refused -u and -0. -C DIR and -S STRING are GNU's; see enterDirectory and envSplitWords.
func parseEnvInvocation(args []string) (envInvocation, error) {
	options, remaining, err := parseAppletLongOptionsInOrder(args, longNames("env"), "i0", "uC")
	if err != nil {
		return envInvocation{}, err
	}
	invocation := envInvocation{ignoreEnvironment: options.has('i'), null: options.has('0'), unset: options.all('u'), directory: options.value('C')}
	if len(remaining) > 0 && remaining[0] == "-" {
		invocation.ignoreEnvironment = true
		remaining = remaining[1:]
	}
	for len(remaining) > 0 && strings.Contains(remaining[0], "=") {
		name, value, _ := strings.Cut(remaining[0], "=")
		if name == "" {
			return invocation, fmt.Errorf("invalid variable name: empty")
		}
		invocation.assignments = append(invocation.assignments, envAssignment{name: name, value: value})
		remaining = remaining[1:]
	}
	invocation.command = remaining
	return invocation, nil
}

func deriveProcessView(parent ProcessView, invocation envInvocation) staticProcessView {
	items := parent.Environ()
	if invocation.ignoreEnvironment {
		items = nil
	}
	view := newStaticProcessView(parent, items)
	for _, name := range invocation.unset {
		if key, value, found := strings.Cut(name, "="); found {
			view.set(key, value)
			continue
		}
		view.unset(name)
	}
	for _, assignment := range invocation.assignments {
		view.set(assignment.name, assignment.value)
	}
	return view
}

func printEnvironment(stdout io.Writer, items []string, end string) error {
	for _, item := range items {
		if _, err := fmt.Fprint(stdout, item, end); err != nil {
			return err
		}
	}
	return nil
}

func newPrintenvApplet() Applet {
	return printenvApplet{}
}

type printenvApplet struct{}

func (printenvApplet) Name() string { return "printenv" }
func (printenvApplet) Run(ctx context.Context, args []string, _ io.Reader, stdout, _ io.Writer) error {
	view := ProcessViewFromContext(ctx)
	end := "\n"
	// GNU's, and before the first name alone, for a name may begin with a dash.
	if len(args) > 0 && (args[0] == "-0" || args[0] == "--null") {
		args, end = args[1:], "\x00"
	}
	if len(args) == 0 {
		return printEnvironment(stdout, view.Environ(), end)
	}
	var status error
	for _, name := range args {
		value, ok := view.LookupEnv(name)
		if !ok {
			status = ErrExitFalse
			continue
		}
		fmt.Fprint(stdout, value, end)
	}
	return status
}

// unset removes name, spelled as the environment compares names: in any case on Windows.
func (v staticProcessView) unset(name string) {
	for key := range v.values {
		if environmentNamesEqual(key, name) {
			delete(v.values, key)
		}
	}
}
