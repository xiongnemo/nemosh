package applets

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/sys/windows"
)

// A console's key records as the text a terminal sends, which is what tcell reads.
//
// It is tcell's own reading of them (tty_win.go) but for one key: Alt released. A character
// the keyboard cannot type is pasted by the console as Alt pressed and released with the
// character in the release, the way Alt and a number on the keypad have always typed one, and
// tcell takes a release for nothing. In Windows 10's console -- a window of its own, and the
// ConPTY sshd runs a session in -- a paste into nano or vi lost every “ ” — … · → £ and every
// emoji, on the screen and in the file written from it, measured 2026-12-28. Windows
// Terminal's console types them outright.

// consoleRecord is an INPUT_RECORD with its KEY_EVENT_RECORD, the one event with fields read.
type consoleRecord struct {
	eventType   uint16
	_           uint16
	keyDown     int32
	repeat      uint16
	virtualKey  uint16
	scanCode    uint16
	char        uint16
	controlKeys uint32
}

// consoleKeys reads the records. The two halves of a character past U+FFFF come one at a
// time, typed or released, and the first is kept until the second.
type consoleKeys struct{ typed, released utf16Halves }

// appendKey adds what a key record sends.
func (k *consoleKeys) appendKey(text []byte, key consoleRecord) []byte {
	switch {
	case key.keyDown == 0:
		if key.virtualKey == windows.VK_MENU && key.char != 0 {
			return k.released.append(text, key.char, 1)
		}
		return text
	case key.virtualKey != 0 || key.scanCode != 0:
		// win32-input-mode's sequence, which carries what a character alone does not.
		return fmt.Appendf(text, "\x1b[%d;%d;%d;1;%d;%d_",
			key.virtualKey, key.scanCode, key.char, key.controlKeys, max(1, key.repeat))
	}
	return k.typed.append(text, key.char, int(max(1, key.repeat)))
}

// altKey is how win32-input-mode's sequence for Alt begins, VK_MENU's.
const altKey = "\x1b[18;"

// takeReleases puts the character a released Alt carries in place of its sequence. A console
// that has win32-input-mode, as every one since Windows 11 has, gives the records in text once
// tcell has asked for the mode, the releases among them. The text is rewritten where it is.
func (k *consoleKeys) takeReleases(text []byte) []byte {
	if !bytes.Contains(text, []byte(altKey)) {
		return text
	}
	taken := text[:0]
	for {
		at := bytes.Index(text, []byte(altKey))
		if at < 0 {
			return append(taken, text...)
		}
		end := at + len(altKey)
		for end < len(text) && isSequenceParameter(text[end]) {
			end++
		}
		taken = append(taken, text[:at]...)
		if unit := releasedCharacter(text[at:end]); unit != 0 && end < len(text) && text[end] == '_' {
			taken = k.released.append(taken, unit, 1)
			end++
		} else {
			taken = append(taken, text[at:end]...)
		}
		text = text[end:]
	}
}

// releasedCharacter is the character in a sequence of Vk;Sc;Uc;Kd;Cs;Rc whose key came up, or
// 0 for one that went down or has none.
func releasedCharacter(sequence []byte) uint16 {
	fields := strings.Split(string(sequence[len("\x1b["):]), ";")
	if len(fields) < 4 || fields[3] != "0" {
		return 0
	}
	unit, err := strconv.ParseUint(fields[2], 10, 16)
	if err != nil {
		return 0
	}
	return uint16(unit)
}

func isSequenceParameter(b byte) bool { return b == ';' || b >= '0' && b <= '9' }

// unfinished is where a sequence the text stops in the middle of begins, or the text's end.
func unfinished(text []byte) int {
	at := bytes.LastIndexByte(text, 0x1b)
	if at < 0 {
		return len(text)
	}
	for index, b := range text[at+1:] {
		if index == 0 && b != '[' || index > 0 && !isSequenceParameter(b) {
			return len(text)
		}
	}
	return at
}

// utf16Halves is the first half of a surrogate pair, until the second comes.
type utf16Halves struct{ high rune }

// append adds a UTF-16 unit as UTF-8, a half without its other as U+FFFD.
func (h *utf16Halves) append(text []byte, unit uint16, repeat int) []byte {
	high, character := h.high, rune(unit)
	h.high = 0
	switch {
	case utf16.IsSurrogate(character) && (high == 0 || character < 0xdc00):
		if character < 0xdc00 {
			h.high = character
			if high == 0 {
				return text
			}
		}
		return utf8.AppendRune(text, utf8.RuneError)
	case utf16.IsSurrogate(character):
		character = utf16.DecodeRune(high, character)
	case high != 0:
		text = utf8.AppendRune(text, utf8.RuneError)
	}
	for range repeat {
		text = utf8.AppendRune(text, character)
	}
	return text
}
