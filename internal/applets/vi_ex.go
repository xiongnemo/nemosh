package applets

import (
	"strings"
	"unicode"
)

// The line typed after :, busybox's colon(). Enter runs it; Escape abandons it, as in vim --
// busybox's get_input_line runs it on Escape too, so `:q!<Esc>` quit -- and so does a
// backspace past the colon.

func (e *viEditor) commandLineKey(key rune) {
	switch {
	case e.literalNext:
		// ^V puts the next key in as it is, as in an insert: ^V and Enter in a mapping.
		if e.literalNext = false; key > 0 {
			e.command = append(e.command, key)
		}
	case key == 22 || key == 17:
		e.literalNext = true
	case key == viEnter || key == '\n':
		prompt, line, before := e.command[0], string(e.command[1:]), e.cursor()
		e.mode, e.command = viNormal, nil
		switch {
		case prompt == ':':
			if strings.TrimSpace(line) != "" {
				e.lastEx = line
			}
			e.exCommand(line)
		case e.op != 0:
			e.searchInput = line
			e.operate(prompt, 0)
		case e.searchFor(prompt, line) && e.cursor() != before:
			e.context = viMark{pos: before, set: true}
		}
		if e.op == 0 {
			e.afterCommand()
		}
	case key == viEscape || key == 3:
		e.mode, e.command, e.op = viNormal, nil, 0
	case isViBackspace(key):
		e.command = e.command[:len(e.command)-1]
		if len(e.command) == 0 {
			e.mode, e.op = viNormal, 0
		}
	case key >= ' ' || key == '\t':
		e.command = append(e.command, key)
	}
}

// viExCommands are the names an ex command is known by, and how much of each must be typed; a
// shorter name is matched as a prefix, as busybox matches it. p is vim's print, where busybox's
// was the previous file, :prev here.
var viExCommands = [...]struct {
	name  string
	least int
}{
	{"delete", 1}, {"edit", 1}, {"file", 1}, {"global", 1}, {"join", 1}, {"list", 1}, {"move", 1}, {"next", 1}, {"Next", 1}, {"print", 1},
	{"previous", 4}, {"quit", 1}, {"read", 1}, {"rewind", 3}, {"substitute", 1}, {"set", 2}, {"t", 1}, {"undo", 1}, {"vglobal", 1},
	{"version", 2}, {"write", 1}, {"wq", 2}, {"wnext", 2}, {"xit", 1}, {"yank", 1},
	{"abbreviate", 2}, {"copy", 2}, {"iabbrev", 2}, {"nohlsearch", 3}, {"normal", 4}, {"redo", 3}, {"unabbreviate", 3},
	{"map", 3}, {"nmap", 2}, {"vmap", 2}, {"xmap", 2}, {"omap", 2}, {"imap", 2}, {"cmap", 2},
	{"noremap", 2}, {"nnoremap", 2}, {"vnoremap", 2}, {"xnoremap", 2}, {"onoremap", 3}, {"inoremap", 3}, {"cnoremap", 3},
	{"unmap", 3}, {"nunmap", 3}, {"vunmap", 2}, {"xunmap", 2}, {"ounmap", 2}, {"iunmap", 2}, {"cunmap", 2},
	{"mapclear", 4}, {"nmapclear", 5}, {"vmapclear", 5}, {"xmapclear", 5}, {"omapclear", 5}, {"imapclear", 5}, {"cmapclear", 5},
}

// exCommand runs ex commands, with | between them, up to one that fails.
func (e *viEditor) exCommand(line string) {
	for line != "" && !e.quit {
		e.failed = false
		if line = e.runExCommand(line); e.failed {
			return
		}
	}
}

// runExCommand runs the first of them -- its addresses, a name, a ! after it, and an argument -- and answers
// with what is after its |.
func (e *viEditor) runExCommand(line string) (after string) {
	line = strings.TrimLeft(line, ": \t|")
	if line == "" || line[0] == '"' {
		return ""
	}
	first, last, given, rest, ok := e.exAddresses(line)
	if !ok {
		return ""
	}
	rest = strings.TrimLeft(rest, " \t")
	end := strings.IndexFunc(rest, func(r rune) bool { return !unicode.IsLetter(r) })
	switch {
	case end < 0:
		end = len(rest)
	case end == 0 && rest != "":
		end = 1
	}
	name, argument := rest[:end], rest[end:]
	force := strings.HasPrefix(argument, "!") && end > 0 && unicode.IsLetter(rune(name[0]))
	if force {
		argument = argument[1:]
	}
	argument = strings.TrimLeft(argument, " \t")
	if name == "" || name == "|" {
		// :N goes to line N, the last when there are fewer, vim's; busybox's refused.
		if given > 0 {
			e.context = viMark{pos: e.cursor(), set: true}
			e.row = max(1, min(last, len(e.lines))) - 1
			e.col = e.firstNonBlank(e.row)
		}
		return argument
	}
	if given > 0 && (last < 0 || last > len(e.lines) || first < 0 || first > last) {
		e.say(true, "Invalid range")
		return ""
	}
	full := name
	for _, command := range viExCommands {
		if len(name) >= command.least && strings.HasPrefix(command.name, name) {
			full = command.name
			break
		}
	}
	argument, after = splitBar(full, argument)
	// Line 0 is before the first, which only :0r reads into; to the rest it is the first.
	target := viExTarget{given: given, first: max(first, 1), last: max(last, 1), after: last}
	if modes, action, ok := viMapCommand(full, force); ok {
		e.exMap(modes, action, argument)
	} else {
		e.runNamed(full, name, force, target, argument)
	}
	return after
}
