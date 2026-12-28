package applets

import (
	"reflect"
	"regexp/syntax"
	"strings"
	"testing"
)

// The regular expressions of grep, sed, awk and the rest are matched by three engines, and a pattern is
// something a script puts together from its data. Each engine is held to another that can say the same:
// the table to Go's regexp it stands in for, the matcher for back-references to Go's wherever Go reads
// the pattern, and -P's to RE2 for where a line matches. What is left is asked to agree with itself.

// fuzzMatches holds compiled to itself over text: whether there is a match, the first and all of them
// are one answer, and every match and group is inside the text, after the match before it.
func fuzzMatches(t *testing.T, compiled *posixRegex, text string, ordered bool) {
	t.Helper()
	first, all := compiled.FindStringSubmatchIndex(text), compiled.FindAllStringSubmatchIndex(text, -1)
	matched := compiled.MatchString(text)
	if compiled.gaveUp() != nil {
		return
	}
	if matched != (first != nil) || matched != (len(all) > 0) || matched != compiled.Match([]byte(text)) {
		t.Fatalf("in %q: matched %v, first %v, all %v", text, matched, first, all)
	}
	if matched && !reflect.DeepEqual(first, all[0]) {
		t.Fatalf("in %q: first %v, all %v", text, first, all)
	}
	last := 0
	for _, match := range all {
		if match[0] < 0 || match[1] < match[0] || match[1] > len(text) || ordered && match[0] < last {
			t.Fatalf("in %q: %v among %v", text, match, all)
		}
		last = match[1]
		for index := 0; index < len(match); index += 2 {
			if from, to := match[index], match[index+1]; (from < 0) != (to < 0) || from > to || to > len(text) {
				t.Fatalf("in %q: group %d is %v", text, index/2, match)
			}
		}
	}
}

func FuzzPosixRegex(f *testing.F) {
	for index, seed := range [][2]string{
		{`a\|ab`, "xab"}, {`\(.\)\1`, "abba"}, {`^\(.*\)\n\1$`, "a\na"}, {`\<the\>`, "the cat, other"}, {`[[:alpha:]_][^]]*`, "a]b"},
		{`(a|ab)(c|bcd)(d*)`, "abcd"}, {`a{2,3}b?`, "aaaab"}, {`x*`, "axxb"}, {`(a*)*b`, "aaab"}, {`[a-c][^é-ü]`, "aéb"},
		{`\w\+\b`, "ab cd"}, {`(^|,)([^,]*)`, "a,,b"}, {`[\]]`, "\\]"}, {`a**`, "aa"}, {`\(^a\)`, "a"}, {`(a|b)*\1`, "abab"},
		{`{1`, "{1"}, {`()`, ""}, {`[z-a]`, "a"}, {`(`, "("}, {`\`, "\\"}, {`a\{1,2\}\{2\}`, "aaaa"}, {`$^`, ""}, {"\xff", "\xff"},
	} {
		f.Add(seed[0], seed[1], uint8(index%2))
		f.Add(seed[0], seed[1], uint8(1|index*16))
	}
	f.Fuzz(func(t *testing.T, pattern, text string, how uint8) {
		if len(pattern) > 48 || len(text) > 64 || fuzzLongNumber.MatchString(pattern) {
			t.Skip()
		}
		bit := func(at int) bool { return how>>at&1 == 1 }
		syntax := rxSyntax{extended: bit(0), braces: bit(1), awk: bit(2), controls: bit(3)}
		options := rxOptions{fold: bit(4), line: bit(5), word: bit(6) && !bit(5), multiline: bit(7)}
		compiled, err := compilePosix(pattern, syntax, options)
		if err != nil {
			return
		}
		fuzzMatches(t, compiled, text, true)
		if compiled.re == nil {
			return
		}
		if compiled.table != nil {
			compiled.table.asked = rxTableAfter
		}
		fuzzMatches(t, compiled, text, true)
		for _, test := range []struct {
			what      string
			got, want any
		}{
			{"MatchString", compiled.MatchString(text), compiled.re.MatchString(text)},
			{"FindStringSubmatchIndex", compiled.FindStringSubmatchIndex(text), compiled.re.FindStringSubmatchIndex(text)},
			{"FindAllStringIndex", compiled.FindAllStringIndex(text, -1), compiled.re.FindAllStringIndex(text, -1)},
			{"split", compiled.split(text), compiled.re.Split(text, -1)},
		} {
			if !reflect.DeepEqual(test.got, test.want) {
				t.Fatalf("the table's %s of %q in %q is %v, and Go's %v", test.what, pattern, text, test.got, test.want)
			}
		}
		// -w and -x wrap the pattern before it is compiled, so the pattern alone is what is asked here.
		if options.line || options.word {
			return
		}
		tree, groups, err := parsePosixRegex(pattern, syntax, 0)
		if err != nil {
			t.Fatalf("%q is read once and not again: %v", pattern, err)
		}
		program, err := compileProgram(tree, groups, options)
		if err != nil {
			return
		}
		got, want := program.find(text, 0), compiled.re.FindStringIndex(text)
		if (got == nil) != (want == nil) || got != nil && !reflect.DeepEqual(got[:2], want) {
			t.Fatalf("the program's match of %q in %q is %v, and Go's %v", pattern, text, got, want)
		}
	})
}

func FuzzPerlRegex(f *testing.F) {
	for index, seed := range [][2]string{
		{`(?<=id=)\d+`, "id=42"}, {`id=\K\d+`, "id=42"}, {`(\w)\1`, "aabb"}, {`^(?!#)`, "# a"}, {`a++b`, "aaab"}, {`(?>a*)b`, "aab"},
		{`(?i)AB|c`, "xab"}, {`a.*?b`, "a1b2b"}, {`\bfoo\b`, "a foo"}, {`(?<n>a)\k<n>`, "aa"}, {`[[:upper:]\d]+`, "A1b"}, {`(?x) a b # c`, "ab"},
		{`a)|(b`, "ab"}, {`(a*)*b`, "aac"}, {`(?s-i:.)`, "a"}, {`\Qa.b\E+`, "a.bb"}, {`x{2,}?`, "xxxx"}, {`(|a)+`, "aa"}, {`\p{Lu}`, "É"}, {`(?<!a)b`, "ab b"},
	} {
		f.Add(seed[0], seed[1], index%3 == 0)
	}
	f.Fuzz(func(t *testing.T, pattern, text string, fold bool) {
		if len(pattern) > 48 || len(text) > 32 || fuzzLongNumber.MatchString(pattern) {
			t.Skip()
		}
		compiled, err := compileGrepPerl([]string{pattern}, rxOptions{fold: fold})
		if err != nil {
			return
		}
		if _, err := syntax.Parse(pattern, syntax.Perl); err != nil && compiled.perl == nil {
			t.Fatalf("%q is taken, and neither reads it: %v", pattern, err)
		}
		// \K may put a match's beginning behind the end of the one before it, from a look behind.
		fuzzMatches(t, compiled, text, !strings.Contains(pattern, `\K`))
		if compiled.re == nil || compiled.perl == nil || !isASCIIText(text) || strings.ContainsAny(text, "\n\v\f\r") {
			return
		}
		// The two take an empty turn of a loop differently, which moves a match's end and never whether
		// there is one or where it begins.
		got, want := compiled.perl.find(text, 0), compiled.re.FindStringIndex(text)
		if compiled.gaveUp() == nil && ((got == nil) != (want == nil) || got != nil && got[0] != want[0]) {
			t.Fatalf("%q in %q, fold %v, is %v, and RE2's %v", pattern, text, fold, got, want)
		}
	})
}
