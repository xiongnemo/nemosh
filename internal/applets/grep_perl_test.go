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
		// A count is a count with a zero before it, blanks in it or no first number, which RE2 reads as
		// text; these are the answers of Debian 13's grep, whose PCRE2 is 10.46.
		{`\d{02}`, "1234 {02}\n", "12\n34\n02\n"},
		{`a{01,03}`, "aaaa\n", "aaa\na\n"},
		{`a{,2}`, "aaa{,2}\n", "aa\na\n"},
		{`a{ 1, 2 }`, "aaa a{ 1, 2 }\n", "aa\na\na\n"},
		{`a{2 }`, "aaa\n", "aa\n"},
		{`a{,2}+a`, "aaa\n", "aaa\n"},
		{`a{,}`, "aaaa a{,}\n", "a{,}\n"},
		{`a{ }`, "a{ }\n", "a{ }\n"},
		{`a{1 2}`, "a{1 2}\n", "a{1 2}\n"},
		{`(?xx)[a b]`, "a b\n", "a\nb\n"},
		{`(?xx)[a - c]+(?x)[ ]`, "ab c \n", "ab \nc \n"},
		{`\p{L&}+`, "aB1é\n", "aB\né\n"},
		// Any case of letter is upper case where case does not matter.
		{`(?i)\p{Lu}+`, "aB1é\n", "aB\né\n"},
		{`(?i)\P{Ll}+`, "aB1é\n", "1\n"},
		{`(?i)\p{Lt}+`, "aB1-\n", "aB\n"},
		{`(?i)[^\p{Lt}]+`, "aB1-\n", "1-\n"},
		// A comment, or a blank under (?x), may stand before a count; and a turn of a loop that takes
		// nothing ends it, its group set all the same.
		{`\W(?#x){2}`, "a--b\n", "--\n"},
		{`(?x)a {2} b +`, "aabb\n", "aabb\n"},
		{`(b*)*+\g{-1}c`, "abbc\n", "bbc\n"},
		{`(?=a)*ab`, "ab\n", "ab\n"},
		// A count after \Q...\E is its last character's.
		{`\Qa.\E{2}`, "a.a. a..\n", "a..\n"},
		{`\p{Script=Han}+|\p{sc=Greek}`, "中文aβ\n", "中文\nβ\n"},
	} {
		stdout, stderr, err := runAppletWithInput(t, test.input, "grep", "-oP", test.pattern)
		if err != nil || stdout != test.want {
			t.Errorf("%s: %q, %q, %v; want %q", test.pattern, stdout, stderr, err, test.want)
		}
	}
	for pattern, says := range map[string]string{
		`(?R)`: "(?R", `(*SKIP)a`: "verb", `(?<=a+)b`: "not fixed length", `(?(1)a|b)`: "(?(", `\X`: `\X`, `(?<n>a)\k<m>`: "non-existent", `(?=a`: "missing closing",
		`a)|(b`: "unmatched closing", `x{65536}`: "too big", `a\x`: "digits missing", `(?<n>a)(?<n>b)`: "same name", `(?<1n>a)`: "name",
		`^*a`: "repeatable", `\b+a`: "repeatable", `a|{2}`: "repeatable", `(?i){2}`: "repeatable", `a{2}{3}`: "repeatable", `\K{2}a`: "repeatable",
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
