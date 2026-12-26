package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"github.com/xiongnemo/nemosh/internal/shell/runtime"
)

// readEditor is read -e's: the prompt's line editor over standard input, for a line that is no
// command. Nothing in it is coloured or suggested, Tab completes the names of files alone, as
// bash's does, and it has no history of its own to walk.
func (c command) readEditor(rt runtime.Runtime) runtime.LineEditor {
	return func(ctx context.Context, terminal uintptr, prompt, text string) (string, error) {
		file := terminalFile(c.stdin)
		if file == nil || file.Fd() != terminal {
			return "", runtime.ErrNoLineEditor
		}
		editor := lineEditorFor(file, c.stderr, completionDirectory(rt))
		if editor == nil {
			return "", runtime.ErrNoLineEditor
		}
		editor.plain, editor.styling, editor.start = true, theme{}, text
		editor.home, editor.resolve, editor.setting = completionHome(rt), completionResolver(rt), rt.LookupVariable
		editor.bindings, editor.vi.on = rt.MatchKeyBinding, rt.ShellOptionIsOn("vi")
		line, err := readLineInRawMode(ctx, file, editor, prompt)
		if errors.Is(err, errEditAndExecute) {
			// C-x C-e has no command to run here, and ends the line as Enter does.
			err = nil
		}
		if errors.Is(err, errLineAbandoned) {
			interruptConsole(ctx)
		}
		return line, err
	}
}

// interruptConsole sends the console's programs the Ctrl-C that raw mode gave the editor as a key,
// so a script stopped at a read -e stops as one stopped at a plain read does, its INT trap run,
// and with it whatever else is on the console. It waits for this shell to hear of it.
func interruptConsole(ctx context.Context) {
	if windows.GenerateConsoleCtrlEvent(windows.CTRL_C_EVENT, 0) != nil {
		return
	}
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
	}
}

// completePlain is Tab in a line that is no command: a file's name from the last blank on, put in
// as it is spelled, since read does not take a shell's quoting off it.
func (e *lineEditor) completePlain(prompt string) {
	line := string(e.buffer.runes[:e.buffer.cursor])
	stem := line[strings.LastIndexAny(line, " \t")+1:]
	matches, _ := completeOperand(e.paths(), "", stem)
	switch len(matches) {
	case 0:
		fmt.Fprint(e.screen, "\a")
	case 1:
		e.replaceWord(stem, matches[0])
		if !strings.HasSuffix(matches[0], "/") {
			e.buffer.insert(' ')
		}
	default:
		if shared := longestSharedPrefix(matches); shared != stem {
			e.replaceWord(stem, shared)
			stem = shared
		}
		e.offer(completionOffer{matches: matches, typed: stem, insert: func(name string) string { return name }, after: func(name string) string {
			if strings.HasSuffix(name, "/") {
				return ""
			}
			return " "
		}}, prompt)
	}
}

// giveReadEditor has read -e edit a line where standard input is a terminal, in a script as at the
// prompt.
func (c command) giveReadEditor(rt runtime.Runtime) {
	if _, isFile := c.stdin.(*os.File); isFile {
		rt.SetLineEditor(c.readEditor(rt))
	}
}
