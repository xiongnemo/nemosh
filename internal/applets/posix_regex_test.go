package applets

import (
	"bytes"
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"
)

// Each answer is busybox-w32's and Debian's, which agree, unless it says otherwise. Every one of
// these was a wrong answer or a refusal: a basic expression was rewritten for RE2, which takes the
// first alternative that matches and has no back-reference, and an extended one given to it as it was.
func TestPosixRegex_matchesAsRegcomp(t *testing.T) {
	basic, extended := rxSyntax{}, rxSyntax{extended: true}
	for _, test := range []struct {
		pattern string
		syntax  rxSyntax
		text    string
		want    string
	}{
		// The leftmost match, and the longest of those.
		{`a|ab`, extended, "ab", "[ab]"},
		{`a\|ab`, basic, "ab", "[ab]"},
		{`(a?)(ab)?`, extended, "ab", "[ab  ab]"},
		{`(foo|foobar)(bar)?`, extended, "foobar", "[foobar foo bar]"},
		// A back-reference.
		{`\(.\)\1`, basic, "abba", "[bb b]"},
		{`(.)(.)\2\1`, extended, "xabba", "[abba a b]"},
		{`^(.+)\1$`, extended, "abab", "[abab ab]"},
		{`^(.+)\1$`, extended, "aba", "[]"},
		{`\b(\w+) \1\b`, extended, "the the cat", "[the the the]"},
		{`(a|ab)(c|bcd)*\1`, extended, "abab", "[abab ab ]"},
		{`^(a)?b\1$`, extended, "aba", "[aba a]"},
		{`^(a)?b\1$`, extended, "b", "[]"},
		{`\(a*\)*\1x`, basic, "abcabc x", "[x ]"},
		{`(["']).*\1`, extended, `x="a'b" 'c'`, `["a'b" "]`},
		// The edges of words, by side.
		{`\<foo\>`, extended, "a foo b", "[foo]"},
		{`\<foo\>`, extended, "food", "[]"},
		{`\<.`, basic, " ab", "[a]"},
		{`.\>`, basic, "ab ", "[b]"},
		{`o\B`, extended, "foo", "[o]"},
		// Counts, and a brace that is none.
		{`^a{,3}b`, extended, "aaab", "[aaab]"},
		{`a\{,2\}b`, basic, "aaab", "[aab]"},
		{`a{2}{2}`, extended, "aaaaa", "[aaaa]"},
		{`a{`, extended, "a{,3}", "[a{]"},
		{`{`, extended, "a{,3}", "[{]"},
		{`a{1`, extended, "a{1", "[a{1]"},
		{`a**b`, extended, "aab", "[aab]"},
		{`a+*b`, extended, "b", "[b]"},
		{`a+?`, extended, "aaa", "[aaa]"},
		// What a basic expression has bare and an extended one escaped.
		{`\+x`, basic, "a+x", "[+x]"},
		{`*x`, basic, "a*x", "[*x]"},
		{`\(*x\)`, basic, "a*x", "[*x *x]"},
		{`^*x`, basic, "*x", "[*x]"},
		{`a^b$c`, basic, "a^b$c", "[a^b$c]"},
		{`\(a$\)`, basic, "xa", "[a a]"},
		{`a$\|q`, basic, "xa", "[a]"},
		{`x\|^foo`, basic, "foo", "[foo]"},
		{`a)`, extended, "a)", "[a)]"},
		// A backslash that is no operator's, and one in a bracket.
		{`\d5`, extended, "5d5", "[d5]"},
		{`\p`, extended, "print", "[p]"},
		{`[\]`, extended, `a\b`, `[\]`},
		{`[a\]b`, extended, `a\b`, `[\b]`},
		{`[\w]`, extended, `aw\`, `[w]`},
		{`[]]`, extended, "a]", "[]]"},
		{`[^]a-z]`, extended, "a].", "[.]"},
		{`[a-]*`, extended, "a-a", "[a-a]"},
		{`[[.a.][=b=]]*`, basic, "abc", "[ab]"},
		{`[[:alpha:]_]*`, extended, "a_b1", "[a_b]"},
		{`中\+`, basic, "a中中", "[中中]"},
		{`[中-丰]`, extended, "a丰", "[丰]"},
		{`a.b`, basic, "a\nb", "[a\nb]"},
		{`()`, extended, "x", "[ ]"},
		{`x(|b)$`, extended, "xb", "[xb b]"},
	} {
		t.Run(test.pattern, func(t *testing.T) {
			compiled, err := compilePosix(test.pattern, test.syntax, rxOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if got := fmt.Sprint(compiled.FindStringSubmatch(test.text)); got != test.want {
				t.Errorf("in %q it found %s, want %s", test.text, got, test.want)
			}
		})
	}
}

// What regcomp refuses, in busybox-w32's words.
func TestPosixRegex_refusesWhatRegcompDoes(t *testing.T) {
	basic, extended := rxSyntax{}, rxSyntax{extended: true}
	for _, test := range []struct {
		pattern string
		syntax  rxSyntax
		reason  string
	}{
		{`a\1`, basic, regexBackReference},
		{`\(a\)\2`, basic, regexBackReference},
		{`(a\1)`, extended, regexBackReference},
		{`*x`, extended, regexPreceding},
		{`(+x)`, extended, regexPreceding},
		{`a|?`, extended, regexPreceding},
		{`^*x`, extended, regexPreceding},
		{`(?i)foo`, extended, regexPreceding},
		{`\{1\}x`, basic, regexPreceding},
		{`(a`, extended, regexParen},
		{`\(a`, basic, regexParen},
		{`a\)`, basic, regexParen},
		{`a\{1`, basic, regexBrace},
		{`a\{x\}`, basic, regexBraceContent},
		{`a{3,1}`, extended, regexBraceContent},
		{`[[:foo:]]`, extended, regexClassName},
		{`[z-a]`, basic, regexRange},
		{`[a`, basic, regexBracket},
		{`a\`, basic, regexBackslash},
	} {
		_, err := compilePosix(test.pattern, test.syntax, rxOptions{})
		want := badRegex{pattern: test.pattern, reason: test.reason}
		if err != want {
			t.Errorf("%s: %v, want %v", test.pattern, err, want)
		}
	}
}

// The matcher for what RE2 cannot say answers what RE2 answers for what it can, on patterns made up
// of every kind of piece: the same place, since the longest match has one.
func TestPosixRegex_theTwoMatchersAgree(t *testing.T) {
	random := rand.New(rand.NewSource(1))
	pieces := []string{"a", "b", ".", "[ab]", "[^a]", "(a|ab)", "(b*)", "(a|)", "a*", "b+", "a?", "(ab|b){1,2}", "\\b", "^", "$", "\\w+", "(a*b)*", " "}
	for range 4000 {
		var pattern, text strings.Builder
		for range 1 + random.Intn(4) {
			pattern.WriteString(pieces[random.Intn(len(pieces))])
		}
		for range random.Intn(8) {
			text.WriteByte("aabb c"[random.Intn(6)])
		}
		tree, groups, err := parsePosixRegex(pattern.String(), rxSyntax{extended: true}, 0)
		if err != nil {
			t.Fatalf("%s: %v", pattern.String(), err)
		}
		linear, err := compilePosixTrees("", []*rxNode{tree}, groups, rxOptions{})
		if err != nil || linear.re == nil {
			t.Fatalf("%s is not for RE2: %v", pattern.String(), err)
		}
		program, err := compileProgram(tree, groups, rxOptions{})
		if err != nil {
			t.Fatal(err)
		}
		var want, got [][]int
		for _, match := range linear.FindAllStringIndex(text.String(), -1) {
			want = append(want, match)
		}
		for _, match := range program.findAll(text.String(), -1) {
			got = append(got, match[:2])
		}
		if !slices.EqualFunc(want, got, slices.Equal) {
			t.Fatalf("%q in %q: %v, and RE2 says %v", pattern.String(), text.String(), got, want)
		}
	}
}

// No state is tried twice, so a pattern with 2^40 ways to go is answered at once.
func TestPosixRegex_aBackReferenceDoesNotBlowUp(t *testing.T) {
	compiled, err := compilePosix(`^(a+)+\1$`, rxSyntax{extended: true}, rxOptions{})
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	if compiled.MatchString(strings.Repeat("a", 40) + "b") {
		t.Error("it matched")
	}
	if took := time.Since(started); took > 5*time.Second {
		t.Errorf("it took %v", took)
	}
}

// Case is folded in a literal, a bracket and a back-reference alike, by either matcher.
func TestPosixRegex_foldsCase(t *testing.T) {
	for _, test := range []struct {
		pattern, text string
		matches       bool
	}{
		{`(a)b\1`, "aBA", true}, {`(A)x\1`, "aXb", false}, {`[a-c]\>`, "xC", true}, {`É`, "é", true}, {`(é)\1`, "éÉ", true},
	} {
		compiled, err := compilePosix(test.pattern, rxSyntax{extended: true}, rxOptions{fold: true})
		if err != nil {
			t.Fatal(err)
		}
		if got := compiled.MatchString(test.text); got != test.matches {
			t.Errorf("%s in %q: %v", test.pattern, test.text, got)
		}
	}
}

// The applets over it, each a line a script would have in it.
func TestPosixRegex_theAppletsUseIt(t *testing.T) {
	for _, test := range []struct {
		args        []string
		input, want string
	}{
		{[]string{"sed", "-E", "s/a|ab/X/"}, "ab\n", "X\n"},
		{[]string{"sed", `s/\</[/g;s/\>/]/g`}, "foo bar\n", "[foo] [bar]\n"},
		{[]string{"sed", `$!N; /^\(.*\)\n\1$/!P; D`}, "a\na\nb\nb\nb\nc\n", "a\nb\nc\n"},
		{[]string{"sed", "N;s/a.b/X/"}, "a\nb\n", "X\n"},
		{[]string{"sed", `s/[\n]/N/`}, "a\\b\n", "a\\b\n"},
		{[]string{"grep", "-oE", "a|ab"}, "ab\n", "ab\n"},
		{[]string{"grep", "-ow", "-e", "foo", "-e", "bar"}, "foo bar foo\n", "foo\nbar\nfoo\n"},
		{[]string{"grep", "-w", `\(foo\) \1`}, "foo foo bar\n", "foo foo bar\n"},
		{[]string{"grep", "-xe", `\(ab\)\1`, "-e", "x"}, "abab\nababx\nx\n", "abab\nx\n"},
		{[]string{"grep", "-cE", `(.)\1`}, "aa\nab\nbb\n", "2\n"},
		{[]string{"expr", "ab", ":", `a\|ab`}, "", "2\n"},
		{[]string{"expr", "a+b", ":", "a+b"}, "", "3\n"},
		{[]string{"expr", "aab", ":", `a\+b`}, "", "3\n"},
		{[]string{"expr", "abab", ":", `\(ab\)\1`}, "", "ab\n"},
		{[]string{"expr", "éab", ":", ".*"}, "", "3\n"},
		{[]string{"expr", "index", "éab", "b"}, "", "3\n"},
		{[]string{"awk", `/\<abc\>/`}, "abcd\nabc\n", "abc\n"},
		{[]string{"awk", `{gsub(/\y/, "|"); print}`}, "ab c\n", "|ab| |c|\n"},
		{[]string{"awk", `{n = split($0, a, /[.]\B/); print n, a[1]}`}, "a.b. c\n", "2 a.b\n"},
		{[]string{"ed", "-s"}, "a\nabab\nxx\n.\n/\\(ab\\)\\1/p\nQ\n", "abab\n"},
	} {
		applet, _ := DefaultRegistry.Lookup(test.args[0])
		var stdout, stderr bytes.Buffer
		err := applet.Run(t.Context(), test.args[1:], strings.NewReader(test.input), &stdout, &stderr)
		if stdout.String() != test.want || err != nil {
			t.Errorf("%q over %q: %q, %q, %v; want %q", test.args, test.input, stdout.String(), stderr.String(), err, test.want)
		}
	}
}
