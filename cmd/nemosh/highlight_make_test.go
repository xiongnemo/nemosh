package main

import "testing"

// make is GNU make where PATH has one, so its options are not this shell's to call unknown: `make
// -B` is GNU's. pdpmake is always the applet, whose options are.
func TestOptionStanding_leavesMakesOptionsToPath(t *testing.T) {
	for _, test := range []struct {
		command, word string
		want          optionVerdict
	}{
		{"make", "-B", notAnOption}, {"make", "--jobs=4", notAnOption},
		{"pdpmake", "-B", optionUnknown}, {"pdpmake", "-n", optionAccepted},
	} {
		if got := optionStanding(test.command, test.word); got != test.want {
			t.Errorf("%s %s: %v, want %v", test.command, test.word, got, test.want)
		}
	}
}
