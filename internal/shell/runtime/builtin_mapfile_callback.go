package runtime

import (
	"context"
	"fmt"
	"strconv"

	"github.com/xiongnemo/nemosh/internal/shellquote"
)

// mapfileCalling is mapfile with -C: the lines are assigned as they are read, and before every
// -c-th the callback is run with the index the line will have and the line after it, so it finds
// in the array the lines before that one. Its status says nothing; an exit in it is the shell's.
func (r Runtime) mapfileCalling(ctx context.Context, name string, options mapfileOptions) lineResult {
	if r.isReadonly(options.name) {
		fmt.Fprintf(r.streams.Stderr, "%s%s: %s: is read only\n", r.diagnosticPrefix(), name, options.name)
		return lineResult{status: 1}
	}
	input, err := r.fds.reader(options.descriptor)
	if err != nil {
		fmt.Fprintf(r.streams.Stderr, "%s%s: %v\n", r.diagnosticPrefix(), name, err)
		return lineResult{status: 1}
	}
	if options.origin == 0 {
		r.arrays.set(options.name, nil)
	}
	ended := lineResult{}
	taken := 0
	err = readMapfileLines(ctx, input, options, func(line string) bool {
		index := options.origin + taken
		if taken++; taken%options.quantum == 0 {
			command := options.callback + " " + strconv.Itoa(index) + " " + shellquote.Ash(line)
			if status, control := r.runScriptResult(ctx, command, r.currentLine(), false, 0); control != flowNone {
				ended = lineResult{status: status, control: control}
				return false
			}
		}
		r.arrays.setElement(options.name, int64(index), line)
		return true
	})
	r.syncArrayScalar(options.name)
	r.markVarMutation(options.name)
	switch {
	case ctx.Err() != nil:
		return lineResult{status: contextStatus(ctx)}
	case err != nil:
		fmt.Fprintf(r.streams.Stderr, "%s%s: %v\n", r.diagnosticPrefix(), name, err)
		return lineResult{status: 1}
	}
	return ended
}

// mapfileCalls is whether a command is the builtin, no function of its name, and has a callback.
func (r *Runtime) mapfileCalls(args []string) bool {
	if _, found := r.calledFunction(args[0]); found {
		return false
	}
	options, err := parseMapfileOptions(args[1:])
	return err == nil && options.callback != ""
}
