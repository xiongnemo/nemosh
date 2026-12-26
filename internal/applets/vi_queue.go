package applets

import (
	"time"

	"github.com/gdamore/tcell/v2"
)

// The keys that wait to be run. A key typed goes in at the end; what a macro or a mapping stands for goes in
// at the front, vim's typeahead, so a macro run in the middle of a mapping is done before the rest of it.
//
// What one typed key sets off is one change to undo, however many commands it is, vim's undo block. A macro
// ends at the first command that fails, which is how `qaq qa...@aq @a` runs down a file and stops at its end,
// and ^C ends one that never would.

type viQueued struct {
	key rune
	// plain is a key no mapping is looked for in, a :noremap's; macro one an @ or a mapping put here.
	plain, macro bool
}

type viKeyQueue struct {
	keys []viQueued
	// recording is the register q is recording into, -1 for none, appending to what it holds when it was
	// named by a capital, and typed what has been typed since; last is @@'s register.
	recording, last int
	appending       bool
	typed           []rune
	maps            []viMapping
	abbreviations   []viAbbreviation
	// waits counts the times a key has waited for the rest of a mapping, so an old wait's end is known.
	waits int
	// remapped counts mappings taken with no key run between, for one that never ends.
	remapped int
}

// viMapWait is the end of the second a key waits for the rest of a mapping, vim's timeoutlen.
type viMapWait int

const viMapTimeout = time.Second

// typeKey is a key typed.
func (e *viEditor) typeKey(key rune) {
	if e.queue.recording >= 0 {
		e.queue.typed = append(e.queue.typed, key)
	}
	e.queue.keys = append(e.queue.keys, viQueued{key: key})
	e.runQueue(false)
}

// runQueue runs what waits: a key at a time, or the mapping the keys begin. sure is that no more of a mapping
// will come, the second it waits for having gone.
func (e *viEditor) runQueue(sure bool) {
	held := e.holding
	defer func() { e.holding = held }()
	for ran := 0; len(e.queue.keys) > 0 && !e.quit; ran++ {
		if ran%256 == 255 && e.interrupted() {
			e.queue.keys = nil
			e.say(true, "Interrupted")
			break
		}
		took, wait := e.takeMapping(sure)
		if wait {
			e.waitForMapping()
			return
		}
		if took {
			continue
		}
		next := e.queue.keys[0]
		e.queue.keys, e.queue.remapped = e.queue.keys[1:], 0
		if e.mode == viNormal && e.pending == 0 && e.op == 0 {
			e.failed = false
		}
		e.key(next.key)
		e.holding = held || len(e.queue.keys) > 0 || next.macro
		if next.macro && e.failed && e.mode == viNormal {
			e.dropMacro()
		}
	}
}

// dropMacro forgets what is left of a macro that failed.
func (e *viEditor) dropMacro() {
	kept := e.queue.keys[:0]
	for _, queued := range e.queue.keys {
		if !queued.macro {
			kept = append(kept, queued)
		}
	}
	e.queue.keys = kept
}

// interrupted is whether ^C was typed while the queue ran; what else was typed is run after it.
func (e *viEditor) interrupted() bool {
	if e.ctx.Err() != nil {
		return true
	}
	if e.screen == nil {
		return false
	}
	for e.screen.HasPendingEvent() {
		event := e.screen.PollEvent()
		if key, ok := event.(*tcell.EventKey); ok {
			for _, typed := range viKeysOf(key) {
				if typed == 3 {
					return true
				}
				e.queue.keys = append(e.queue.keys, viQueued{key: typed})
			}
		}
	}
	return false
}

// waitForMapping has the queue run on in a second as it is, if no key comes.
func (e *viEditor) waitForMapping() {
	e.queue.waits++
	wait, screen := viMapWait(e.queue.waits), e.screen
	if screen != nil {
		time.AfterFunc(viMapTimeout, func() { _ = screen.PostEvent(tcell.NewEventInterrupt(wait)) })
	}
}

// recordMacro is q: with a register's name after it, it records the keys typed into it to the next q.
func (e *viEditor) recordMacro(name rune) {
	register := name | 0x20
	if register < 'a' || register > 'z' {
		e.beep()
		return
	}
	e.queue.recording, e.queue.appending, e.queue.typed = int(register-'a'), name < 'a', nil
}

// endMacro is the q that ends it, which is no part of it.
func (e *viEditor) endMacro() {
	register := &e.registers[e.queue.recording]
	typed := e.queue.typed[:max(0, len(e.queue.typed)-1)]
	linewise := e.queue.appending && register.linewise
	if e.queue.appending {
		// Onto the last line of a register of lines, which it stays, vim's.
		held := register.text
		if linewise {
			held, typed = held[:len(held)-1], append(append([]rune(nil), typed...), '\n')
		}
		typed = append(append([]rune(nil), held...), typed...)
	}
	*register = viRegister{text: typed, linewise: linewise}
	e.queue.recording, e.queue.typed = -1, nil
}

// runMacro is @ and a register's name, @ again for the last one, or : for the last ex command: its text is
// typed, count times.
func (e *viEditor) runMacro(name rune) {
	index := int(name|0x20) - 'a'
	var text []rune
	switch {
	case name == '@' && e.queue.last >= 0:
		index = e.queue.last
	case name == ':' && e.lastEx != "":
		text = append([]rune(":"+e.lastEx), viEnter)
	case index < 0 || index > 25:
		e.beep()
		return
	}
	if text == nil {
		register := e.registers[index]
		if len(register.text) == 0 {
			e.say(true, "Nothing in register %c", registerName(index))
			return
		}
		e.queue.last, text = index, register.text
	}
	for range e.times() {
		e.pushKeys(text, false, true)
	}
}

// pushKeys puts keys at the front of the queue. A newline in them is Enter, a line's end in a register.
func (e *viEditor) pushKeys(keys []rune, plain, macro bool) {
	pushed := make([]viQueued, 0, len(keys)+len(e.queue.keys))
	for _, key := range keys {
		if key == '\n' {
			key = viEnter
		}
		pushed = append(pushed, viQueued{key: key, plain: plain, macro: macro})
	}
	e.queue.keys = append(pushed, e.queue.keys...)
}

// typeAll runs keys to their end now, :normal's, and leaves whatever they left unfinished, vim's.
func (e *viEditor) typeAll(keys []rune, plain bool) {
	waiting := e.queue.keys
	e.queue.keys = nil
	e.pushKeys(keys, plain, true)
	e.failed = false
	e.runQueue(true)
	for range 3 {
		if e.mode != viNormal || e.pending != 0 || e.op != 0 || e.visual != 0 {
			e.key(viEscape)
		}
	}
	e.count, e.queue.keys = 0, waiting
}
