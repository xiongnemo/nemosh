package main

import (
	"io"
	"time"
	"unicode/utf8"
)

// A paste no terminal marked, told from typing by how fast it came.
//
// Windows Terminal brackets a paste, and readPaste takes it whole. Windows 10's console does not,
// over ssh to it either: the text comes as the keys that would type it, and a Tab in it asked for a
// completion, so a table's row lost its tabs. The keys come all at once, though, and nobody types
// a hundred a second. So a Tab with more straight behind it, in input that came at that rate, is
// text. One with nothing behind it is a key somebody pressed, and so is one typed while the editor
// was busy or a command ran: those are waiting together as well, but took time to come.

const (
	// pasteGap is how soon after a Tab the next key of a paste is there; editor_burst.go has the
	// same for nano.
	pasteGap = 5 * time.Millisecond
	// typedKeyTime is less than any key takes to type, a held one repeating at 33 ms.
	typedKeyTime = 10 * time.Millisecond
)

// keyArrival is what is known of the input since the editor last had none and waited: when it
// began to come, how many bytes have, and whether it was found to be a paste. The zero value is
// input whose beginning nobody saw.
type keyArrival struct {
	began  time.Time
	bytes  int
	pasted bool
}

// readKeys adds what the console has to the keys pending, waiting for some.
func (e *lineEditor) readKeys() error {
	waited := e.inputWaiting != nil && !e.inputWaiting(0)
	chunk := make([]byte, 64)
	count, err := e.input.Read(chunk)
	if waited {
		e.arrival = keyArrival{began: time.Now()}
	}
	if count > 0 {
		e.arrival.bytes += count
		e.pending = append(e.pending, chunk[:count]...)
		return nil
	}
	if err == nil {
		err = io.EOF
	}
	return err
}

// fast is whether it came faster than typing does.
func (a keyArrival) fast() bool {
	return a.pasted || !a.began.IsZero() && time.Since(a.began) < time.Duration(a.bytes)*typedKeyTime
}

// inPaste reports whether the next key is one of a paste, with more of it behind that key.
func (e *lineEditor) inPaste() bool {
	e.arrival.pasted = e.arrival.fast() && (len(e.pending) > 1 || e.inputWaiting != nil && e.inputWaiting(pasteGap))
	return e.arrival.pasted
}

// endLineArrival is Enter's: the lines behind it in a paste are still the paste, however long the
// command takes. With none there, what comes while the command runs is typed.
func (e *lineEditor) endLineArrival() {
	more := len(e.pending) > 0 || e.inputWaiting != nil && e.inputWaiting(0)
	e.arrival = keyArrival{pasted: more && e.arrival.fast()}
}

// moreTextPending reports whether the next key is text already read, so that a drawing now would
// be drawn over at once.
func (e *lineEditor) moreTextPending() bool {
	return len(e.pending) > 0 && e.pending[0] >= ' ' && e.pending[0] != 0x7f && utf8.FullRune(e.pending)
}
