package applets_test

import "testing"

// strings -f puts the FILE before each string, `{standard input}` for standard input, before an
// offset too, as busybox's does; it was taken and did nothing. Measured against busybox-w32.
func TestStrings_fileNamesEachString(t *testing.T) {
	data := "\x00\x01hello\x00\x02world!\x00"
	dir := writeSmallFixture(t, map[string]string{"bin1.dat": data})
	for _, test := range []struct {
		args  []string
		stdin string
		want  string
	}{
		{[]string{"-f", "bin1.dat"}, "", "bin1.dat: hello\nbin1.dat: world!\n"},
		{[]string{"-f", "-o", "bin1.dat"}, "", "bin1.dat:       2 hello\nbin1.dat:      11 world!\n"},
		{[]string{"-f", "-t", "x", "bin1.dat", "bin1.dat"}, "", "bin1.dat:       2 hello\nbin1.dat:       9 world!\nbin1.dat:       2 hello\nbin1.dat:       9 world!\n"},
		{[]string{"-f"}, data, "{standard input}: hello\n{standard input}: world!\n"},
		{[]string{"bin1.dat"}, "", "hello\nworld!\n"},
	} {
		if got, stderr, err := runSmall(t, dir, test.stdin, "strings", test.args...); got != test.want || err != nil {
			t.Errorf("strings %v = %q, %v (%s), want %q", test.args, got, err, stderr, test.want)
		}
	}
}
