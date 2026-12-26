package main

import "testing"

// What follows a letter that takes a value is the value, `cut -f1` and `wget -Ofile`: its letters
// are no options, and were drawn as unknown ones. So were every option of a builtin, find's and
// test's words, a number and --help, none of which the table says anything against.
func TestOptionStanding_readsAValueAfterItsLetter(t *testing.T) {
	for _, test := range []struct {
		command, word string
		want          optionVerdict
	}{
		{"cut", "-d:", optionAccepted}, {"cut", "-f1,3", optionAccepted}, {"head", "-n5", optionAccepted},
		{"wget", "-qOfile", optionAccepted}, {"wget", "-nv", optionAccepted}, {"wget", "-qnH", optionAccepted},
		{"sed", "-i.bak", optionAccepted}, {"date", "-Iseconds", optionAccepted}, {"grep", "-rnA3", optionAccepted},
		{"xargs", "-I{}", optionAccepted}, {"ls", "--help", optionAccepted}, {"kill", "--help", optionAccepted},
		{"set", "-e", notAnOption}, {"read", "-r", notAnOption}, {"kill", "-9", notAnOption}, {"test", "-f", notAnOption},
		{"find", "-name", notAnOption}, {"head", "-5", notAnOption}, {"pkill", "-KILL", notAnOption},
		{"chmod", "-w", notAnOption}, {"seq", "-1.5", notAnOption}, {"pkill", "-Zf", optionUnknown},
		{"cut", "-Zd:", optionUnknown}, {"ls", "-aZ", optionUnknown}, {"wget", "-qZO", optionUnknown},
	} {
		if got := optionStanding(test.command, test.word); got != test.want {
			t.Errorf("%s %s: %v, want %v", test.command, test.word, got, test.want)
		}
	}
}
