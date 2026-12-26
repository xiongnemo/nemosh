package applets

import "strings"

// Text objects, vim's: what an operator or visual mode takes about the cursor rather than from it. i and a
// after an operator, and a letter: w and W a word, " ' and ` what is quoted, ( [ { and < and their pairs, b
// and B for ( and {, what is between them, and p a paragraph. i takes the inside, and a what is about it
// too: the quotes, the brackets, the blanks after a word.

// viObject is what one took: its ends, both included, whether it is lines, and whether it is empty, `""`,
// which a change still goes into.
type viObject struct {
	from, to        viPos
	linewise, empty bool
}

// operateObject is an operator over a text object.
func (e *viEditor) operateObject(around bool, kind rune) {
	object, ok := e.textObject(around, kind, max(1, e.combinedCount()))
	switch {
	case !ok:
		e.beep()
		e.op = 0
	case object.empty:
		op := e.op
		e.op, e.quiet = 0, false
		if e.setCursor(object.from); op == 'c' {
			e.enterInsert(viInsert)
		}
	default:
		e.applyOperator(object.from, object.to, object.linewise)
	}
}

// selectObject is a text object in visual mode: it is what is selected.
func (e *viEditor) selectObject(around bool, kind rune) {
	object, ok := e.textObject(around, kind, e.times())
	if !ok || object.empty {
		e.beep()
		return
	}
	e.visualStart = object.from
	e.setCursor(object.to)
	if object.linewise {
		e.visual = 'V'
	}
}

func (e *viEditor) textObject(around bool, kind rune, count int) (viObject, bool) {
	switch kind {
	case 'w', 'W':
		return e.wordObject(around, kind == 'W', count)
	case '"', '\'', '`':
		return e.quoteObject(around, kind)
	case '(', ')', 'b':
		return e.bracketObject(around, '(', count)
	case '[', ']':
		return e.bracketObject(around, '[', count)
	case '{', '}', 'B':
		return e.bracketObject(around, '{', count)
	case '<', '>':
		return e.bracketObject(around, '<', count)
	case 'p':
		return e.paragraphObject(around, count)
	}
	return viObject{}, false
}

// wordObject is iw and aw: runs of a word's characters, of punctuation or of blanks, count of them, a run of
// blanks being one to iw and going with a word to aw -- the blanks after it, or before it when there are none.
func (e *viEditor) wordObject(around, big bool, count int) (viObject, bool) {
	line := e.line()
	class := func(at int) int {
		switch r := line[at]; {
		case isViBlank(r):
			return 0
		case big || isViWord(r):
			return 1
		}
		return 2
	}
	if len(line) == 0 {
		return viObject{from: e.cursor(), to: e.cursor(), empty: true}, !around
	}
	from, to := e.col, e.col
	for from > 0 && class(from-1) == class(e.col) {
		from--
	}
	run := func(at int) int {
		for at+1 < len(line) && class(at+1) == class(at) {
			at++
		}
		return at
	}
	to = run(to)
	blankFirst := class(e.col) == 0
	if !around {
		for range count - 1 {
			if to+1 >= len(line) {
				return viObject{}, false
			}
			to = run(to + 1)
		}
		return viObject{from: viPos{e.row, from}, to: viPos{e.row, to}}, true
	}
	after := false
	for turn := range count {
		if turn > 0 {
			if to+1 >= len(line) {
				return viObject{}, false
			}
			to = run(to + 1)
		}
		if after = to+1 < len(line) && (blankFirst || class(to+1) == 0); after {
			to = run(to + 1)
		} else if blankFirst {
			return viObject{}, false
		}
	}
	if !after {
		for from > 0 && class(from-1) == 0 {
			from--
		}
		if from == 0 && class(0) == 0 {
			// Not the line's indent.
			for from < e.col && class(from) == 0 {
				from++
			}
		}
	}
	return viObject{from: viPos{e.row, from}, to: viPos{e.row, to}}, true
}

// quoteObject is i" and a" and their like: on the cursor's line, the quotes the cursor is in or on, counted
// from the line's start when it is on one, or else the next ones; a backslash before one makes it no quote.
func (e *viEditor) quoteObject(around bool, quote rune) (viObject, bool) {
	line := e.line()
	var quotes []int
	for index := 0; index < len(line); index++ {
		switch line[index] {
		case '\\':
			index++
		case quote:
			quotes = append(quotes, index)
		}
	}
	for index := 0; index+1 < len(quotes); index += 2 {
		from, to := quotes[index], quotes[index+1]
		if e.col > to {
			// Between two pairs, vim takes what lies between them for quoted.
			if index+2 < len(quotes) && e.col < quotes[index+2] {
				from, to = quotes[index+1], quotes[index+2]
			} else {
				continue
			}
		}
		if around {
			end := to
			for end+1 < len(line) && isViBlank(line[end+1]) {
				end++
			}
			if end == to {
				for from > 0 && isViBlank(line[from-1]) {
					from--
				}
			}
			return viObject{from: viPos{e.row, from}, to: viPos{e.row, end}}, true
		}
		return viObject{from: viPos{e.row, from + 1}, to: viPos{e.row, to - 1}, empty: to == from+1}, true
	}
	return viObject{}, false
}

// bracketObject is i( and a( and their like: the pair about the cursor, or the one it is on, or else the next
// one on its line, and with a count the one about that. The newline after the opening bracket is not inside,
// nor the one before a closing bracket that begins its line; with both, what is inside is lines.
func (e *viEditor) bracketObject(around bool, open rune, count int) (viObject, bool) {
	brackets := "()[]{}<>"
	closing := rune(brackets[strings.IndexRune(brackets, open)+1])
	from := e.cursor()
	if e.charAt(from) == closing {
		from, _ = e.unmatched(from, open, closing, -1, 1)
	} else if e.charAt(from) != open {
		var ok bool
		if from, ok = e.unmatched(from, open, closing, -1, 1); !ok {
			at := strings.IndexRune(string(e.line()[min(e.col, len(e.line())):]), open)
			if at < 0 || count > 1 {
				return viObject{}, false
			}
			from = viPos{e.row, e.col + len([]rune(string(e.line()[e.col:])[:at]))}
		}
	}
	for range count - 1 {
		var ok bool
		if from, ok = e.unmatched(from, open, closing, -1, 1); !ok {
			return viObject{}, false
		}
	}
	to, ok := e.unmatched(from, closing, open, 1, 1)
	if !ok {
		return viObject{}, false
	}
	if around {
		return viObject{from: from, to: to}, true
	}
	first, _ := e.step(from, 1)
	last, _ := e.step(to, -1)
	begins, ends := first != to && first.col == len(e.lines[first.row]), to.row > from.row && strings.TrimLeft(string(e.lines[to.row][:to.col]), " \t") == ""
	if begins {
		first = viPos{from.row + 1, 0}
	}
	switch {
	case ends && to.row > first.row && begins:
		return viObject{from: first, to: viPos{to.row - 1, 0}, linewise: true}, true
	case ends && to.row > first.row:
		// Up to the newline before the closing bracket's line, not with it.
		last, _ = e.step(viPos{to.row - 1, len(e.lines[to.row-1])}, -1)
	}
	return viObject{from: first, to: last, empty: ends && to.row == first.row || !isBefore(first, to) || isBefore(last, first)}, true
}

// unmatched is the next bracket found from p in direction dir that has no pair on the way.
func (e *viEditor) unmatched(p viPos, found, pair rune, dir, level int) (viPos, bool) {
	for {
		next, ok := e.step(p, dir)
		if !ok {
			return p, false
		}
		p = next
		switch e.charAt(p) {
		case pair:
			level++
		case found:
			if level--; level == 0 {
				return p, true
			}
		}
	}
}
