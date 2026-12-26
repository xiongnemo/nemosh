package applets

import (
	"testing"

	"golang.org/x/sys/windows"
)

// What each setting sets and clears of a console's input mode, and what undoes it.
func TestSttyConsoleBits(t *testing.T) {
	const cooked = windows.ENABLE_LINE_INPUT | windows.ENABLE_ECHO_INPUT | windows.ENABLE_PROCESSED_INPUT
	for _, test := range []struct {
		settings []string
		want     uint32
	}{
		{[]string{"raw"}, 0}, {[]string{"-cooked"}, 0}, {[]string{"raw", "-raw"}, cooked}, {[]string{"raw", "cooked"}, cooked},
		{[]string{"-icanon"}, windows.ENABLE_PROCESSED_INPUT}, {[]string{"cbreak"}, windows.ENABLE_PROCESSED_INPUT},
		{[]string{"-icanon", "icanon"}, cooked}, {[]string{"cbreak", "-cbreak"}, cooked},
		{[]string{"-isig"}, windows.ENABLE_LINE_INPUT | windows.ENABLE_ECHO_INPUT}, {[]string{"-isig", "isig"}, cooked}, {[]string{"-ixon"}, cooked},
	} {
		mode := uint32(cooked)
		for _, setting := range test.settings {
			set, clear, ok := sttyConsoleBits(setting)
			if !ok {
				t.Fatalf("%s is no setting", setting)
			}
			mode = mode&^clear | set
		}
		if mode != test.want {
			t.Errorf("%q leaves %#x, want %#x", test.settings, mode, test.want)
		}
	}
	for _, setting := range []string{"ixon", "opost", "echo", "9600"} {
		if _, _, ok := sttyConsoleBits(setting); ok {
			t.Errorf("%s is taken for a console's mode", setting)
		}
	}
	if sttyAsItIs("min", "1") != nil || sttyAsItIs("time", "0") != nil || sttyAsItIs("erase", "^?") != nil || sttyAsItIs("min", "0") == nil || sttyAsItIs("erase", "x") == nil {
		t.Error("what a console does anyway is not what is taken")
	}
}
