package main

import (
	"strings"
	"testing"
)

// The keys of vi mode busybox has not are readline's. Each line is what bash 5.2's `set -o vi` made
// of the same keys on a terminal in Debian, <E> standing for Escape, where nothing is said of it.
func TestLineEditor_viReadlinesKeys(t *testing.T) {
	for _, test := range []struct{ keys, want string }{{"one two three<E>02dwx", "hree"},
		{"one two three<E>0d2wx", "hree"},
		{"one two three four five<E>02d2wx", "ive"},
		{"one two three<E>03lx", "onetwo three"},
		{"abcdef<E>03x", "def"},
		{"abcdef<E>2X", "abcf"},
		{"one two three<E>02cwX<E>", "X three"},
		{"a b c d<E>3bx", " b c d"},
		{"one two<E>0dwu", "one two"},
		{"one two<E>0dwdwuu", "one two"},
		{"one two three<E>0dwU", "one two three"},
		{"one two three four<E>0dw.", "three four"},
		{"one two three four five six<E>02dw.", "five six"},
		{"one two three four five six<E>0dw2.", "four five six"},
		{"abc<E>0iX<E>.", "XXabc"},
		{"abc<E>0iXY<E>l.", "XYXYabc"},
		{"one two three<E>0cwZ<E>w.", "Z Z three"},
		{"abc<E>0AX<E>.", "abcXX"},
		{"abcabcabc<E>0fcx", "ababcabc"},
		{"abcabcabc<E>02fcx", "abcababc"},
		{"abcabcabc<E>0tcx", "acabcabc"},
		{"abcabcabc<E>Fbx", "abcabcac"},
		{"abcabcabc<E>Tbx", "abcabcab"},
		{"abcabcabc<E>0fc;x", "abcababc"},
		{"abcabcabc<E>0fc;,x", "ababcabc"},
		{"abcabcabc<E>0tc;x", "acabcabc"},
		{"abcabcabc<E>0dfc", "abcabc"},
		{"abcabcabc<E>0dtc", "cabcabc"},
		{"abcabcabc<E>0d2fc", "abc"},
		{"abcabcabc<E>dFb", "abcabcac"},
		{"abcabcabc<E>dTb", "abcabcabc"},
		{"abcabcabc<E>0dfc.", "abc"},
		{"abcabcabc<E>0dfcd;", "abc"},
		{"  abc<E>^x", "  bc"},
		{"abcdef<E>3|x", "abdef"},
		{"f(a,b) c<E>0%x", "f(a,b c"},
		{"aBc<E>0~", "ABc"},
		{"aBcDef<E>03~x", "AbCef"},
		{"abc<E>0sX<E>", "Xbc"},
		{"abcdef<E>02sX<E>", "Xcdef"},
		{"abc def<E>SX<E>", "X"},
		{"abc def<E>0yw$p", "abc defabc "},
		{"abc def<E>0yy$p", "abc defabc def"},
		{"abc def<E>0wY0P", "defabc def"},
		{"abcd<E>03rX", "XXXd"},
		{"abcd<E>rXhh.", "aXcX"},
		{"abc<E>0x3p", "baaac"},
		{"abc def<E>0ye$p", "abc defabc"},
		{"one two<E>yb0P", "twone two"},
		{"abcdef<E>d3h", "abf"},
		{"abcdef<E>0d3l", "def"},
		{"abcdef<E>d0", "f"},
		{"  abcdef<E>d^", "  f"},
		{"abc<E>03ixy<E>", "xyabc"},
		{"abc<E>02aX<E>", "aXbc"},
		{"one two<E>0cwab<E>u", "one two"},
		{"one two<E>0iab cd<E>u", "one two"},
		{"abcde<E>0x.p", "cbde"},
		{"abc<E>0dxx", "bc"},
		{"a.b c d<E>0dWx", " d"},
		{"one two three<E>0wdbx", "wo three"},
		{"abc<E>02iab<E>.", "aabbabc"},
		{"abc<E>uiZ<E>", "abZc"},
		{"abc def<E>0dwUx", "bc def"},
		{"one two three<E>0dwdwU", "one two three"},
		{"one two three<E>0iX<E>U", "one two three"},
		{"abcd<E>hxxu", "abd"},
		{"abcabcabc<E>02tcx", "abcacabc"},
		{"abc def ghi<E>0dw0dwu", "def ghi"},
		{"abc def ghi<E>0wcwXY<E>uu", "abc def ghi"},
		{"abc def ghi<E>0dwP", "abc def ghi"},
		{"abc<E>0dw.u", "abc"},
		{"ab cd<E>0yw$pp", "ab cdab ab "},
		{"abc def<E>02~w.", "ABc DEf"},
		// vim's, where bash's readline has another.
		{"f(a,b)<E>d%", "f"},
	} {
		if got := viLine(t, strings.ReplaceAll(test.keys, "<E>", "\x1b")+"\r"); got != test.want {
			t.Errorf("%s: got %q, want %q", test.keys, got, test.want)
		}
	}
}

// / looks back through the history as Ctrl-R does, and n and N go on to the next line that holds it.
func TestLineEditor_viSearchesTheHistory(t *testing.T) {
	history := []string{"make one", "ls", "make two", "pwd", "make three"}
	for _, test := range []struct{ keys, want string }{
		{"<E>/make\r\r", "make three"},
		{"<E>/make\rn\r", "make two"},
		{"<E>/make\rnn\r", "make one"},
		{"<E>/make\rnnn\r", "make one"},
		{"<E>/make\rnnN\r", "make two"},
		{"<E>/make\rNx\r", "make three"},
		{"<E>/ma\rnx\r", "ake two"},
		{"<E>2kx\r", "wd"},
		{"<E>3k2jx\r", "ake three"},
	} {
		if got := viLine(t, strings.ReplaceAll(test.keys, "<E>", "\x1b"), history...); got != test.want {
			t.Errorf("%q: got %q, want %q", test.keys, got, test.want)
		}
	}
}
