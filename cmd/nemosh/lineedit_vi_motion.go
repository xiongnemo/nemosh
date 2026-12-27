package main

import (
	"strings"
	"unicode"
)

// viFind is the last f, F, t or T, which ; and , make again: the command and its character.
type viFind struct{ motion, target rune }

// viMove makes a motion count times, or once for a count of 0, and reports whether key is one that
// could be made. eat is whether w and W go on over the blanks after the last word. The word motions,
// 0, $, h, l and a space are busybox's; the others are readline's, which busybox has not.
func (e *lineEditor) viMove(motion rune, count int, eat bool) bool {
	b, times := e.buffer, max(count, 1)
	e.vi.through = motion == 'e' || motion == 'E' || motion == '%'
	switch motion {
	case 'w', 'W', 'e', 'E', 'b', 'B':
		for turn := range times {
			viMotion(b, motion, eat || turn < times-1)
		}
	case '0':
		b.moveHome()
	case '$':
		b.moveEnd()
	case 'h':
		b.cursor = max(b.cursor-times, 0)
	case 'l', ' ':
		b.cursor = min(b.cursor+times, len(b.runes))
	case '^':
		b.moveHome()
		for b.cursor < len(b.runes)-1 && unicode.IsSpace(b.runes[b.cursor]) {
			b.cursor++
		}
	case '|':
		b.cursor = min(times-1, len(b.runes))
	case '%':
		return viMatch(b)
	case ';', ',':
		return e.viFindAgain(motion == ',', times)
	default:
		return false
	}
	return true
}

// viFindTo is f, F, t or T: to the count'th target ahead or, for the capitals, behind, and t and T
// stop one short of it. One that is not there moves nothing.
func (e *lineEditor) viFindTo(find viFind, count int) bool {
	b, step := e.buffer, 1
	if unicode.IsUpper(find.motion) {
		step = -1
	}
	at := b.cursor
	for turns := max(count, 1); turns > 0; {
		at += step
		if at < 0 || at >= len(b.runes) {
			return false
		}
		if b.runes[at] == find.target {
			turns--
		}
	}
	if find.motion == 't' || find.motion == 'T' {
		at -= step
	}
	b.cursor = at
	e.vi.through = step > 0
	return true
}

// viFindAgain is ; and, reversed, `,`. After a t it stays where it is, as readline's does.
func (e *lineEditor) viFindAgain(reversed bool, count int) bool {
	find := e.vi.find
	if find.target == 0 {
		return false
	}
	if reversed {
		if unicode.IsUpper(find.motion) {
			find.motion = unicode.ToLower(find.motion)
		} else {
			find.motion = unicode.ToUpper(find.motion)
		}
	}
	return e.viFindTo(find, count)
}

// viMatch is %: from the first bracket at the cursor or after it to the one that matches it.
func viMatch(b *lineBuffer) bool {
	const brackets = "([{)]}"
	for at := b.cursor; at < len(b.runes); at++ {
		kind := strings.IndexRune(brackets, b.runes[at])
		if kind < 0 {
			continue
		}
		step := 1
		if kind > 2 {
			step = -1
		}
		open, other := b.runes[at], rune(brackets[(kind+3)%6])
		for depth := 0; at >= 0 && at < len(b.runes); at += step {
			switch b.runes[at] {
			case open:
				depth++
			case other:
				depth--
			}
			if depth == 0 {
				b.cursor = at
				return true
			}
		}
		return false
	}
	return false
}

// viMotion moves the cursor as busybox's vi_word_motion and its five siblings move it. eat is
// whether w and W go on over the blanks after the word.
func viMotion(b *lineBuffer, motion rune, eat bool) {
	line, at := b.runes, b.cursor
	is := func(index int, class func(rune) bool) bool {
		return index >= 0 && index < len(line) && class(line[index])
	}
	notSpace := func(r rune) bool { return !unicode.IsSpace(r) }
	skip := func(class func(rune) bool, step int, limit int) {
		for at != limit && is(at+step, class) {
			at += step
		}
	}
	switch motion {
	case 'W':
		for at < len(line) && !unicode.IsSpace(line[at]) {
			at++
		}
		for eat && at < len(line) && unicode.IsSpace(line[at]) {
			at++
		}
	case 'w':
		if class := viClass(line, at); class != nil {
			skip(class, 1, len(line))
		}
		if at < len(line) {
			at++
		}
		for eat && at < len(line) && unicode.IsSpace(line[at]) {
			at++
		}
	case 'E':
		at = min(at+1, len(line))
		for at < len(line) && unicode.IsSpace(line[at]) {
			at++
		}
		skip(notSpace, 1, len(line)-1)
	case 'e':
		if at >= len(line)-1 {
			break
		}
		at++
		for at < len(line)-1 && unicode.IsSpace(line[at]) {
			at++
		}
		if class := viClass(line, at); class != nil && at < len(line)-1 {
			skip(class, 1, len(line)-1)
		}
	case 'B':
		for at > 0 && unicode.IsSpace(line[at-1]) {
			at--
		}
		for at > 0 && !unicode.IsSpace(line[at-1]) {
			at--
		}
	case 'b':
		if at <= 0 {
			break
		}
		at--
		for at > 0 && unicode.IsSpace(line[at]) {
			at--
		}
		if class := viClass(line, at); class != nil && at > 0 {
			skip(class, -1, 0)
		}
	}
	b.cursor = at
}

// viClass is the kind of word the rune at index belongs to, busybox's two: letters, digits
// and underscore, or punctuation. A blank, or the end of the line, is neither.
func viClass(line []rune, index int) func(rune) bool {
	if index < 0 || index >= len(line) {
		return nil
	}
	switch r := line[index]; {
	case isViWord(r):
		return isViWord
	case unicode.IsPunct(r) || unicode.IsSymbol(r):
		return func(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) }
	}
	return nil
}

func isViWord(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }
