package main

import (
	"context"
	"fmt"
	"os"

	"github.com/xiongnemo/nemosh/internal/shell/runtime"
	"golang.org/x/sys/windows"
)

// A line the last command left unfinished -- `printf abc`, or a program killed mid-line, the
// python killed at its `>>> ` -- is ended before a primary prompt, with a mark that says so: zsh's
// PROMPT_SP, and its PROMPT_EOL_MARK, a reversed %; fish draws a ⏎. bash and busybox draw the
// prompt where the cursor is, and this editor draws the line from the prompt's width as though
// the prompt began the row, so a prompt after `abc` was written over by what was typed.
//
// zsh learns whether the line was finished by writing the mark and a row of spaces and
// returning; the console says where its cursor is, so here nothing at all is written after a
// finished line. PROMPT_EOL_MARK, expanded as PS1 is, takes the mark's place, and set empty
// leaves the line feed alone; NEMOSH_PROMPT_SP=off draws the prompt where the cursor is, as
// bash does.

const (
	promptEOLMarkVariable = "PROMPT_EOL_MARK"
	promptSPVariable      = "NEMOSH_PROMPT_SP"
	defaultPromptEOLMark  = "\x1b[7m%\x1b[27m"
)

// endPartialLine ends the line the cursor is on, with the mark, unless the cursor is at its start
// or the prompt does not go to a console.
func (c command) endPartialLine(ctx context.Context, rt runtime.Runtime, lastStatus int) {
	if value, _ := rt.LookupVariable(promptSPVariable); value == "off" {
		return
	}
	output, ok := c.stderr.(*os.File)
	if !ok || !c.stderrIsTerminal {
		return
	}
	var info windows.ConsoleScreenBufferInfo
	if windows.GetConsoleScreenBufferInfo(windows.Handle(output.Fd()), &info) != nil || info.CursorPosition.X == 0 {
		return
	}
	mark := defaultPromptEOLMark
	if value, set := rt.LookupVariable(promptEOLMarkVariable); set {
		mark = rt.Prompt(ctx, value, lastStatus)
	}
	fmt.Fprint(output, mark+"\r\n")
}
