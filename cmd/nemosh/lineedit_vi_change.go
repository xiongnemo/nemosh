package main

import (
	"slices"
	"strings"
	"unicode"
)

// viMostTimes is the most a count can say, so a number typed by accident ends.
const viMostTimes = 9999

// viChange is what . makes again and what u takes back: the keys of the last change, and those of
// the one being typed.
type viChange struct {
	// changed are the last change's keys, without its count, and changedCount that; used is the
	// count of the command being typed.
	changed, recorded  []key
	changedCount, used int
	// replay are keys . put to be read before any typed, and replayed is whether the key being
	// handled is one.
	replay   []key
	replayed bool
	// inserting is an insertion made by a command, and undone how many changes the undo held before
	// it: it is one more to u, however long.
	inserting bool
	undone    int
}

// viSought is the last / and the history line it found, for n and N.
type viSought struct {
	sought   string
	soughtAt int
}

// takeCount is the count typed, which is spent.
func (v *viState) takeCount() int {
	count := v.count
	v.count = 0
	if count > 0 {
		v.used = max(v.used, 1) * count
	}
	return count
}

// viKey is a key in vi mode, and reports whether vi mode handled it. It keeps for u what the line
// was, and the keys of a change for the . that makes it again.
func (e *lineEditor) viKey(k key) bool {
	v, before := &e.vi, e.buffer.state()
	recall, changes := e.recall, len(e.undo.states)
	inCommand, inserting := v.command || v.pending != 0, v.inserting
	if inCommand && !inserting {
		v.undone = changes
	}
	if len(v.recorded) == 0 {
		v.used = 0
	}
	if !e.viHandle(k) {
		if inserting && !v.replayed && (k.kind == keyRune || k.kind == keyBackspace || k.kind == keyPaste) {
			v.recorded = append(v.recorded, k)
		}
		return false
	}
	switch {
	case e.recall != recall:
		e.undo.clear()
	case len(e.undo.states) == changes:
		e.undo.note(before, false, e.buffer)
	}
	if inserting && len(e.undo.states) > v.undone+1 {
		e.undo.states = e.undo.states[:v.undone+1]
	}
	if !v.replayed && (inCommand || k.kind == keyEscape) {
		e.viRecord(k, inserting && k.kind == keyEscape || !slices.Equal(before.runes, e.buffer.runes))
	}
	return true
}

// viRecord keeps the keys of a command as they are typed, its count apart, and at its end takes them
// for the last change when it was one.
func (e *lineEditor) viRecord(k key, altered bool) {
	v := &e.vi
	if v.count > 0 {
		return
	}
	v.recorded = append(v.recorded, k)
	if v.pending != 0 || v.seeking != 0 || v.inserting {
		return
	}
	if first := v.recorded[0]; altered && first.kind == keyRune && !strings.ContainsRune("uU.jknN", first.value) {
		v.changed, v.changedCount = v.recorded, v.used
	}
	v.recorded = nil
}

// again is . : the last change's keys, put where they are read next, with the count typed now or
// the one it had.
func (v *viState) again(count int) {
	if count > 0 {
		v.changedCount = count
	}
	v.count = v.changedCount
	v.replay = slices.Clone(v.changed)
}

// nextReplay is the next key . put back.
func (v *viState) nextReplay() (key, bool) {
	v.replayed = len(v.replay) > 0
	if !v.replayed {
		return key{}, false
	}
	k := v.replay[0]
	v.replay = v.replay[1:]
	return k, true
}

// viInsert goes to insert mode by a command, whose insertion is one change to u and . .
func (e *lineEditor) viInsert() { e.vi.command, e.vi.inserting = false, true }

// viEndInsert is the Escape that goes to command mode, a character back. u takes back nothing of
// what was typed before the first, as readline's does not.
func (e *lineEditor) viEndInsert() {
	if !e.vi.inserting {
		e.undo.clear()
	}
	e.vi.command, e.vi.inserting = true, false
	e.buffer.moveLeft()
}

// viOperate is d, c or y over what its motion crossed, from start to the cursor.
func (e *lineEditor) viOperate(start int) {
	b := e.buffer
	from, to := min(start, b.cursor), max(start, b.cursor)
	if e.vi.through {
		to++
	}
	if e.vi.pending != 'y' {
		e.viDelete(from, to)
		return
	}
	if to = min(to, len(b.runes)); from < to {
		e.vi.deleted = append([]rune(nil), b.runes[from:to]...)
	}
	b.cursor = from
}

// viDelete removes the runes from from to to, keeps them for p and P, and leaves the cursor
// where they began.
func (e *lineEditor) viDelete(from, to int) {
	b := e.buffer
	to = min(to, len(b.runes))
	if from < 0 || from >= to {
		return
	}
	e.vi.deleted = append([]rune(nil), b.runes[from:to]...)
	b.runes = append(b.runes[:from], b.runes[to:]...)
	b.cursor = from
}

// viPut puts back what the last deletion took, times over, at the cursor, which ends on its last
// character.
func (e *lineEditor) viPut(times int) {
	b, put := e.buffer, slices.Repeat(e.vi.deleted, times)
	if len(put) == 0 {
		return
	}
	b.runes = slices.Insert(b.runes, b.cursor, put...)
	b.cursor += len(put) - 1
}

// viSearchAgain is n, the next older history line that holds what / looked for, or N, the next newer.
func (e *lineEditor) viSearchAgain(newer bool) {
	v := &e.vi
	if v.sought == "" {
		return
	}
	at, found := e.searchOlder(v.sought, v.soughtAt)
	if newer {
		found = false
		for at = v.soughtAt + 1; at < len(e.history) && !found; at++ {
			found = strings.Contains(e.history[at], v.sought)
		}
		at--
	}
	if found {
		v.soughtAt = at
		e.buffer.replace(e.history[at])
		e.buffer.moveHome()
	}
}

func toggledCase(r rune) rune {
	if unicode.IsUpper(r) {
		return unicode.ToLower(r)
	}
	return unicode.ToUpper(r)
}

// redrawMode draws the line, or the search / began on it.
func (e *lineEditor) redrawMode(prompt string) {
	if e.searching() {
		e.drawSearch()
		return
	}
	e.redraw(prompt)
}
