package applets

import (
	"testing"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// altTyped is text as Windows 10's console pastes a character no key types: Alt pressed, and
// released with the character, half a character at a time past U+FFFF.
func altTyped(text string) []consoleRecord {
	var records []consoleRecord
	for _, unit := range utf16.Encode([]rune(text)) {
		records = append(records,
			consoleRecord{eventType: windows.KEY_EVENT, keyDown: 1, repeat: 1, virtualKey: windows.VK_MENU, scanCode: 56, controlKeys: 2},
			consoleRecord{eventType: windows.KEY_EVENT, repeat: 1, virtualKey: windows.VK_MENU, scanCode: 56, char: unit})
	}
	return records
}

// plainTyped is text as a paste of what a key does type comes: pressed with no virtual key, and
// released with one.
func plainTyped(text string) []consoleRecord {
	var records []consoleRecord
	for _, unit := range utf16.Encode([]rune(text)) {
		records = append(records,
			consoleRecord{eventType: windows.KEY_EVENT, keyDown: 1, repeat: 1, char: unit},
			consoleRecord{eventType: windows.KEY_EVENT, repeat: 1, virtualKey: 0x41, scanCode: 30, char: unit})
	}
	return records
}

func TestConsoleKeys_readAKeyAsATerminalSendsIt(t *testing.T) {
	const altDown = "\x1b[18;56;0;1;2;1_"
	arrow := consoleRecord{eventType: windows.KEY_EVENT, keyDown: 1, repeat: 2, virtualKey: windows.VK_UP, scanCode: 72, controlKeys: 0x100}
	for _, c := range []struct {
		name    string
		records []consoleRecord
		want    string
	}{
		{"a character is typed once", plainTyped("a中👍"), "a中👍"},
		{"one no key types is in Alt's release", altTyped("—"), altDown + "—"},
		{"and past U+FFFF in two", altTyped("👍"), altDown + altDown + "👍"},
		{"Alt alone types nothing", []consoleRecord{{eventType: windows.KEY_EVENT, virtualKey: windows.VK_MENU, scanCode: 56}}, ""},
		{"a key that types nothing is its sequence", []consoleRecord{arrow}, "\x1b[38;72;0;1;256;2_"},
		{"held down it repeats", []consoleRecord{{keyDown: 1, repeat: 3, char: 'x'}}, "xxx"},
		{"half a character is said to be", []consoleRecord{{keyDown: 1, char: 0xd83d}, {keyDown: 1, char: 'x'}}, "\ufffdx"},
		{"and the other half", []consoleRecord{{keyDown: 1, char: 0xdc4d}}, "\ufffd"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var keys consoleKeys
			var text []byte
			for _, record := range c.records {
				text = keys.appendKey(text, record)
			}
			if string(text) != c.want {
				t.Errorf("got %q, want %q", text, c.want)
			}
		})
	}
}

func TestConsoleKeys_takeAReleaseWrittenAsText(t *testing.T) {
	for _, c := range []struct{ name, text, want string }{
		{"the character is in its place", "a\x1b[18;56;0;1;2;1_\x1b[18;56;8212;0;0;1_b", "a\x1b[18;56;0;1;2;1_—b"},
		{"in two halves", "\x1b[18;56;55357;0;0;1_\x1b[18;56;56397;0;0;1_", "👍"},
		{"a release with none is left", "\x1b[18;56;0;0;0;1_x", "\x1b[18;56;0;0;0;1_x"},
		{"another key's is left", "\x1b[65;30;97;0;0;1_", "\x1b[65;30;97;0;0;1_"},
		{"Shift+F7 begins as Alt does", "\x1b[18;2~\x1b[18;56;8212;0;0;1_", "\x1b[18;2~—"},
		{"text is text", "[18;56;8212;0;0;1_ 中", "[18;56;8212;0;0;1_ 中"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var keys consoleKeys
			if got := string(keys.takeReleases([]byte(c.text))); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestUnfinished_isWhereASequenceWasCut(t *testing.T) {
	for text, want := range map[string]int{
		"": 0, "ab": 2, "a\x1b": 1, "a\x1b[": 1, "a\x1b[18;56;82": 1,
		"a\x1b[18;56;8212;0;0;1_": 20, "a\x1bb": 3, "\x1b[A\x1b[1": 3,
	} {
		if got := unfinished([]byte(text)); got != want {
			t.Errorf("unfinished(%q) = %d, want %d", text, got, want)
		}
	}
}
