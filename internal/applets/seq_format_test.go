package applets_test

import (
	"strings"
	"testing"
)

// seq -f FORMAT is GNU's, which busybox's seq has not got: one floating-point directive, with C's
// flags, width and precision, and any text around it, %% a percent sign. Each case was measured
// with GNU seq 9 (Git for Windows): %g is C's, six significant digits rather than Go's shortest, %a
// writes its exponent in as few digits as it needs, and a format with no directive, two, an
// integer one or a bare % is refused in GNU's words, as -f is together with -w.
func TestSeq_formatsAsGNUDoes(t *testing.T) {
	view := permuteTestView{cwd: t.TempDir()}
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"-f", "%03g", "3"}, "001\n002\n003\n"},
		{[]string{"-f", "x%.2fy", "1", "0.5", "2"}, "x1.00y\nx1.50y\nx2.00y\n"},
		{[]string{"-f", "%e", "2"}, "1.000000e+00\n2.000000e+00\n"},
		{[]string{"-f", "n=%g%%", "2"}, "n=1%\nn=2%\n"},
		{[]string{"--format=%5.1f", "1", "2"}, "  1.0\n  2.0\n"},
		{[]string{"-f", "%-4gX", "2"}, "1   X\n2   X\n"},
		{[]string{"-f", "%+g", "2"}, "+1\n+2\n"},
		{[]string{"-f", "% g", "1"}, " 1\n"},
		{[]string{"-f", "%G", "1e10", "1e10"}, "1E+10\n"},
		{[]string{"-f", "%g", "1234567", "1234567"}, "1.23457e+06\n"},
		{[]string{"-f", "%g", "0.1", "0.2", "0.5"}, "0.1\n0.3\n0.5\n"},
		// 0.1 + 0.2 is past 0.3 in a double, but it prints as 0.3, so GNU prints it; busybox,
		// without -f, stops at 0.1. A number past LAST that prints as the one before it is not.
		{[]string{"-f", "%g", "0.1", "0.2", "0.3"}, "0.1\n0.3\n"},
		{[]string{"-f", "%.0f", "0", "0.4", "1"}, "0\n0\n1\n"},
		{[]string{"-f", "%.1f", "0", "0.3", "1"}, "0.0\n0.3\n0.6\n0.9\n"},
		{[]string{"-f", "%a", "1"}, "0x1p+0\n"},
		{[]string{"-f", "%a", "1024", "1024"}, "0x1p+10\n"},
		{[]string{"-f", "%010a", "1.5", "1.5"}, "0x001.8p+0\n"},
		{[]string{"-f", "%-10aX", "1.5", "1.5"}, "0x1.8p+0  X\n"},
		{[]string{"-f", "%10a", "1.5", "1.5"}, "  0x1.8p+0\n"},
		{[]string{"-f", "%.2a", "1.5", "1.5"}, "0x1.80p+0\n"},
		{[]string{"-f", "%A", "1.5", "1.5"}, "0X1.8P+0\n"},
		{[]string{"-f", "%010a", "--", "-1.5", "-1.5"}, "-0x01.8p+0\n"},
		{[]string{"-f", "%+010g", "1.5", "1.5"}, "+0000001.5\n"},
		{[]string{"-f", "% 08.2f", "1.5", "1.5"}, " 0001.50\n"},
		{[]string{"-f", "%#g", "1"}, "1.00000\n"},
		{[]string{"-f", "%'g", "1000", "1000"}, "1000\n"},
		{[]string{"-f", "%10.3e", "1234", "1234"}, " 1.234e+03\n"},
		{[]string{"-f", "%.f", "1.5", "1.5"}, "2\n"},
		{[]string{"-f", "%Lg", "2"}, "1\n2\n"},
		{[]string{"-f", `%g\n`, "1"}, "1\\n\n"},
		{[]string{"-f", "%05.1f", "-s", ", ", "1", "2"}, "001.0, 002.0\n"},
		{[]string{"-f", "%g", "-1", "1"}, "-1\n0\n1\n"},
		{[]string{"-s,", "--equal-width", "8", "10"}, "08,09,10\n"},
		{[]string{"--separator=:", "3"}, "1:2:3\n"},
	} {
		stdout, stderr, err := runPermuted(t, view, "", append([]string{"seq"}, test.args...)...)
		if stdout != test.want || stderr != "" || err != nil {
			t.Errorf("seq %q: got %q, %q, %v; want %q", test.args, stdout, stderr, err, test.want)
		}
	}
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"-f", "%d", "1"}, "format '%d' has unknown %d directive"},
		{[]string{"-f", "%i", "1"}, "format '%i' has unknown %i directive"},
		{[]string{"-f", "abc", "1"}, "format 'abc' has no % directive"},
		{[]string{"-f", "a%%b", "1"}, "format 'a%%b' has no % directive"},
		{[]string{"-f", "%g %g", "1"}, "format '%g %g' has too many % directives"},
		{[]string{"-f", "%", "1"}, "format '%' ends in %"},
		{[]string{"-f", "%5", "1"}, "format '%5' ends in %"},
		{[]string{"-w", "-f", "%g", "1"}, "format string may not be specified when printing equal width strings"},
	} {
		stdout, _, err := runPermuted(t, view, "", append([]string{"seq"}, test.args...)...)
		if err == nil || !strings.Contains(err.Error(), test.want) || stdout != "" {
			t.Errorf("seq %q: got %q, %v; want the error %q", test.args, stdout, err, test.want)
		}
	}
}
