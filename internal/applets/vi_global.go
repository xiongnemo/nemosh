package applets

import (
	"unicode/utf8"
)

// :g/PATTERN/COMMAND and :v, vim's: an ex command, :p when none is given, on each line that matches, or that does
// not. The lines are found before the first command runs, and followed as the commands move them; one that a
// command takes away is passed over. The whole is one change to undo.

type viGlobal struct {
	running bool
	// rows are the lines still to come, -1 for one that has gone.
	rows []int
	// shown are the lines :p printed, and made and lines what :s did, each said at the end.
	shown       []string
	made, lines int
}

// exGlobal is :g over lines first to last; invert is :v and :g!.
func (e *viEditor) exGlobal(invert bool, first, last int, argument string) {
	if e.global.running {
		e.say(true, "Cannot do :global recursive")
		return
	}
	delimiter, size := utf8.DecodeRuneInString(argument)
	if argument == "" || delimiter == '\\' || delimiter == '"' || delimiter == '|' || isViWord(delimiter) || delimiter == ' ' {
		e.say(true, "Regular expression missing from global")
		return
	}
	pattern, command := splitSearch(argument[size:], delimiter)
	if pattern != "" {
		e.lastPattern, e.searchCompiled = pattern, nil
	}
	if e.lastPattern == "" {
		e.say(true, "No previous search")
		return
	}
	re, err := e.compiledSearch()
	if err != nil {
		e.say(true, "bad search pattern '%s': %v", e.lastPattern, err)
		return
	}
	pattern = e.lastPattern
	e.global = viGlobal{running: true}
	for row := first - 1; row < last; row++ {
		if re.MatchString(string(e.lines[row])) != invert {
			e.global.rows = append(e.global.rows, row)
		}
	}
	found := len(e.global.rows)
	if command == "" {
		command = "p"
	}
	held := e.holding
	e.holding = true
	for len(e.global.rows) > 0 && !e.quit && !e.stopGlobal() {
		row := e.global.rows[0]
		if e.global.rows = e.global.rows[1:]; row < 0 {
			continue
		}
		e.row, e.col = row, e.firstNonBlank(row)
		e.exCommand(command)
	}
	e.holding = held
	done := e.global
	e.global = viGlobal{}
	switch {
	case found == 0 && invert:
		e.say(true, "Pattern found in every line: %s", pattern)
	case found == 0:
		e.say(true, "Pattern not found: %s", pattern)
	case len(done.shown) > 0:
		e.showLines(done.shown)
	case done.made > 1:
		e.say(false, "%d substitutions on %d lines", done.made, done.lines)
	}
}

// stopGlobal is whether ^C ended it, asked now and then.
func (e *viEditor) stopGlobal() bool { return len(e.global.rows)%256 == 0 && e.interrupted() }

// followRows keeps the lines still to come on the lines they were, when lines [from, to) become count.
func (g *viGlobal) followRows(from, to, count int) {
	for index, row := range g.rows {
		switch {
		case row >= to:
			g.rows[index] = row + count - (to - from)
		case row >= from+count:
			g.rows[index] = -1
		}
	}
}
