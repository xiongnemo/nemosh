package applets

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/xiongnemo/nemosh/internal/version"
)

// viExTarget is the lines an ex command is for: how many addresses were given, the first and last line, and
// the last as it was written, which may be 0.
type viExTarget struct{ given, first, last, after int }

// runNamed runs the command full, which was typed as name.
func (e *viEditor) runNamed(full, name string, force bool, to viExTarget, argument string) {
	switch full {
	case "=":
		// :=, vim's, is the last line; :.= the one given.
		if to.given == 0 {
			to.last = len(e.lines)
		}
		e.say(false, "%d", to.last)
	case "delete", "yank":
		e.exLines(full, to.first, to.last, argument)
	case "print", "list":
		e.printLines(full == "list", to.first, to.last)
	case "substitute":
		if argument == "" {
			e.substituteAgain(to.first, to.last, "")
			return
		}
		e.substitute(to.first, to.last, argument)
	case "&":
		e.substituteAgain(to.first, to.last, argument)
	case "global", "vglobal":
		if to.given == 0 {
			to.first, to.last = 1, len(e.lines)
		}
		e.exGlobal(full == "vglobal" || force, to.first, to.last, argument)
	case "move", "t", "copy":
		e.exMove(full != "move", to.first, to.last, argument)
	case "join":
		e.exJoin(to.first, to.last, to.given, argument)
	case ">", "<":
		e.exShift(rune(full[0]), to.first, to.last, argument)
	case "normal":
		e.exNormal(to.first, to.last, to.given, force, argument)
	case "undo":
		e.undoChange()
	case "redo":
		e.redoChange()
	case "abbreviate", "iabbrev":
		e.exAbbreviate(argument)
	case "unabbreviate":
		e.exUnabbreviate(argument)
	case "nohlsearch":
		// A match is not kept lit here, so there is nothing to put out.
	case "set":
		e.setOptions(argument)
	case "version":
		e.say(false, "nemosh vi, busybox-w32's with vim's ways, %s", version.Describe())
	default:
		e.runFileCommand(full, name, force, to, argument)
	}
}

// runFileCommand runs a command about files, or the shell.
func (e *viEditor) runFileCommand(full, name string, force bool, to viExTarget, argument string) {
	switch full {
	case "!":
		e.shellCommand(to.given, argument)
	case "edit":
		e.exEdit(name, force, argument)
	case "file":
		e.exFile(to.given, argument)
	case "read":
		if to.given == 0 {
			to.after = e.row + 1
		}
		e.exRead(to.after, argument)
	case "next", "Next", "previous", "rewind":
		e.exSwitch(full, name, force)
	case "quit":
		e.exQuit(name, force)
	case "wq", "xit", "wnext":
		// :x writes only a buffer that changed, :wq and :wn always; then each goes on if that
		// went well, :wn to the next file.
		if (full != "xit" || e.isModified()) && !e.exWrite(argument, force) {
			return
		}
		if full == "wnext" {
			e.exSwitch(full, name, false)
			return
		}
		e.exQuit(name, force)
	case "write":
		e.exWrite(argument, force)
	default:
		e.say(true, "'%s' is not implemented", name)
	}
}

// exLines is :d and :y over lines first to last, or as many lines as a count after them says,
// from the last, vim's.
func (e *viEditor) exLines(command string, first, last int, argument string) {
	if count, err := strconv.Atoi(argument); err == nil && count > 0 {
		first, last = last, min(last+count-1, len(e.lines))
	}
	text := e.linesText(first-1, last-1)
	if command == "yank" {
		e.store("", text, true)
		e.say(false, "Yank %d lines (%d chars) into [%c]", last-first+1, len(text), registerName(e.register))
		return
	}
	e.store("", text, true)
	e.replaceLines(first-1, last, nil)
	e.row = min(first-1, len(e.lines)-1)
	e.col = e.firstNonBlank(e.row)
}

// printLines is :p and :l, the cursor going to the last: one line on the status line, more
// above it until Enter. :l shows a tab as ^I, any control character as ^X, and the end as $.
func (e *viEditor) printLines(list bool, first, last int) {
	var shown []string
	for _, line := range e.lines[first-1 : last] {
		text := string(line)
		if list {
			var out strings.Builder
			for _, r := range line {
				if r < ' ' || r == 0x7f {
					fmt.Fprintf(&out, "^%c", r^0x40)
					continue
				}
				out.WriteRune(r)
			}
			text = out.String() + "$"
		}
		shown = append(shown, text)
	}
	e.row = last - 1
	e.col = e.firstNonBlank(e.row)
	if e.global.running {
		e.global.shown = append(e.global.shown, shown...)
		return
	}
	e.showLines(shown)
}
