package applets

import (
	"slices"
	"strings"
)

// :ab, vim's abbreviations: a word that becomes another as the key that ends it is typed.

type viAbbreviation struct{ from, to string }

// exAbbreviate is :ab WORD TEXT, or alone the ones there are; exUnabbreviate is :una WORD.
func (e *viEditor) exAbbreviate(argument string) {
	from, to, _ := strings.Cut(argument, " ")
	if to = strings.TrimLeft(to, " \t"); to == "" {
		var shown []string
		for _, abbreviation := range e.queue.abbreviations {
			if strings.HasPrefix(abbreviation.from, from) {
				shown = append(shown, abbreviation.from+"  "+abbreviation.to)
			}
		}
		if len(shown) == 0 {
			e.say(false, "No abbreviation found")
			return
		}
		e.showLines(shown)
		return
	}
	for _, r := range from {
		if !isViWord(r) {
			e.say(true, "'%s' is not implemented as an abbreviation: a word is", from)
			return
		}
	}
	keys, ok := e.viKeysNamed(to)
	if !ok || slices.ContainsFunc(keys, func(key rune) bool { return key < ' ' && key != viEnter && key != '\t' }) {
		e.say(true, "'%s' names no character", to)
		return
	}
	e.removeAbbreviation(from)
	e.queue.abbreviations = append(e.queue.abbreviations, viAbbreviation{from: from, to: string(keys)})
}

func (e *viEditor) exUnabbreviate(argument string) {
	if !e.removeAbbreviation(argument) {
		e.say(true, "No such abbreviation")
	}
}

func (e *viEditor) removeAbbreviation(from string) bool {
	count := len(e.queue.abbreviations)
	e.queue.abbreviations = slices.DeleteFunc(e.queue.abbreviations, func(each viAbbreviation) bool { return each.from == from })
	return len(e.queue.abbreviations) < count
}

// abbreviate makes the word before the cursor what it stands for, when key ends it: what this insert typed of
// it, and the whole of that.
func (e *viEditor) abbreviate(key rune) {
	if len(e.queue.abbreviations) == 0 || isViWord(key) || key < 0 || isViBackspace(key) || e.mode != viInsert {
		return
	}
	line, from := e.line(), e.col
	for from > 0 && isViWord(line[from-1]) && (e.insertStart.row != e.row || from > e.insertStart.col) {
		from--
	}
	if from == e.col {
		return
	}
	for _, abbreviation := range e.queue.abbreviations {
		if abbreviation.from != string(line[from:e.col]) {
			continue
		}
		e.replaceLines(e.row, e.row+1, [][]rune{append(append([]rune(nil), line[:from]...), line[e.col:]...)})
		e.col = from
		for _, r := range abbreviation.to {
			if r == viEnter {
				e.splitLine()
				continue
			}
			e.insertRune(r)
		}
		return
	}
}
