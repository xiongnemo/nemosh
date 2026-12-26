package applets

import (
	"strconv"
	"strings"
)

// The ex commands that move lines about, vim's: :m ADDRESS, :t ADDRESS and :co, its other name, :j, :> and :<,
// and :normal KEYS. ADDRESS is the line they go after, 0 for before the first.

// exMove is :m and :t over lines first to last.
func (e *viEditor) exMove(copying bool, first, last int, argument string) {
	address, found, rest, ok := e.exOneAddress(argument, e.row+1)
	if !ok {
		return
	}
	if !found || strings.TrimSpace(rest) != "" || address < 0 || address > len(e.lines) {
		e.say(true, "Invalid address")
		return
	}
	text := copyLines(e.lines[first-1 : last])
	switch {
	case copying:
	case address >= first && address < last:
		e.say(true, "Cannot move a range of lines into itself")
		return
	case address == last || address == first-1:
		// They are there already.
		e.row = last - 1
		e.col = e.firstNonBlank(e.row)
		return
	}
	// Put before they are taken, so the buffer never has no lines.
	e.replaceLines(address, address, text)
	e.row = address + len(text) - 1
	if !copying {
		if address < first {
			first, last = first+len(text), last+len(text)
		} else {
			e.row -= len(text)
		}
		e.replaceLines(first-1, last, nil)
	}
	e.col = e.firstNonBlank(e.row)
}

// exJoin is :j: the lines of a range, or a line and the one after it, or as many from the last as a count says.
func (e *viEditor) exJoin(first, last, given int, argument string) {
	if count, err := strconv.Atoi(argument); err == nil && count > 0 {
		first, last = last, last+count-1
	} else if given < 2 {
		last = first + 1
	}
	if e.row = first - 1; last == first {
		return
	}
	e.count = min(last, len(e.lines)) - first + 1
	e.join()
	e.count, e.col = 0, e.firstNonBlank(e.row)
}

// exShift is :> and :<, as many times as the sign is written.
func (e *viEditor) exShift(sign rune, first, last int, argument string) {
	times := 1 + len(argument) - len(strings.TrimLeft(argument, string(sign)))
	for range times {
		e.shiftLines(sign, first-1, last-1)
	}
	e.row = last - 1
	e.col = e.firstNonBlank(e.row)
}

// exNormal is :normal: KEYS typed at each line of a range, or where the cursor is; with ! no mapping is looked
// for in them.
func (e *viEditor) exNormal(first, last, given int, plain bool, argument string) {
	if argument == "" {
		e.say(true, "Argument required")
		return
	}
	held := e.holding
	e.holding = true
	defer func() { e.holding = held }()
	if given == 0 {
		e.typeAll([]rune(argument), plain)
		return
	}
	for row := first - 1; row < last && row < len(e.lines) && !e.quit; row++ {
		e.row, e.col = row, 0
		e.typeAll([]rune(argument), plain)
	}
}

// splitBar parts an ex command from the one after a |, which a \ or a ^V before it keeps in it. What takes the
// rest of the line for its own has none: :g, :normal, :! and :r !. A mapping keeps a <Bar>; :s ends where its
// flags do, a | in its pattern being the pattern's, vim's.
func splitBar(name, argument string) (string, string) {
	switch name {
	case "global", "vglobal", "normal", "!":
		return argument, ""
	case "read":
		if strings.HasPrefix(argument, "!") {
			return argument, ""
		}
	case "substitute":
		if argument == "" || isViWord(rune(argument[0])) {
			break
		}
		delimiter := []rune(argument)[0]
		_, rest := splitSearch(argument[len(string(delimiter)):], delimiter)
		_, flags := splitSearch(rest, delimiter)
		flagged, after, _ := strings.Cut(flags, "|")
		return argument[:len(argument)-len(flags)] + strings.TrimRight(flagged, " "), after
	}
	var kept strings.Builder
	for index := 0; index < len(argument); index++ {
		switch {
		case argument[index] == '|':
			return strings.TrimRight(kept.String(), " "), argument[index+1:]
		case (argument[index] == '\\' || argument[index] == 22) && index+1 < len(argument) && argument[index+1] == '|':
			index++
		}
		kept.WriteByte(argument[index])
	}
	return kept.String(), ""
}
