package applets_test

import (
	"regexp"
	"testing"
)

// `quote WORD` is busybox-w32's way to have a word that is an operator or a function be a value, and
// `+ WORD` GNU's. Each answer is busybox's, and the last four GNU's, whose busybox has no +. A + with
// an operator after it is a value, as busybox reads it.
func TestExpr_quotesAWord(t *testing.T) {
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"quote", "length"}, "length\n"},
		{[]string{"quote", "+", ":", "."}, "1\n"},
		{[]string{"quote", "match", ":", "m.*"}, "5\n"},
		{[]string{"length", "quote", "length"}, "6\n"},
		{[]string{"substr", "quote", "match", "1", "2"}, "ma\n"},
		{[]string{"quote", "quote"}, "quote\n"},
		{[]string{"+", ":", "."}, "1\n"},
		{[]string{"+"}, "+\n"},
		{[]string{"+", "length"}, "length\n"},
		{[]string{"length", "+", "index"}, "5\n"},
		{[]string{"1", "+", "+", "2"}, "3\n"},
		{[]string{"+", "match", ":", ".*"}, "5\n"},
	} {
		if stdout, stderr, err := runSmall(t, t.TempDir(), "", "expr", test.args...); stdout != test.want || err != nil {
			t.Errorf("expr %q: %q, %q, %v; want %q", test.args, stdout, stderr, err, test.want)
		}
	}
	if stdout, _, err := runSmall(t, t.TempDir(), "", "expr", "quote"); err == nil {
		t.Errorf("expr quote alone: %q", stdout)
	}
}

// ts reads a FORMAT for -s and -i too, and %.S, %.s and %.T are the time with its millionths.
func TestTs_formats(t *testing.T) {
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"%.S"}, `^\d\d\.\d{6} x\n$`},
		{[]string{"%H:%M:%.S"}, `^\d\d:\d\d:\d\d\.\d{6} x\n$`},
		{[]string{"%.s"}, `^\d{10}\.\d{6} x\n$`},
		{[]string{"%.T"}, `^\d\d:\d\d:\d\d\.\d{6} x\n$`},
		{[]string{"%%.S"}, `^%\.S x\n$`},
		{[]string{"-s"}, `^00:00:0\d x\n$`},
		{[]string{"-s", "%Y %j %.S"}, `^1970 001 0\d\.\d{6} x\n$`},
		{[]string{"-i", "%s"}, `^\d x\n$`},
	} {
		stdout, stderr, err := runSmall(t, t.TempDir(), "x\n", "ts", test.args...)
		if err != nil || !regexp.MustCompile(test.want).MatchString(stdout) {
			t.Errorf("ts %q: %q, %q, %v; want %s", test.args, stdout, stderr, err, test.want)
		}
	}
}
