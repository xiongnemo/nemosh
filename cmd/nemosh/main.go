package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/xiongnemo/nemosh/internal/applets"
	"github.com/xiongnemo/nemosh/internal/cancelio"
	"github.com/xiongnemo/nemosh/internal/shell/runtime"
	"golang.org/x/term"
)

func main() {
	// The last resort. Runtime.RunScript guards each command, and the pipeline and
	// background goroutines guard themselves, so what is left for this one is
	// everything outside a command: console attachment, option parsing, the line
	// editor, terminal restoration. A defect in any of those used to print a
	// goroutine dump, which tells the reader nothing they can act on.
	defer guardMain()
	// An SSH session that sshd started with an administrator's elevated token runs as a child of
	// this process with the token made unelevated, and this one stays to lend it sudo; see
	// runtime.DropSSHSession. Before anything else, since the child does everything else.
	if status, dropped := runtime.DropSSHSession(); dropped {
		os.Exit(status)
	}
	// This binary answers `--job` (job.go), so a background job can be a copy of it.
	runtime.AllowJobProcesses()
	signals, stopSignals := notifyInterrupts()
	defer stopSignals()
	// Joining a console has to happen before the streams are read, because it is
	// what makes them exist: a process launched without a console has no valid
	// standard handles for os.Stdin and friends to have wrapped.
	args, stdin, stdout, stderr := joinRequestedConsole(os.Args)
	// And the escapes come after, because the console to ask is the one just
	// joined. They are interpreted only where something asked; a plain console
	// window draws them as text.
	defer enableVirtualTerminal(stdout, stderr)()
	cmd := command{
		stdin:             stdin,
		stdout:            stdout,
		stderr:            stderr,
		stdinIsTerminal:   term.IsTerminal(int(stdin.Fd())),
		stderrIsTerminal:  term.IsTerminal(int(stderr.Fd())),
		interrupts:        signals,
		consoleInterrupts: consoleInterrupts,
	}
	if err := cmd.run(context.Background(), args); err != nil {
		if signal, ok := errors.AsType[signalExit](err); ok {
			runtime.ExitBySignal(int(signal))
		}
		if status, ok := applets.StatusCode(err); ok {
			os.Exit(status)
		}
		if errors.Is(err, applets.ErrExitFalse) {
			os.Exit(1)
		}
		var status exitStatus
		if errors.As(err, &status) {
			os.Exit(int(status))
		}
		if _, reported := errors.AsType[reportedError](err); reported {
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type command struct {
	stdin           io.Reader
	stdout          io.Writer
	stderr          io.Writer
	stdinIsTerminal bool
	// stderrIsTerminal is where the prompt goes, which Windows Terminal's marks are written
	// with; see shell_integration.go.
	stderrIsTerminal bool
	interrupts       <-chan os.Signal
	// consoleInterrupts says interrupts are the console's; see interruptController.console.
	consoleInterrupts bool
	registry          applets.Registry
	state             *runtime.State
	// invocation is the command line as parseInvocation read it; see invocation.go.
	invocation invocation
	// name is sh or bash when this shell was run by that name; see shell_name.go.
	name string
	// windowSize is the terminal's columns and lines, for COLUMNS and LINES at a prompt; nil
	// asks stderr's or stdout's console. See window_size.go.
	windowSize func() (int, int, bool)
	// beforeProfiles, when a session sets it, runs as startShell is about to read a login
	// shell's profiles; see session_start.go.
	beforeProfiles func()
}

func run(ctx context.Context, args []string) error {
	cmd := command{
		stdin:           os.Stdin,
		stdout:          os.Stdout,
		stderr:          os.Stderr,
		stdinIsTerminal: term.IsTerminal(int(os.Stdin.Fd())),
	}
	return cmd.run(ctx, args)
}

func (c command) run(ctx context.Context, args []string) error {
	// Before anything reads args by position. See stripHoldOption.
	args, held := stripHoldOption(args)
	if held {
		defer c.holdConsole()
	}
	controller := &interruptController{console: c.consoleInterrupts}
	stop := make(chan struct{})
	if c.interrupts != nil {
		go func() {
			for {
				select {
				case <-c.interrupts:
					controller.interrupt()
				case <-stop:
					return
				}
			}
		}()
		defer close(stop)
	}
	// `nemosh --job <handle>` is a background job this binary started for itself; see
	// docs/design/background-processes.md. Not a user-facing option, and not in --help.
	if len(args) == 3 && args[1] == "--job" {
		return c.runJob(ctx, controller, args[2])
	}
	registry := c.registry
	if applet, ok := registry.Lookup(applets.InvocationName(args)); ok {
		return c.runDirectApplet(ctx, controller, applet, args[1:])
	}
	if applet, ok := applets.DefaultRegistry.Lookup(applets.InvocationName(args)); ok {
		return c.runDirectApplet(ctx, controller, applet, args[1:])
	}

	if len(args) > 1 {
		if shellName(args[1]) {
			c.name = args[1]
			// bash's --help and --version, which a command named bash is launched with.
			if len(args) > 2 && (args[2] == "--help" || args[2] == "--version") {
				_, err := c.infoFlag(args[2])
				return err
			}
			return c.runShell(ctx, controller, args[2:])
		}
		if applet, ok := registry.Lookup(args[1]); ok {
			return c.runDirectApplet(ctx, controller, applet, args[2:])
		}
		if applet, ok := applets.DefaultRegistry.Lookup(args[1]); ok {
			return c.runDirectApplet(ctx, controller, applet, args[2:])
		}
		if handled, err := c.infoFlag(args[1]); handled {
			return err
		}
		if args[1] == "--migrate" {
			return c.migrate(args[2:])
		}
		if args[1] == "--terminal-profile" {
			return c.terminalProfile(args[2:])
		}
	}
	// Named sh or bash, after all that: what this shell launches of itself is SELF NAME, and
	// a nemosh named bash.exe launches itself as bash.exe too.
	if name := applets.InvocationName(args); shellName(name) {
		c.name = name
	}
	return c.runShell(ctx, controller, args[1:])
}

// runShell is the shell, its command line args.
func (c command) runShell(ctx context.Context, controller *interruptController, args []string) error {
	parsed, err := parseInvocation(args)
	if err != nil {
		fmt.Fprintf(c.stderr, "nemosh: %v\n", err)
		if errors.Is(err, errInvalidOption) {
			fmt.Fprintln(c.stderr, optionHint)
		}
		return exitStatus(2)
	}
	return c.runInvocation(ctx, controller, parsed)
}

func (c command) runDirectApplet(ctx context.Context, controller *interruptController, applet applets.Applet, args []string) error {
	executionCtx, clear := controller.context(ctx)
	defer clear()
	streams := runtime.Streams{Stdin: c.stdin, Stdout: c.stdout, Stderr: c.stderr}
	var view runtime.Runtime
	var err error
	if c.state == nil {
		view, err = runtime.NewRuntime(applets.DefaultRegistry, streams)
	} else {
		view, err = runtime.NewRuntimeWithState(applets.DefaultRegistry, streams, *c.state)
	}
	if err != nil {
		return fmt.Errorf("nemosh: initialize direct applet state: %w", err)
	}
	// Pinned, so that Ctrl-C ends a call the applet already waits in; see cancelio.Pin. The
	// runtime is the applet's ProgramRunner too, as it is in the shell, so `nemosh xargs prog`
	// and vi's :! run programs; with the ProcessView alone every one was not found.
	func() {
		defer cancelio.Pin(executionCtx)()
		appletCtx := applets.WithProgramRunner(applets.WithProcessView(executionCtx, view), view)
		err = applet.Run(appletCtx, args, c.stdin, c.stdout, c.stderr)
	}()
	if runtime.IsShellInterrupt(executionCtx) {
		return exitStatus(130)
	}
	if err == nil {
		return nil
	}
	// `nemosh seq 1 100000 | head -1` succeeded and then had nowhere left to write. That is
	// how the idiom ends, not a failure of seq, and Windows reports it as a write error only
	// because it has no SIGPIPE to deliver instead.
	if runtime.IsClosedPipe(err) {
		return nil
	}
	// The same mapping the shell uses, so a direct invocation and the same
	// command inside the shell fail identically. The error itself travels on
	// unchanged, because a caller testing it for a sentinel has to keep finding
	// one; only the reporting is added here.
	if _, message := runtime.AppletFailure(applet.Name(), err); message != "" {
		fmt.Fprintln(c.stderr, message)
		if _, carriesStatus := applets.StatusCode(err); !carriesStatus {
			return reportedError{err: err}
		}
	}
	return err
}

// reportedError marks an error whose diagnostic has already been written, so
// the top level exits with it rather than printing a second, unprefixed copy.
// It keeps wrapping the original, so errors.Is and errors.As still reach it.
type reportedError struct{ err error }

func (e reportedError) Error() string { return e.err.Error() }

func (e reportedError) Unwrap() error { return e.err }

var errInputTooLarge = errors.New("input too large")

func readBoundedInput(reader io.Reader) ([]byte, error) {
	var data bytes.Buffer
	buffer := make([]byte, 32*1024)
	emptyReads := 0
	for {
		count, err := reader.Read(buffer)
		if count > 0 {
			emptyReads = 0
			if !runtime.InputSizeAllowed(data.Len() + count) {
				return nil, errInputTooLarge
			}
			data.Write(buffer[:count])
		} else if err == nil {
			emptyReads++
			if emptyReads >= 100 {
				return nil, io.ErrNoProgress
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return data.Bytes(), nil
			}
			return nil, err
		}
	}
}

func appendInteractiveLine(input *strings.Builder, line string) {
	input.WriteString(line)
}

func interactiveStatusError(status int) error {
	if status == 0 {
		return nil
	}
	return exitStatus(status)
}

type exitStatus int

func (e exitStatus) Error() string {
	return fmt.Sprintf("exit status %d", int(e))
}

// joinRequestedConsole honours --attach-console, and answers with the streams to
// use either way.
//
// A failure to join is reported and then ignored, falling back to this process's
// own streams. The alternative is an elevated shell that exits silently because
// it had nowhere to say why -- and having *a* console, even the wrong one, is
// what makes the diagnostic readable at all.
func joinRequestedConsole(argv []string) (args []string, stdin, stdout, stderr *os.File) {
	args, pid := stripAttachConsoleOption(argv)
	if pid == 0 {
		return args, os.Stdin, os.Stdout, os.Stderr
	}
	input, output, err := attachToConsoleOf(pid)
	if err != nil {
		fmt.Fprintln(os.Stderr, "nemosh:", err)
		return args, os.Stdin, os.Stdout, os.Stderr
	}
	// One handle for both output streams, because a console is one screen. They
	// are separate elsewhere so that redirecting one does not take the other,
	// and here neither can be redirected: this process was launched with no
	// standard handles at all and these are the ones it opened.
	return args, input, output, output
}
