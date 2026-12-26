package applets

import "testing"

// ? reads a line and runs it, as busybox's does, and !<r, GNU's, runs r unless the top is less.
func TestDc_readsALineAndNegatesATest(t *testing.T) {
	for _, test := range []struct{ script, input, want string }{
		{"? p ? p", "3 4 +\n5 6 *\n", "7\n30\n"},
		{"? 1 p", "", "1\n"},
		{"[[yes]p]sa 1 2 !<a", "", "yes\n"},
		{"[[yes]p]sa 2 1 !<a", "", ""},
		{"[[yes]p]sa 1 1 !=a", "", ""},
		{"[[yes]p]sa 1 2 !=a", "", "yes\n"},
	} {
		stdout, stderr, status := runApplet(t, "dc", []string{"-e", test.script}, test.input)
		if stdout != test.want || stderr != "" || status != 0 {
			t.Errorf("%s: %q, %q, %d; want %q", test.script, stdout, stderr, status, test.want)
		}
	}
	if stdout, _, _ := runApplet(t, "dc", nil, "2 3\n? * p\n7\n"); stdout != "21\n" {
		t.Errorf("a line of the session's own is read by its ?: %q", stdout)
	}
}
