package applets

import "context"

// ProgramRunner finds a program for the applets that run a command -- env, xargs, find's -exec
// and -ok, and awk's system(), getline and pipes -- when no applet has the name. An applet never
// starts a process itself (see process_boundary_test.go): the shell does, through the Applet this
// hands back, with all it knows of launching one on Windows, the PATH search and its suffixes,
// ComSpec for a batch file, the quoting, a script's interpreter. So `xargs git add`, `find . -exec
// gofmt -l {} +` and `env GIT_PAGER=cat git log` run git and gofmt, where each was `not found`
// whatever PATH held, as busybox-w32's would have run them.
type ProgramRunner interface {
	// Program is the program a command of that name runs, if the shell can find one, looked up
	// on the PATH of the ProcessView in ctx, which env may have changed. Its Run takes the
	// environment from the ProcessView in the context it is given.
	Program(ctx context.Context, name string) (Applet, bool)
}

type programRunnerKey struct{}

// WithProgramRunner gives the applets ctx reaches a runner for the programs they run.
func WithProgramRunner(ctx context.Context, runner ProgramRunner) context.Context {
	return context.WithValue(ctx, programRunnerKey{}, runner)
}

// programFor is the program ctx's runner has for name, if it has a runner and the program.
func programFor(ctx context.Context, name string) (Applet, bool) {
	runner, ok := ctx.Value(programRunnerKey{}).(ProgramRunner)
	if !ok || runner == nil {
		return nil, false
	}
	return runner.Program(ctx, name)
}

type detachedLaunchKey struct{}

// WithDetachedLaunch asks the shell to launch the program run under ctx out of the session the
// shell is in, as nohup asks: out of every Job Object that allows it to leave, which is how an
// sshd session ends what it started, and off the console, whose closing ends what is on it.
func WithDetachedLaunch(ctx context.Context) context.Context {
	return context.WithValue(ctx, detachedLaunchKey{}, true)
}

// DetachedLaunch is whether ctx asks for the launch WithDetachedLaunch does.
func DetachedLaunch(ctx context.Context) bool {
	detached, _ := ctx.Value(detachedLaunchKey{}).(bool)
	return detached
}

type launchDirectoryKey struct{}

// WithLaunchDirectory asks the shell to launch the program run under ctx in directory, a native
// path, rather than where the shell is, as make -C asks.
func WithLaunchDirectory(ctx context.Context, directory string) context.Context {
	return context.WithValue(ctx, launchDirectoryKey{}, directory)
}

// LaunchDirectory is the directory ctx asks for, or none.
func LaunchDirectory(ctx context.Context) string {
	directory, _ := ctx.Value(launchDirectoryKey{}).(string)
	return directory
}

type priorityKey struct{}

// WithPriority asks the shell to launch the program run under ctx in a priority class, as nice asks.
func WithPriority(ctx context.Context, class uint32) context.Context {
	return context.WithValue(ctx, priorityKey{}, class)
}

// Priority is the class ctx asks for, or 0.
func Priority(ctx context.Context) uint32 {
	class, _ := ctx.Value(priorityKey{}).(uint32)
	return class
}

type unelevatedLaunchKey struct{}

// WithUnelevatedLaunch asks the shell to launch the program run under ctx with this process's token
// made unelevated, as drop asks: the Administrators group and the local administrator's group used
// only to deny, no privilege but bypassing traverse checks, and medium integrity.
func WithUnelevatedLaunch(ctx context.Context) context.Context {
	return context.WithValue(ctx, unelevatedLaunchKey{}, true)
}

// UnelevatedLaunch is whether ctx asks for the launch WithUnelevatedLaunch does.
func UnelevatedLaunch(ctx context.Context) bool {
	unelevated, _ := ctx.Value(unelevatedLaunchKey{}).(bool)
	return unelevated
}

// commandFor is what a command an applet runs names: an applet, as busybox-w32 prefers one, or
// else a program.
func commandFor(ctx context.Context, name string) (Applet, bool) {
	if applet, ok := appletFor(ctx, name); ok {
		return applet, true
	}
	return programFor(ctx, name)
}

// appletFor is the applet a command of that name runs, none for one that leaves its name to the
// program PATH has by it, as the shell's own lookup answers.
func appletFor(ctx context.Context, name string) (Applet, bool) {
	if YieldsToProgram(name) {
		if _, ok := programFor(ctx, name); ok {
			return nil, false
		}
	}
	return DefaultRegistry.Lookup(name)
}
