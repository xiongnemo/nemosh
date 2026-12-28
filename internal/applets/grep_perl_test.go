package applets_test

import (
	"strings"
	"testing"
)

// In a line that is not ASCII a word is Unicode's under -P, as PCRE's is, and \d is 0 to 9 alone. What
// PCRE has and this has not is refused by name, and a pattern that goes back over a line without end is
// given up and said, rather than answered.
func TestGrepPerl_beyondDebiansTable(t *testing.T) {
	for _, test := range []struct{ pattern, input, want string }{
		{`\w+`, "中文 naïve ٣\n", "中文\nnaïve\n٣\n"},
		{`\d+`, "٣ 3\n", "3\n"},
		{`\b\w{2}\b`, "中文 abc é1\n", "中文\né1\n"},
		{`[[:upper:]]+`, "ÀB c\n", "ÀB\n"},
		{`(?<=文)\W+`, "中文，好\n", "，\n"},
		{`(?i)É+`, "éÉ\n", "éÉ\n"},
		{`(\p{L})\1`, "aa 好好\n", "aa\n好好\n"},
		// A count is a count with a zero before it, which RE2 reads as text.
		{`\d{02}`, "1234 {02}\n", "12\n34\n02\n"},
		{`a{01,03}`, "aaaa\n", "aaa\na\n"},
	} {
		stdout, stderr, err := runAppletWithInput(t, test.input, "grep", "-oP", test.pattern)
		if err != nil || stdout != test.want {
			t.Errorf("%s: %q, %q, %v; want %q", test.pattern, stdout, stderr, err, test.want)
		}
	}
	for pattern, says := range map[string]string{
		`(?R)`: "(?R", `(*SKIP)a`: "verb", `(?<=a+)b`: "not fixed length", `(?(1)a|b)`: "(?(", `\X`: `\X`, `(?<n>a)\k<m>`: "non-existent", `(?=a`: "missing closing",
		`a)|(b`: "unmatched closing",
	} {
		_, stderr, err := runAppletWithInput(t, "a\n", "grep", "-P", pattern)
		if err == nil || !strings.Contains(stderr+err.Error(), says) {
			t.Errorf("%s: %q, %v; want it to say %q", pattern, stderr, err, says)
		}
	}
	_, stderr, err := runAppletWithInput(t, strings.Repeat("a", 60)+"\n", "grep", "-P", `(a+)+(?=b)c`)
	if err == nil || !strings.Contains(stderr+err.Error(), "backtracking limit") {
		t.Errorf("a pattern without end: %q, %v", stderr, err)
	}
}
