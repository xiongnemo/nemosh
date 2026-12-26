package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/xiongnemo/nemosh/internal/applets"
	"github.com/xiongnemo/nemosh/internal/shell/runtime"
)

func (c command) runInteractive(ctx context.Context, controller *interruptController) (runErr error) {
	// A real terminal gets the line editor: arrows, history, Tab, and Ctrl-D or
	// Ctrl-Z to leave. Raw mode is put back on every path out, including a
	// panic, because terminal state is borrowed and leaving it raw hands the
	// next program a shell with no echo.
	//
	// Anything else -- a pipe, a file, a test -- keeps the cooked loop below,
	// which is what makes an idle Ctrl-C able to interrupt a blocked read.
	if terminal := terminalFile(c.stdin); terminal != nil {
		if editor := lineEditorFor(terminal, c.stderr, currentWorkingDirectory()); editor != nil {
			// Raw mode is entered and left around **each line read**, not held for the
			// session. A command runs between two prompts, and it must find the terminal
			// a command expects: echoing, assembling lines, and turning Ctrl-C into an
			// interrupt. Held raw, `bc` at the prompt showed nothing as it was typed,
			// never saw a line -- Enter arrives as a carriage return with no line
			// discipline to translate it -- and could not be interrupted, because
			// os.Interrupt on Windows needs ENABLE_PROCESSED_INPUT, which raw mode
			// clears. Entered here once only to find out whether the terminal allows it.
			if probe := enterRawMode(terminal); probe != nil {
				probe.restore()
				return c.runInteractiveEdited(ctx, controller, editor, terminal)
			}
		}
	}
	inputReader := newInteractiveInput(c.stdin)
	defer func() { runErr = errors.Join(runErr, inputReader.close()) }()
	rt := runtime.New(applets.DefaultRegistry, runtime.Streams{Stdin: inputReader, Stdout: c.stdout, Stderr: c.stderr})
	if err := c.startSession(ctx, rt); err != nil {
		return err
	}
	defer rt.ReceiveAtPrompt()()
	idleInterrupts := controller.idleInterrupts()
	var lineResults <-chan interactiveLine
	linePending := false
	lastStatus := 0
	ignoredEOFs := 0
	var input strings.Builder
	var expander historyExpander

sessionLoop:
	for {
		if !linePending {
			accumulated := input.Len()
			linePending = true
			lineResults = inputReader.readLine(ctx, accumulated)
		}
		// Before the prompt, as the edited loop does and as bash and busybox do: a job that
		// ended while the last command ran is named once here rather than waiting for
		// somebody to run `jobs`.
		rt.ReportFinishedJobs()
		if input.Len() == 0 {
			c.noteWindowSize(rt)
			if result := rt.RunPromptCommand(ctx); result.Exited {
				return interactiveStatusError(result.Status)
			}
		}
		fmt.Fprint(c.stderr, interactivePromptWithStatus(ctx, rt, input.Len() > 0, lastStatus))
		var lineResult interactiveLine
		for {
			if !linePending {
				accumulated := input.Len()
				linePending = true
				lineResults = inputReader.readLine(ctx, accumulated)
			}
			select {
			case <-ctx.Done():
				inputReader.reset()
				linePending = false
				rt.CloseInteractive(ctx)
				return ctx.Err()
			case <-idleInterrupts:
				if !controller.consumeIdleInterrupt() {
					continue
				}
				inputReader.reset()
				linePending = false
				input.Reset()
				fmt.Fprintln(c.stderr)
				continue sessionLoop
			case lineResult = <-lineResults:
				linePending = false
				if controller.consumeIdleInterrupt() {
					inputReader.reset()
					input.Reset()
					fmt.Fprintln(c.stderr)
					continue sessionLoop
				}
			}
			break
		}
		line, err := lineResult.text, lineResult.err
		if ctx.Err() != nil {
			rt.CloseInteractive(ctx)
			return ctx.Err()
		}
		if errors.Is(err, errInputTooLarge) {
			rt.CloseInteractive(ctx)
			fmt.Fprintln(c.stderr, "nemosh: input too large")
			return exitStatus(2)
		}
		if err != nil && !errors.Is(err, io.EOF) {
			rt.CloseInteractive(ctx)
			return fmt.Errorf("nemosh: read stdin: %w", err)
		}
		if line == "" && errors.Is(err, io.EOF) {
			if input.Len() > 0 {
				rt.CloseInteractive(ctx)
				fmt.Fprintln(c.stderr, "nemosh: unexpected end of file")
				return exitStatus(2)
			}
			if refuseEOF(rt, c.stderr, &ignoredEOFs) {
				continue
			}
			return interactiveStatusError(rt.CloseInteractive(ctx))
		}
		ignoredEOFs = 0
		// The same expansion the edited loop does. This is the path a piped script
		// takes, and giving it only to the terminal path would make `!!` depend on
		// how the shell was started.
		expanded, outcome := applyHistoryExpansion(rt, &expander, c.stderr, line)
		if outcome != historyRun {
			if outcome == historyPrinted && rt.HistoryRecording() {
				rt.RecordInteractiveLine(expanded, false)
			}
			input.Reset()
			continue
		}
		appendInteractiveLine(&input, expanded)
		script, parseErr := rt.ParseSessionInput(input.String())
		if errors.Is(parseErr, runtime.ErrIncompleteScript) {
			if errors.Is(err, io.EOF) {
				rt.CloseInteractive(ctx)
				fmt.Fprintln(c.stderr, "nemosh: unexpected end of file")
				return exitStatus(2)
			}
			continue
		}
		// Recorded here as the edited loop records it: the whole command rather than
		// each physical line, so recalling a multi-line loop brings back the loop.
		//
		// This loop did not record at all, which made `history` empty whenever the
		// shell was interactive without a terminal -- and, once history expansion
		// landed, made `!!` answer "event not found" on the very path that had just
		// run a command. An interactive session is an interactive session however its
		// lines arrive. `set +o history` stops it, as in bash.
		if rt.HistoryRecording() {
			rt.RecordInteractiveLine(strings.TrimRight(input.String(), "\n"), false)
		}
		input.Reset()
		if parseErr != nil {
			rt.ReportInteractiveParseError(parseErr)
			if errors.Is(err, io.EOF) {
				return interactiveStatusError(rt.CloseInteractive(ctx))
			}
			continue
		}
		executionCtx, clear, interrupted := controller.begin(ctx)
		if interrupted {
			clear()
			inputReader.reset()
			input.Reset()
			fmt.Fprintln(c.stderr)
			continue
		}
		fmt.Fprint(c.stderr, rt.CommandPrompt(executionCtx, lastStatus))
		result := rt.RunInteractive(executionCtx, script)
		lastStatus = result.Status
		clear()
		if ctx.Err() != nil {
			rt.CloseInteractive(ctx)
			return ctx.Err()
		}
		if result.Status == 130 && runtime.IsShellInterrupt(executionCtx) {
			inputReader.reset()
			fmt.Fprintln(c.stderr)
		}
		if result.Exited {
			return interactiveStatusError(result.Status)
		}
		if errors.Is(err, io.EOF) {
			return interactiveStatusError(rt.CloseInteractive(ctx))
		}
	}
}
