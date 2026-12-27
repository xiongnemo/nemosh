package runtime

import (
	"context"
	"fmt"
	"os/exec"
)

// exec's options. busybox's exec takes -a NAME, the argv[0] the program is run with, and calls
// any other letter illegal, which ends a script; bash's takes -c, an empty environment, and -l,
// a dash before argv[0], as well, and calls another letter invalid, status 2, going on, which
// bash mode keeps. They were neither, so `exec -a foo prog` ran a command named -a.

const execUsage = "exec: usage: exec [-cl] [-a name] [command [argument ...]] [redirection ...]"

// execRequest is what the options ask of the program exec runs.
type execRequest struct {
	argv0           string
	clearEnv, login bool
}

func (e execRequest) any() bool { return e.argv0 != "" || e.clearEnv || e.login }

// execRequestKey carries an execRequest to runExternal, which applies it to the program it
// launches; see applyExecRequest.
type execRequestKey struct{}

// execOptions reads exec's options. done reports that exec has answered, with status.
func (r *Runtime) execOptions(args []string) (request execRequest, command []string, status int, done bool) {
	for len(args) > 0 && len(args[0]) > 1 && args[0][0] == '-' {
		if args[0] == "--" {
			return request, args[1:], 0, false
		}
		word := args[0][1:]
		args = args[1:]
		for index := 0; index < len(word); index++ {
			switch letter := word[index]; {
			case letter == 'a':
				switch {
				case index+1 < len(word):
					request.argv0 = word[index+1:]
				case len(args) > 0:
					request.argv0, args = args[0], args[1:]
				default:
					return request, nil, r.badExecOption(letter, true), true
				}
				index = len(word)
			case letter == 'c' && r.BashMode():
				request.clearEnv = true
			case letter == 'l' && r.BashMode():
				request.login = true
			default:
				return request, nil, r.badExecOption(letter, false), true
			}
		}
	}
	return request, args, 0, false
}

// badExecOption says what is wrong with an option: busybox's words, a shell error that ends a
// script, or in bash mode bash's, with its usage, and status 2.
func (r *Runtime) badExecOption(letter byte, missing bool) int {
	switch {
	case r.BashMode() && missing:
		fmt.Fprintf(r.streams.Stderr, "%sexec: -%c: option requires an argument\n%s\n", r.diagnosticPrefix(), letter, execUsage)
		return 2
	case r.BashMode():
		fmt.Fprintf(r.streams.Stderr, "%sexec: -%c: invalid option\n%s\n", r.diagnosticPrefix(), letter, execUsage)
		return 2
	case missing:
		fmt.Fprintf(r.streams.Stderr, "%sexec: no arg for -%c option\n", r.diagnosticPrefix(), letter)
	default:
		fmt.Fprintf(r.streams.Stderr, "%sexec: illegal option -%c\n", r.diagnosticPrefix(), letter)
	}
	r.raiseShellError()
	return 2
}

// execContext is ctx carrying request to the program command runs, when what runs first under
// that name is a program. An applet, a builtin or a function keeps its own name, as busybox's
// applets choose themselves by theirs whatever -a says, and nothing they launch takes it.
func (r *Runtime) execContext(ctx context.Context, command []string, request execRequest) context.Context {
	if !request.any() {
		return ctx
	}
	if kinds := r.commandKinds(command[0]); len(kinds) == 0 || kinds[0].word != "file" {
		return ctx
	}
	if request.argv0 == "" {
		request.argv0 = command[0]
	}
	if request.login {
		request.argv0 = "-" + request.argv0
	}
	return context.WithValue(ctx, execRequestKey{}, request)
}

// applyExecRequest gives the program exec runs the argv[0] and environment its options asked
// for. A batch file's command line is cmd's, whose first word is cmd, so its argv[0] stays.
func applyExecRequest(ctx context.Context, cmd *exec.Cmd) {
	request, ok := ctx.Value(execRequestKey{}).(execRequest)
	if !ok {
		return
	}
	if cmd.SysProcAttr == nil || cmd.SysProcAttr.CmdLine == "" {
		cmd.Args[0] = request.argv0
	}
	if request.clearEnv {
		// Windows adds SYSTEMROOT, which a program cannot start without; os/exec puts it back.
		cmd.Env = []string{}
	}
}
