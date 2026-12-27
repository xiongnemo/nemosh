package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/xiongnemo/nemosh/internal/completionspec"
	"github.com/xiongnemo/nemosh/internal/shell/runtime"
)

// errLineAbandoned is Ctrl-C: the line is discarded and the prompt returns,
// which is not an error the caller should report.
var errLineAbandoned = errors.New("line abandoned")

// lineEditor reads one line a key at a time.
//
// The terminal side is deliberately just an io.Reader and an io.Writer, so the
// whole editor is testable without a terminal. Raw mode is the caller's job;
// see interactive_lineedit.go.
type lineEditor struct {
	// kills is what ^K, ^U and ^W took, for ^Y to put back. See lineedit_kill.go.
	kills killRing
	// undo is what the line was before each change to it, for C-_. See lineedit_undo.go.
	undo             lineUndo
	input            io.Reader
	screen           io.Writer
	workingDirectory string
	// home is the native home directory, so `~/` can be completed. Cached beside the working
	// directory and refreshed with it, because the completion functions hold no Runtime to ask.
	home string
	// devices are the names under /dev, for the same reason and refreshed at the same time.
	devices []string
	// resolve reads a typed directory through the shell's path model; see completionPaths.
	resolve func(string) (string, bool)
	// variables are the names `$` can complete to, and variableValue what one holds, for
	// completing `$HOME` into `$HOME/`. Asked of the runtime on each Tab; see complete_variable.go.
	variables     func() []string
	variableValue func(string) (string, bool)
	// setting reads a variable that configures the editor, such as NEMOSH_CTRL_Z.
	setting func(string) (string, bool)
	// bindings answers what bind bound the keys pending begin with; see lineedit_bind.go.
	bindings func(keymap string, pending []byte) (runtime.KeyBinding, int, bool)
	// shellCommand runs a bind -x command over the line and the cursor and answers them as it
	// left them; suspend runs a function with the terminal out of raw mode. The session sets
	// both, readLineInRawMode the second. See runBoundCommand.
	shellCommand func(command, line string, point int) (string, int)
	suspend      func(run func())
	// expandLine is shell-expand-line's expansion and editingMode sets set -o vi or emacs, both
	// the session's; mark is set-mark's place in the line, and bashMode whether the session is
	// in bash mode. See lineedit_bind_functions.go and lineedit_ctrlh.go.
	expandLine  func(string) (string, bool)
	editingMode func(vi bool)
	mark        int
	bashMode    bool
	buffer      *lineBuffer
	// start is the text the next line read begins with, the cursor after it: a line history
	// expansion changed, given back to edit under histverify. Spent on that line.
	start   string
	pending []byte
	// afterCarriageReturn remembers that the last key was Enter from a bare CR, so a line
	// feed arriving in the next read is that Enter finishing rather than another one.
	afterCarriageReturn bool
	// afterCookedCommand says a command has just run and read this terminal in cooked
	// mode, so the first key of the next line may be the terminator of a line that
	// command already consumed rather than anything anyone pressed. Set by the session;
	// spent on one line read. See readLine.
	afterCookedCommand bool
	// enterFromPair records that the last Enter was decoded from CRLF rather than from a
	// bare carriage return, which is what tells the two apart.
	enterFromPair bool
	history       []string
	// recall is the index into history being shown, counted from the end.
	// Zero means the line being typed rather than a remembered one.
	recall int
	// typed is the line being typed, saved when a history walk leaves it and handed back
	// when a walk returns to it; typedCursor is where the cursor was. See
	// lineedit_history_walk.go.
	typed       string
	typedCursor int
	// drawn is how many columns the last redraw put on screen, so the next one
	// knows how much to erase.
	drawn int
	// drawnRows is how many rows below the prompt's the last redraw reached.
	// Without it a wrapped line cannot be rewritten: `` returns to the start
	// of the current row, not the row the prompt is on.
	drawnRows int
	// width reports the terminal's columns. Injectable so the redraw can be
	// checked without a terminal, and defaulted rather than required so a
	// stream that has no width still edits.
	width func() int
	// styling decides whether the line is drawn in colour and whether a
	// suggestion is drawn at all. Absent colour turns both off rather than
	// degrading them; see theme.go.
	styling theme
	// suggestion is the text drawn grey after the cursor, held between the draw
	// that computed it and the key that may accept it. Never part of the
	// buffer -- that is what makes it impossible to submit by accident.
	suggestion string
	// commands is what this session can run: builtins and applets, the aliases
	// and functions it has defined, and everything on PATH. It decides both the
	// colour a command word is drawn in and what a suggestion may propose.
	commands *shellCommands
	// hosts is the machines `ssh` could be asked for, read from ~/.ssh/config in
	// the background. A separate index from commands because it answers a
	// different question about a different word, and because it is invalidated
	// differently -- a file's mtime rather than a variable's value.
	hosts *hostIndex
	// specs is what is known about commands this shell does not ship, read from
	// completions/ on first use. Held here rather than looked up globally so a
	// test can hand the editor its own directory.
	specs *completionspec.Registry
	// programmable is the shell's `complete` specifications, asked before anything else on a
	// Tab; nil without a shell behind the editor. See complete_programmable.go.
	programmable programmableCompletion
	// search is the incremental history search, non-nil only while Ctrl-R has
	// the line. It owns the prompt and most of the keys while it lives; see
	// lineedit_search.go.
	search *historySearch
	// lastArg is yank-last-arg's, between one press and the next; see lineedit_readline.go.
	lastArg lastArgument
	// vi is `set -o vi`'s mode, and inputWaiting whether another key arrives within a wait,
	// which tells a lone Escape from the start of a sequence there; see lineedit_vi.go.
	vi           viState
	inputWaiting func(time.Duration) bool
	// plain is a line that is no command, read -e's, and Tab's then a file's name; see
	// lineedit_read.go.
	plain bool
	// offered is what the last Tab listed, menu the menu a second opens on it, and menuNow that a
	// menu is wanted with no listing first; height is the screen's rows. See complete_menu.go.
	offered *completionOffer
	menu    *completionMenu
	menuNow bool
	height  func() int
}

// defaultTerminalColumns is used when the terminal will not say. Eighty is the
// conventional answer and is wrong in a harmless direction: a line that does
// not really wrap is redrawn as though it did, which costs a redundant cursor
// move rather than corrupting anything.
const defaultTerminalColumns = 80

func newLineEditor(input io.Reader, screen io.Writer, workingDirectory string) *lineEditor {
	return &lineEditor{
		input:            input,
		screen:           screen,
		workingDirectory: workingDirectory,
		buffer:           newLineBuffer(),
		width:            func() int { return terminalColumns(screen) },
		styling:          newTheme(os.LookupEnv),
		commands:         newShellCommands(newPathIndex()),
		hosts:            newHostIndex(),
		specs:            newSpecRegistry(environmentLookup),
	}
}

// columnsOrDefault keeps the arithmetic safe when the terminal reports nothing
// usable. A zero or negative width would divide by zero; a width of one would
// put every character on its own row.
func (e *lineEditor) columnsOrDefault() int {
	if e.width == nil {
		return defaultTerminalColumns
	}
	if columns := e.width(); columns > 1 {
		return columns
	}
	return defaultTerminalColumns
}

// remember adds a line to the history. A blank line and a repeat of the
// previous entry are skipped, which is what every shell does and what keeps the
// arrows worth pressing.
func (e *lineEditor) remember(line string) {
	if strings.TrimSpace(line) == "" {
		return
	}
	if len(e.history) > 0 && e.history[len(e.history)-1] == line {
		return
	}
	e.history = append(e.history, line)
}

func (e *lineEditor) entries() []string { return e.history }

// resetDrawState declares that nothing of the previous drawing is on screen any
// more. The two counters have to move together: keeping only the column count
// would leave the next redraw climbing rows that are no longer its own.
func (e *lineEditor) resetDrawState() {
	e.drawn = 0
	e.drawnRows = 0
}

// readLine draws prompt and returns when the user submits a line. io.EOF means
// end of input -- Ctrl-D on an empty line, Ctrl-Z under NEMOSH_CTRL_Z=eof, or the
// stream running out.
func (e *lineEditor) readLine(ctx context.Context, prompt string) (string, error) {
	e.buffer = newLineBuffer()
	e.recall = 0
	e.lastArg = lastArgument{}
	e.undo = lineUndo{}
	e.vi = viState{on: e.vi.on}
	e.offered, e.menu = nil, nil
	e.resetDrawState()
	fmt.Fprint(e.screen, prompt)
	if e.start != "" {
		e.buffer.insertText(e.start)
		e.start = ""
		e.redraw(prompt)
	}

	// The terminator of a line the command before this one already consumed. A cooked
	// console read hands back a line ending CRLF, and what the command did not take is
	// still there; decoding it as Enter is an empty command and a spare prompt, which is
	// what ending `wc` with Ctrl-Z used to leave. Only the first key is eligible, only a
	// CRLF pair counts -- in raw mode a pressed Enter is a bare CR -- and the flag is spent
	// whatever the key turns out to be, so it cannot reach a later line.
	leftover := e.afterCookedCommand
	e.afterCookedCommand = false

	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		key, err := e.nextKey()
		if err == nil && leftover {
			leftover = false
			if key.kind == keyEnter && e.enterFromPair {
				continue
			}
		}
		if err != nil {
			// A stream that ends with text already typed submits it, the way a
			// final line without a newline does.
			if errors.Is(err, io.EOF) && !e.buffer.isEmpty() {
				fmt.Fprintln(e.screen)
				return e.buffer.String(), nil
			}
			return "", err
		}
		// The search owns the keyboard while it is up, so the ordinary bindings
		// are not reached: `b` narrows the pattern rather than being inserted.
		// A key the search does not want ends the mode and is then handled
		// normally, in this same pass -- readline lets you land on a line with
		// Ctrl-R and fix it with an arrow, and swallowing that arrow would be a
		// half-in, half-out version of the mode.
		if e.searching() {
			consumed := e.searchKey(key)
			if e.searching() {
				e.drawSearch()
				continue
			}
			e.restorePrompt(prompt)
			if consumed {
				e.redraw(prompt)
				continue
			}
		}
		if e.menu != nil && e.menuKey(prompt, key) {
			e.redraw(prompt)
			continue
		}
		if key.kind != keyTab && key.kind != keyMenuComplete && key.kind != keyBackTab {
			e.offered = nil
		}
		// What the key before began ends here unless this one goes on with it; see beforeKey.
		killing, before := e.beforeKey(key)
		if e.readlineOnlyKey(prompt, key) || e.vi.on && e.viKey(key) {
			e.redrawMode(prompt)
			continue
		}
		switch key.kind {
		case keyEnter:
			fmt.Fprintln(e.screen)
			return e.buffer.String(), nil
		case keyCtrlZ:
			if e.ctrlZ() {
				return "", io.EOF
			}
		case keyEndOfInput:
			// Only on an empty line. With text in the buffer this is a forward
			// delete, because ending input there would throw the line away.
			if e.buffer.isEmpty() {
				return "", io.EOF
			}
			e.buffer.deleteForward()
		case keyInterrupt:
			fmt.Fprintln(e.screen)
			return "", errLineAbandoned
		case keyEditAndExecute:
			fmt.Fprintln(e.screen)
			return e.buffer.String(), errEditAndExecute
		case keyBoundCommand:
			e.runBoundCommand(prompt, key.text)
		case keyRune:
			e.buffer.insert(key.value)
		case keyPaste:
			e.buffer.insertText(key.text)
		case keyBackspace:
			e.buffer.backspace()
		case keyDelete:
			e.buffer.deleteForward()
		case keyLeft:
			e.buffer.moveLeft()
		case keyRight:
			// At the end of the line there is nothing to move onto, so the key
			// is free to mean "take the suggestion" -- which is what fish binds
			// it to, and what makes accepting one keystroke rather than a
			// decision.
			if !e.acceptSuggestion() {
				e.buffer.moveRight()
			}
		case keyHome:
			e.buffer.moveHome()
		case keyEnd:
			if !e.acceptSuggestion() {
				e.buffer.moveEnd()
			}
		case keyClearLine:
			// Backwards to the start of the line, which is readline's
			// unix-line-discard -- so ^U with the cursor in the middle keeps the
			// tail. It cleared the whole line before, a more destructive gesture
			// wearing the same key, and what it removed was gone for good.
			e.kills.kill(e.buffer.killToStart(), true)
		case keyKillToEnd:
			e.kills.kill(e.buffer.killToEnd(), false)
		case keyYank:
			e.yank()
		case keyYankPop:
			e.yankPop()
		case keyDeleteWord:
			e.kills.kill(e.buffer.killWord(), true)
		case keyDeleteWordForward:
			e.kills.kill(e.buffer.deleteWordForward(), false)
		case keyWordLeft:
			e.buffer.moveWordLeft()
		case keyWordRight:
			e.buffer.moveWordRight()
		case keyUp:
			e.recallHistory(1)
		case keyDown:
			e.recallHistory(-1)
		case keyHistoryPrefixBackward:
			e.searchHistoryByPrefix(1)
		case keyHistoryPrefixForward:
			e.searchHistoryByPrefix(-1)
		case keyTab:
			e.complete(prompt)
		case keyMenuComplete:
			e.menuComplete(prompt, false)
		case keyBackTab:
			e.menuComplete(prompt, true)
		case keyClearScreen:
			fmt.Fprint(e.screen, "\033[H\033[J")
			e.resetDrawState()
			fmt.Fprint(e.screen, prompt)
		case keyReverseSearch:
			e.beginHistorySearch()
			e.drawSearch()
			continue
		case keyTranspose:
			e.buffer.transpose()
		case keyWordCase:
			e.buffer.changeWordCase(key.value)
		case keyYankLastArg:
			e.yankLastArg()
		case keyUndo:
			e.undo.undo(e.buffer)
		case keyRevertLine:
			e.undo.revert(e.buffer)
		}
		e.afterKey(key, killing, before)
		e.redraw(prompt)
	}
}
