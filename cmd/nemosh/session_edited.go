package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/xiongnemo/nemosh/internal/applets"
	"github.com/xiongnemo/nemosh/internal/shell/runtime"
)

// runInteractiveEdited is the session loop for a real terminal.
//
// It is a separate loop rather than a branch inside the cooked one, because the
// two get their lines in incompatible ways. The cooked loop starts a
// cancellable read and then selects on it, so an idle Ctrl-C can interrupt a
// blocked read; the editor reads keys itself and handles Ctrl-C as one of them.
// Threading the editor into that select would leave two readers competing for
// the same stdin.
//
// Everything after a line is obtained -- accumulate, parse, run, report -- is
// the same work, and is shared through runEditedLine.
func (c command) runInteractiveEdited(ctx context.Context, controller *interruptController,
	editor *lineEditor, terminal *os.File) (runErr error) {
	rt := runtime.New(applets.DefaultRegistry, runtime.Streams{Stdin: c.stdin, Stdout: c.stdout, Stderr: c.stderr})
	if err := c.startSession(ctx, rt); err != nil {
		return err
	}
	// In Windows Terminal with no profile for nemosh, asked once before the first prompt; see
	// terminal_profile_offer_windows.go.
	c.offerTerminalProfile(rt, terminal, controller)
	// Tab asks the session's `complete` specifications first; rt is read when Tab is pressed,
	// so the one in use then answers.
	// Keys are read through what bind set first, and a bind -x command runs in this session; see
	// lineedit_bind.go.
	editor.bindings = rt.MatchKeyBinding
	editor.shellCommand = func(command, line string, point int) (string, int) {
		return rt.RunKeyCommand(ctx, command, line, point)
	}
	editor.expandLine = func(line string) (string, bool) { return rt.ExpandLine(ctx, line) }
	editor.editingMode = func(vi bool) {
		if vi {
			_ = rt.SetOption(0, "vi", true)
			return
		}
		_ = rt.SetOption(0, "emacs", true)
	}
	editor.bashMode = rt.BashMode()
	editor.programmable = func(line string, point int) (runtime.ProgrammableCompletion, bool) {
		return rt.CompleteLine(ctx, line, point)
	}
	// After the rc file, so a `HISTFILE=...` in it is honoured, exported or not, as
	// both references honour it, and before the first prompt, so the first thing
	// typed already has yesterday to suggest from. Only an exported one was.
	// In bash mode ~/.nemosh_history is read after bash's; see historySources.
	sources := historySources(rt.LookupVariable, rt.BashMode(), func(path string) (string, bool) { return nativePath(rt, path) })
	for index, source := range sources {
		loaded, held := source.loadCounted()
		for _, record := range loaded {
			editor.remember(record.Line)
			rt.RecordHistoryAt(record.Line, record.When)
		}
		if index == 0 {
			rt.NoteHistoryFile(held)
		}
	}
	saved := sources[0]

	lastStatus := 0
	ignoredEOFs := 0
	var input strings.Builder
	var expander historyExpander
	var marks shellMarks
	// The console's modes as the last line read found them, which go back before the next
	// prompt; see console_modes_windows.go.
	var modes consoleModes
	defer func() { modes.putBack() }()

	for {
		// Before anything is written, so the jobs reported and the prompt have a line feed
		// that returns.
		modes.putBack()
		// Completion follows `cd`, so the directory is refreshed each round
		// rather than captured once when the editor was built. It is asked for
		// in native form: WorkingDirectory answers in the shell's view, which
		// os.ReadDir cannot open on Windows.
		editor.workingDirectory = completionDirectory(rt)
		// And the home directory, for the same reason and on the same round: HOME can be
		// exported to while the session runs.
		editor.home = completionHome(rt)
		// And the devices, which the path model can switch off entirely.
		editor.devices = completionDevices(rt)
		// And how a typed directory is read, which needs the runtime itself, and the
		// variables `$` completes to.
		editor.resolve = completionResolver(rt)
		editor.variables = rt.VariableNames
		editor.variableValue = rt.LookupVariable
		editor.setting = rt.LookupVariable
		// What this session can run changes while it runs: an rc file defines
		// aliases, a script defines functions, and PATH can be exported to. All
		// three decide the colour a command is drawn in and what a suggestion may
		// propose, so they are re-read here rather than captured once. The PATH
		// index rebuilds only when the variable actually moves.
		editor.commands.set(rt.RunnableNames())
		if value, ok := rt.LookupEnv("PATH"); ok {
			editor.commands.path.refreshWith(value, editor.resolve)
		}
		// And the host list, which changes when ~/.ssh/config is edited. Its
		// invalidation is a stat of one file per prompt, which is why it can sit
		// here and not in the keystroke path.
		// In the host's spelling: these are opened with os.Open, which cannot
		// read the shell's own /c/... form.
		if home, ok := rt.LookupEnv("HOME"); ok {
			if native, ok := nativePath(rt, home); ok {
				editor.hosts.refresh(hostSources(native))
			}
		}
		// Before the prompt, which is when bash and busybox say it too: a job that ended
		// while the last command ran, or while you were reading, gets named once here
		// instead of waiting to be discovered by `jobs`.
		rt.ReportFinishedJobs()
		// PROMPT_COMMAND before a primary prompt, bash's; see runtime.RunPromptCommand. COLUMNS
		// and LINES before it, so it reads them too.
		if input.Len() == 0 {
			c.noteWindowSize(rt)
			if result := rt.RunPromptCommand(ctx); result.Exited {
				return interactiveStatusError(result.Status)
			}
			// After it, which can leave a line unfinished too, and before Windows Terminal's
			// marks, so the prompt they mark starts a row; see prompt_partial_line_windows.go.
			c.endPartialLine(ctx, rt, lastStatus)
		}
		prompt := interactivePromptWithStatus(ctx, rt, input.Len() > 0, lastStatus)
		// Windows Terminal's marks, around a primary prompt only; see shell_integration.go.
		if input.Len() == 0 {
			prompt = c.markPrompt(&marks, rt, prompt, lastStatus)
		}
		// `set -o vi` takes effect at the next line, as busybox reads its flag for each one.
		editor.vi.on = rt.ShellOptionIsOn("vi")
		line, err := readLineInRawMode(ctx, terminal, editor, prompt)
		modes = holdConsoleModes(terminal, c.stdout, c.stderr)
		if ctx.Err() != nil {
			rt.CloseInteractive(ctx)
			return ctx.Err()
		}
		if errors.Is(err, errLineAbandoned) {
			// Ctrl-C: the partial command goes away and the prompt returns.
			input.Reset()
			continue
		}
		edited := errors.Is(err, errEditAndExecute)
		if edited {
			// C-x C-e: what the editor leaves is the line, as though typed; see
			// edit_and_execute.go. It is not history-expanded, as bash's fc runs it.
			var ok bool
			if line, ok = c.editInEditor(ctx, &rt, controller, line, editor.vi.on); !ok {
				continue
			}
			err = nil
		}
		if errors.Is(err, io.EOF) {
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
		if err != nil {
			rt.CloseInteractive(ctx)
			return fmt.Errorf("nemosh: read stdin: %w", err)
		}

		// History expansion is a textual rewrite done before the line is parsed, so the
		// shell proper never sees an unexpanded `!`. Shared with the plain loop in
		// session.go, which is the half that was forgotten on the first attempt -- and
		// which is the path a piped script takes.
		expanded, outcome := line, historyRun
		if !edited {
			expanded, outcome = applyHistoryExpansionVerifying(rt, &expander, c.stderr, line, rt.HistoryVerify())
		}
		if outcome == historyVerify {
			// histverify: the expanded line comes back to edit at the next prompt, unrun.
			editor.start = expanded
			continue
		}
		if outcome == historyPrinted && rt.HistoryRecording() {
			// A :p prints the line and records it, and it does not run.
			keepCommand(rt, editor, saved, expanded)
		}
		if outcome != historyRun {
			input.Reset()
			if outcome == historyRefused {
				lastStatus = 1
			}
			continue
		}
		line = expanded

		appendInteractiveLine(&input, line+"\n")
		script, parseErr := rt.ParseSessionInput(input.String())
		if errors.Is(parseErr, runtime.ErrIncompleteScript) {
			continue
		}
		// The whole command is remembered, not each physical line, so recalling
		// a multi-line loop brings back the loop. Both lists get it: the arrows
		// walk the editor's and `history` prints the shell's, and a user who
		// saw one would be surprised to find the other different.
		// `set +o history` keeps it out of all three, as in bash.
		if command := strings.TrimRight(input.String(), "\n"); rt.HistoryRecording() {
			keepCommand(rt, editor, saved, command)
		}
		input.Reset()
		if parseErr != nil {
			rt.ReportInteractiveParseError(parseErr)
			continue
		}
		status, exited, done := c.runEditedLine(ctx, &rt, controller, script, lastStatus, &marks)
		lastStatus = status
		// That command had the terminal in cooked mode, where a console read hands back a
		// line ending CRLF -- and the terminator of the line it consumed last is still
		// there for the editor to read as an Enter nobody pressed. Ending `wc` with Ctrl-Z
		// left a spare prompt that way. The editor spends this on one line read and only
		// against a CRLF pair, which a keyboard in raw mode does not produce.
		editor.afterCookedCommand = true
		if done != nil {
			return done
		}
		if exited {
			return interactiveStatusError(status)
		}
	}
}

// runEditedLine executes one parsed command, after PS0, and reports what the loop should do
// next: the status, whether the shell exited, and a terminal error if any. lastStatus is the
// command before's, which PS0's $? is.
//
// The Runtime is taken **by pointer**, and that is not a style choice. RunInteractive and
// CloseInteractive have pointer receivers because they carry interactive state from one
// command to the next, and `interactive` is a plain struct field rather than something
// behind a pointer like the variables and the job scope. Passed by value, this ran each
// command correctly on a copy and threw the status away, so `$?` at the prompt was zero
// after every command -- while the prompt itself, which is drawn from this function's
// return value rather than from the runtime, showed the right one.
//
// marks is where Windows Terminal's are: a command that runs is marked C as it starts, before
// PS0, and nil marks nothing.
func (c command) runEditedLine(ctx context.Context, rt *runtime.Runtime, controller *interruptController, script runtime.Script, lastStatus int, marks *shellMarks) (int, bool, error) {
	executionCtx, clear, interrupted := controller.begin(ctx)
	if interrupted {
		clear()
		fmt.Fprintln(c.stderr)
		return 130, false, nil
	}
	if !script.Empty() {
		fmt.Fprint(c.stderr, marks.executing())
	}
	fmt.Fprint(c.stderr, rt.CommandPrompt(executionCtx, lastStatus))
	result := rt.RunInteractive(executionCtx, script)
	clear()
	if ctx.Err() != nil {
		rt.CloseInteractive(ctx)
		return result.Status, false, ctx.Err()
	}
	if result.Status == 130 && runtime.IsShellInterrupt(executionCtx) {
		fmt.Fprintln(c.stderr)
	}
	return result.Status, result.Exited, nil
}

// terminalReportsOff turns off what a program can turn on in the terminal and leave on when it
// ends without the chance to turn it off -- an ssh session, its connection gone with the
// machine asleep, took Windows Terminal's so -- and the line editor cannot read: the kitty
// keyboard protocol's keys, its flags set to none, and the mouse's buttons, drags, every move
// and their SGR encoding. Windows Terminal 1.25 sends a key in the kitty protocol even to
// ConPTY, which asked for win32-input-mode, and ConPTY passes it to the session as it came, so
// Ctrl+C was ESC[99;5u -- no interrupt, at the prompt or in a command -- and Ctrl+D did not end
// the session. Measured on Terminal's OpenConsole, which passes these on to Terminal as written,
// and on Windows 10's conhost, which draws nothing for them.
//
// And win32-input-mode, which a program asks ConPTY itself for with ESC[?9001h. Codex 0.179 asks
// Terminal with DECRQM whether 9001 is set, and Terminal says it is -- OpenConsole set it there
// for its own reading -- so Codex wrote ESC[?9001h on leaving, to put back what it found; every
// release since 0.175 does, by openai/codex#67632, which is where it is reported. ConPTY
// took that as the session's own request, and every key reached the prompt as a sequence like
// ESC[13;28;13;1;0;1_ for Enter, which the editor skips whole: nothing could be typed, and
// Ctrl+C, ESC[67;0;3;1;8;1_, stopped nothing. Measured, 2026-12-18, on OpenConsole headless with a
// printf of ESC[?9001h alone: ESC[?9001l puts keys back as they were, and OpenConsole at once sets
// 9001 on Terminal again for itself. Windows 10's conhost does not take the request, and passes
// both to its terminal as written.
const terminalReportsOff = "\033[=0u\033[?1000l\033[?1002l\033[?1003l\033[?1006l\033[?9001l"

// readLineInRawMode borrows the terminal for exactly as long as the editor is reading.
//
// The editor needs raw mode to see arrows and Ctrl-R; everything else in this session --
// the command that runs next, most of all -- needs the terminal back the way it was. Putting
// the borrow and the return next to each other is what stops the two being separated again.
func readLineInRawMode(ctx context.Context, terminal *os.File, editor *lineEditor, prompt string) (string, error) {
	raw := enterRawMode(terminal)
	// Nil-safe, and deferred so a panic in the editor cannot leave the terminal raw.
	defer func() { raw.restore() }()
	// Bracketed paste for the same span, on a terminal only: what is pasted then arrives
	// marked, and goes into the line as it is (readPaste). A terminal without the mode ignores
	// the request, and a paste arrives as it always did.
	//
	// And the cursor shown, since the line is typed where it is. A program that hid it and
	// ended without showing it again -- btop4win, crashing over ssh -- left it hidden for the rest
	// of the session; under ConPTY not even hidden, but drawn wherever ConPTY last wrote text, as
	// it stops placing a cursor that is hidden. It is the escape rather than SetConsoleCursorInfo
	// because btop hid it on the alternate screen it had gone to and never left: the escape
	// reaches the screen that is showing, and the call only the buffer the handle names, the main
	// one, whose cursor the console reports visible all the while. Measured over ssh.
	//
	// And the reports such a program turned on turned off; see terminalReportsOff.
	paste := func(on bool) {
		if raw != nil && on {
			fmt.Fprint(editor.screen, "\033[?25h\033[?2004h"+terminalReportsOff)
		} else if raw != nil {
			fmt.Fprint(editor.screen, "\033[?2004l")
		}
	}
	paste(true)
	defer func() { paste(false) }()
	// A bind -x command gives the terminal back while it runs, as any command has it, and the
	// line goes on being read after it.
	editor.suspend = func(run func()) {
		paste(false)
		raw.restore()
		run()
		raw = enterRawMode(terminal)
		paste(true)
	}
	defer func() { editor.suspend = nil }()
	return editor.readLine(ctx, prompt)
}
