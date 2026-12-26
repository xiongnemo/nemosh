package applets

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

// Macros, :g, blocks, mappings, text objects and the rest of what vim has and busybox has not. What each case leaves is what
// vim 9.2 left (`vim -u NONE -N -s KEYS`), a | for a line's end, with the cursor's line and column from 0.
func TestVi_leavesWhatVimLeaves(t *testing.T) {
	for _, test := range []struct {
		text, keys, want string
		row, col         int
	}{
		// macros, :g and the commands that move lines
		{"one two\nthree four\nfive six\nseven\n", "qaxjq@a", "ne two|hree four|five six|seven", 2, 0},
		{"one two\nthree four\nfive six\nseven\n", "qaxjq2@a", "ne two|hree four|ive six|seven", 3, 0},
		{"one two\nthree four\nfive six\nseven\n", "qadwjq99@a", "two|four|six", 3, 0},
		{"a\nb\nc\nd\n", "qaA,\x1bjq@a@@", "a,|b,|c,|d", 3, 0},
		{"a\nb\nc\n", "qaA;\x1bjq5@aix", "a;|b;|cx;", 2, 1},
		{"ab ab ab\n", "qafbxq@a@a@a", "a a a", 0, 4},
		{"1\n2\n", "qaqqAyyp\x1bq", "1|1|2", 1, 0},
		{"a b c\n", "\"ayyqAxq\"ap", " b c|a b cx", 1, 0},
		{"one\ntwo\n", "qaqO@a\x1bjddqaxq@a", "@a|o", 1, 0},
		{"foo bar\n", "qa0fbiX\x1bq@a", "foo XXbar", 0, 5},
		{"a\nb\n", "oq\x1bqaxq", "a||b", 1, 0},
		{"abc\n", "qalq@a@a@a@aix", "abxc", 0, 2},
		{"abc\nabc\n", ":s/b/X/\rj@:", "aXc|aXc", 1, 0},
		{"a\nb\nc\nd\n", ":d\r@:", "c|d", 0, 0},
		{"abc abc\n", "qa/b\rxq@a", "ac ac", 0, 4},
		{"a\nb\nc\n", "qa:s/$/!/\rjq2@a", "a!|b!|c!", 2, 0},
		{"a1\nb\na2\nc\na3\n", ":g/a/d\r", "b|c", 1, 0},
		{"a1\nb\na2\nc\na3\n", ":v/a/d\r", "a1|a2|a3", 2, 0},
		{"a1\nb\na2\nc\na3\n", ":g!/a/d\r", "a1|a2|a3", 2, 0},
		{"a1\nb\na2\nc\na3\n", ":g/a/s/a/XX/\r", "XX1|b|XX2|c|XX3", 4, 0},
		{"a1\nb\na2\nc\na3\n", ":g/a/m0\r", "a3|a2|a1|b|c", 0, 0},
		{"a1\nb\na2\nc\na3\n", ":g/a/m$\r", "b|c|a1|a2|a3", 4, 0},
		{"1\n2\n3\n4\n5\n", ":g/^/m0\r", "5|4|3|2|1", 0, 0},
		{"a1\nb\na2\nc\na3\n", ":g/a/t.\r", "a1|a1|b|a2|a2|c|a3|a3", 7, 0},
		{"a1\nb\na2\nc\na3\n", ":g/a/j\r", "a1 b|a2 c|a3", 2, 0},
		{"a1\nb\na2\nc\na3\n", ":g/a/normal Ax\r", "a1x|b|a2x|c|a3x", 4, 2},
		{"a1\nb\na2\nc\na3\n", ":g/a/normal dd\r", "b|c", 1, 0},
		{"a1\nb\na2\nc\na3\n", ":2,4g/a/d\r", "a1|b|c|a3", 2, 0},
		{"a1\nb\na2\nc\na3\n", ":g/z/d\rix", "xa1|b|a2|c|a3", 0, 0},
		{"a1\nb\na2\nc\na3\n", ":g/a/d|d\r", "", 0, 0},
		{"a1\nb\na2\nc\na3\n", ":g/a/s/$/ q/|s/a/b/\r", "b1 q|b|b2 q|c|b3 q", 4, 0},
		{"a1\nb\na2\nc\na3\n", ":g/b/,/c/d\r", "a1|a3", 1, 0},
		{"a1\nb\na2\nc\na3\n", ":g/b/.,+1d\r", "a1|c|a3", 1, 0},
		{"a1\nb\na2\nc\na3\n", "/a\r:g//d\r", "b|c", 1, 0},
		{"a1\nb\na2\nc\na3\n", ":g#a#normal! x\r", "1|b|2|c|3", 4, 0},
		{"a1\nb\na2\nc\na3\n", ":g/a/+1d\r", "a1|a2|a3", 2, 0},
		{"a1\nb\na2\nc\na3\n", ":g/a/>\r", "\ta1|b|\ta2|c|\ta3", 4, 1},
		{"\n\na\n\nb\n", ":g/^$/d\r", "a|b", 1, 0},
		{"  x y\n z\n", ":g/z/s/z/Q/\r", "  x y| Q", 1, 1},
		{"1\n2\n3\n4\n5\n", ":m3\r", "2|3|1|4|5", 2, 0},
		{"1\n2\n3\n4\n5\n", ":2,3m0\r", "2|3|1|4|5", 1, 0},
		{"1\n2\n3\n4\n5\n", ":2,3m$\r", "1|4|5|2|3", 4, 0},
		{"1\n2\n3\n4\n5\n", ":2,3m3\r", "1|2|3|4|5", 2, 0},
		{"1\n2\n3\n4\n5\n", ":2,3m1\r", "1|2|3|4|5", 2, 0},
		{"1\n2\n3\n4\n5\n", ":2,3m2\rix", "x1|2|3|4|5", 0, 0},
		{"1\n2\n3\n4\n5\n", ":4,5m1\r", "1|4|5|2|3", 2, 0},
		{"1\n2\n3\n4\n5\n", ":m.+1\r", "2|1|3|4|5", 1, 0},
		{"1\n2\n3\n4\n5\n", "jj:m-2\r", "1|3|2|4|5", 1, 0},
		{"1\n2\n3\n4\n5\n", ":2,3t.\r", "1|2|3|2|3|4|5", 2, 0},
		{"1\n2\n3\n4\n5\n", ":t$\r", "1|2|3|4|5|1", 5, 0},
		{"1\n2\n3\n4\n5\n", ":2,3co0\r", "2|3|1|2|3|4|5", 1, 0},
		{"1\n2\n3\n4\n5\n", ":j\r", "1 2|3|4|5", 0, 0},
		{"1\n2\n3\n4\n5\n", ":2,4j\r", "1|2 3 4|5", 1, 0},
		{"1\n2\n3\n4\n5\n", ":j3\r", "1 2 3|4|5", 0, 0},
		{"1\n2\n3\n4\n5\n", ":$j\rix", "1|2|3|4|x5", 4, 0},
		{"1\n2\n3\n", ":>\r", "\t1|2|3", 0, 1},
		{"1\n2\n3\n", ":1,2>>\r", "\t\t1|\t\t2|3", 1, 2},
		{"\t\ta\n\tb\n", ":1,2<\r", "\ta|b", 1, 0},
		{"1\n2\n3\n", ":normal ddp\r", "2|1|3", 1, 0},
		{"1\n2\n3\n", ":%norm Ax\r", "1x|2x|3x", 2, 1},
		{"1\n2\n3\n", ":normal A x\r", "1 x|2|3", 0, 2},
		{"1\n2\n3\n", ":2normal ihi\r", "1|hi2|3", 1, 1},
		{"1\n2\n3\n", ":normal ihi\rx", "h1|2|3", 0, 1},
		{"a|b\nc\n", ":s/a|b/x/|s/x/y/\r", "y|c", 0, 0},
		{"a\nb\nc\n", ":2|d\r", "a|c", 1, 0},
		{"a\nb\nc\n", ":s/a/x/ | 2d | $\r", "x|c", 1, 0},
		{"a\nb\n", ":s/zz/x/|d\rix", "xa|b", 0, 0},
		// blocks, and visual mode's p u U I A
		{"seven\n", "dw", "", 0, 0},
		{"seven\n", "wdw", "seve", 0, 3},
		{"a seven\n", "wdw", "a ", 0, 1},
		{"seven\nx\n", "dw", "|x", 0, 0},
		{"seven", "dw", "", 0, 0},
		{"one two\nthree four\nfive six\nseven\n", "jjjdw", "one two|three four|five six", 3, 0},
		{"seven\n", "2dw", "", 0, 0},
		{"seven\n", "99dw", "", 0, 0},
		{"seven\n", "yw$p", "sevenseven", 0, 9},
		{"seven\n", "cwx\x1b", "x", 0, 0},
		{"ab cd\n", "wdw", "ab ", 0, 2},
		{"a\n", "dw", "", 0, 0},
		{"x\nx\nx\nx\n", "qqqqqAz\x1bj@qq@q", "xz|xz|xz|xz", 3, 1},
		{"a b c\n", "\"ayyqAxq\"ap", " b c|a b cx", 1, 0},
		{"abcd\nefgh\nijkl\n", "l\x16jd", "acd|egh|ijkl", 0, 1},
		{"abcd\nefgh\nijkl\n", "l\x16jld", "ad|eh|ijkl", 0, 1},
		{"abcd\nefgh\nijkl\n", "l\x16jlx", "ad|eh|ijkl", 0, 1},
		{"abcd\nefgh\nijkl\n", "l\x16jjIX\x1b", "aXbcd|eXfgh|iXjkl", 0, 1},
		{"abcd\nefgh\nijkl\n", "l\x16jjAX\x1b", "abXcd|efXgh|ijXkl", 0, 1},
		{"abcd\nefgh\nijkl\n", "l\x16jjlcXY\x1b", "aXYd|eXYh|iXYl", 0, 2},
		{"abcd\nefgh\nijkl\n", "l\x16jjsZ\x1b", "aZcd|eZgh|iZkl", 0, 1},
		{"abcd\nefgh\nijkl\n", "l\x16jjr*", "a*cd|e*gh|i*kl", 0, 1},
		{"abcd\nefgh\nijkl\n", "l\x16jl~", "aBCd|eFGh|ijkl", 0, 1},
		{"ABcd\nEFgh\nijkl\n", "l\x16jlU", "ABCd|EFGh|ijkl", 0, 1},
		{"ABcd\nEFgh\nijkl\n", "l\x16jlu", "Abcd|Efgh|ijkl", 0, 1},
		{"abcd\nefgh\nijkl\n", "l\x16jD", "a|e|ijkl", 0, 0},
		{"abcd\nefgh\nijkl\n", "l\x16jCX\x1b", "aX|eX|ijkl", 0, 1},
		{"abcd\ne\nijkl\n", "ll\x16jjIX\x1b", "abXcd|e|ijXkl", 0, 2},
		{"abcd\ne\nijkl\n", "ll\x16jjAX\x1b", "abcXd|e  X|ijkXl", 0, 2},
		{"abcd\nef\nijkl\n", "ll\x16jjcX\x1b", "abXd|efX|ijXl", 0, 2},
		{"abcd\nef\nijkl\n", "ll\x16jjd", "abd|ef|ijl", 0, 2},
		{"abcd\ne\nijklmn\n", "l\x16jj$AX\x1b", "abcdX|eX|ijklmnX", 0, 1},
		{"abcd\ne\nijklmn\n", "l\x16jj$d", "a|e|i", 0, 0},
		{"abcd\ne\nijklmn\n", "l\x16jj$y$p", "abcdbcd|e   |ijkljklmnmn", 0, 4},
		{"abcd\nefgh\nijkl\n", "l\x16jy$p", "abcdb|efghf|ijkl", 0, 4},
		{"abcd\nefgh\nijkl\n", "l\x16jyP", "abbcd|effgh|ijkl", 0, 1},
		{"abcd\nefgh\nijkl\n", "l\x16jly3p", "abbcbcbccd|effgfgfggh|ijkl", 0, 2},
		{"abcd\nefgh\nijkl\n", "l\x16jlyGp", "abcd|efgh|ibcjkl| fg", 2, 1},
		{"abcd\nefgh\nijkl\n", "l\x16jlyG$p", "abcd|efgh|ijklbc|    fg", 2, 4},
		{"abcd\nefgh\nijkl\n", "l\x16jlyG$P", "abcd|efgh|ijkbcl|   fg", 2, 3},
		{"ab\n\ncd\n", "\x16jjAX\x1b", "aXb| X|cXd", 0, 0},
		{"ab\n\ncd\n", "\x16jjIX\x1b", "Xab|X|Xcd", 0, 0},
		{"ab\n\ncd\n", "l\x16jjIX\x1b", "aXb||cXd", 0, 1},
		{"abcd\nefgh\nijkl\n", "ll\x16jhOd", "ad|eh|ijkl", 0, 1},
		{"abcd\nefgh\nijkl\n", "ll\x16jhod", "ad|eh|ijkl", 0, 1},
		{"abcd\nefgh\nijkl\n", "ll\x16jhoIX\x1b", "aXbcd|eXfgh|ijkl", 0, 1},
		{"abcd\nefgh\nijkl\n", "l\x16jJ", "abcd efgh|ijkl", 0, 4},
		{"abcd\nefgh\nijkl\n", "l\x16jX", "acd|egh|ijkl", 0, 1},
		{"abcd\nefgh\nijkl\n", "l\x16jS#\x1b", "#|ijkl", 0, 0},
		{"abcd\nefgh\nijkl\n", "l\x16jRz\x1b", "z|ijkl", 0, 0},
		{"abcd\nefgh\nijkl\n", "l\x16jjI\x1b", "abcd|efgh|ijkl", 0, 0},
		{"abcd\nefgh\nijkl\n", "l\x16jjIa\rb\x1b", "aa|bbcd|efgh|ijkl", 1, 0},
		{"abcd\nefgh\nijkl\n", "l\x11jd", "acd|egh|ijkl", 0, 1},
		{"abcd\nefgh\nijkl\n", "l\x16jvd", "agh|ijkl", 0, 1},
		{"abcd\nefgh\nijkl\n", "l\x16jVd", "ijkl", 0, 0},
		{"abcd\nefgh\nijkl\n", "lvj\x16d", "acd|egh|ijkl", 0, 1},
		{"abcd\nefgh\nijkl\n", "l\x16j\x1bgvd", "acd|egh|ijkl", 0, 1},
		{"abcd\nefgh\nijkl\n", "lvl\x1bjgvd", "ad|efgh|ijkl", 0, 1},
		{"abcd\nefgh\nijkl\n", "Vj\x1bGgvd", "ijkl", 0, 0},
		{"a\tbc\nd\tef\n", "ll\x16jd", "a\tc|d\tf", 0, 2},
		{"中文字\nabcdef\n", "l\x16jd", "中字|abef", 0, 1},
		{"abcdef\nabcdef\nabcdef\n", "l\x16jljA--\x1b", "abc--def|abc--def|abc--def", 0, 1},
		{"abc\nabc\nabc\n", "\x16GI# \x1b", "# abc|# abc|# abc", 0, 0},
		{"one two three\n", "yewvep", "one one three", 0, 6},
		{"one two three\n", "yew$vp", "one two threone", 0, 14},
		{"one two three\n", "yewveP", "one one three", 0, 6},
		{"one two three\n", "yewvepvbp", "one two three", 0, 6},
		{"one\ntwo\nthree\n", "yyjVp", "one|one|three", 1, 0},
		{"one\ntwo\nthree\n", "yyGVp", "one|two|one", 2, 0},
		{"one\ntwo\nthree\n", "yyjVjp", "one|one", 1, 0},
		{"one\ntwo\nthree\n", "yeVjp", "one|three", 0, 0},
		{"one\ntwo\nthree\n", "yejVp", "one|one|three", 1, 0},
		{"one\ntwo\nthree\n", "yeGVp", "one|two|one", 2, 0},
		{"one two\nthree\n", "yyjlvp", "one two|t|one two|ree", 2, 0},
		{"one two\nthree\n", "yyvep", "|one two| two|three", 1, 0},
		{"one\n", "yyVp", "one", 0, 0},
		{"one\n", "yeVp", "one", 0, 0},
		{"one\n", "yeVp3p", "one|one|one|one", 1, 0},
		{"one two\n", "yewv2p", "one oneonewo", 0, 9},
		{"abcd\nefgh\n", "yl\x16jp", "abcd|afgh", 0, 0},
		{"abcd\nefgh\n", "ylll\x16jlp", "aba|efa", 0, 2},
		{"abcd\n", "vlU", "ABcd", 0, 0},
		{"ABcd\n", "vlu", "abcd", 0, 0},
		{"ABcd\nEFgh\n", "VjU", "ABCD|EFGH", 0, 0},
		{"abcd efg\n", "wvhU", "abcd Efg", 0, 4},
		{"abc\n", "vlIx\x1b", "xabc", 0, 0},
		{"abc\n", "vlAx\x1babcd\nef\nijkl\n\tll\x16jjIX\x1b", "abxbcd|ef|ijkl|\tlljjIXc", 3, 6},
		{"abcd\nefgh\nijkl\n", "l\x16jjI--\x1b", "a--bcd|e--fgh|i--jkl", 0, 1},
		{"abcd\nefgh\nijkl\n", "l\x16jjcX\rY\x1b", "aX|Ycd|egh|ikl", 1, 0},
		{"abcd\nefgh\nijkl\n", "l\x16jjIX\x1bjx", "aXbcd|efgh|iXjkl", 1, 1},
		{"abcd\nefgh\n", "VIx\x1b", "xabcd|efgh", 0, 0},
		{"abcd\nefgh\n", "lVjAx\x1b", "abcd|efxgh", 1, 2},
		{"abcd\nefgh\n", "lvjAx\x1b", "abcd|efxgh", 1, 2},
		{"abcd\nefgh\n", "lvjIx\x1b", "xabcd|efgh", 0, 0},
		{"abcd\nefgh\nijkl\n", "yyl\x16jp", "acd|egh|abcd|ijkl", 2, 0},
		{"abcd\nefgh\nijkl\n", "l\x16jylvp", "abbd|effgh|ijkl", 0, 2},
		{"abcd\nefgh\nijkl\n", "l\x16jyVp", "b|f|efgh|ijkl", 0, 0},
		{"abcd\nefgh\nijkl\n", "yll\x16jj$p", "aa|ea|ia", 0, 1},
		{"abc\nabc\n", "l\x16jyuP", "abbc|abbc", 0, 1},
		{"abcdef\nabcdef\n", "l\x16jlyj$p", "abcdef|abcdefbc|      bc", 1, 6},
		{"\n\n", "\x16jIx\x1b", "x|x", 0, 0},
		{"a\nbb\nccc\n", "$\x16jj$A!\x1b", "a!|bb!|ccc!", 0, 0},
		// mappings, abbreviations, & and mixtures
		{"abc\ndef\n", ":map X x\rX", "bc|def", 0, 0},
		{"abc\ndef\n", ":nmap <Space> x\r 2 ", "|def", 0, 0},
		{"abc\ndef\n", ":map Q :s/a/ZZ/<CR>\rQ", "ZZbc|def", 0, 0},
		{"abc\ndef\n", ":imap jj <Esc>\rAxjj0x", "bcx|def", 0, 0},
		{"abc\ndef\n", ":imap jj <Esc>\rAjxjjx", "abcj|def", 0, 3},
		{"abc\ndef\n", ":map a b|map b x\ra", "bc|def", 0, 0},
		{"abc\ndef\n", ":noremap x l|noremap l x\rlx", "bc|def", 0, 1},
		{"abc\ndef\n", ":map j jx\rj", "abc|ef", 1, 0},
		{"abc\ndef\n", ":nnoremap ; :\r;s/b/Q/\r", "aQc|def", 0, 0},
		{"abc\ndef\n", ":map gz dd\rgz", "def", 0, 0},
		{"abc\ndef\n", ":map gz dd\rjgg0x", "bc|def", 0, 0},
		{"abc\ndef\n", ":map g dd\r:map gz x\rgz", "bc|def", 0, 0},
		{"abc\ndef\n", ":map <C-a> x\r\x01", "bc|def", 0, 0},
		{"abc\ndef\n", ":map X x\r:unmap X\rXx", "bc|def", 0, 0},
		{"abc\ndef\n", ":vmap q d\rvlq", "c|def", 0, 0},
		{"abc\ndef\n", ":vnoremap < <gv\rVj<\x1bx", "abc|ef", 1, 0},
		{"abc\ndef\n", ":omap w $\rldw", "a|def", 0, 0},
		{"abc\ndef\n", ":map x <Nop>\rxxl:s/b/Q/\r", "aQc|def", 0, 0},
		{"abc\ndef\n", ":map X ix<lt>y><Esc>\rX", "x<y>abc|def", 0, 3},
		{"abc\ndef\n", ":map X ia<Bar>b<Esc>\rX", "a|babc|def", 0, 2},
		{"abc\ndef\n", ":map X ia\\|b<Esc>\rX", "a|babc|def", 0, 2},
		{"abc\ndef\n", ":map X rX\rfcX", "abX|def", 0, 2},
		{"abc\ndef\n", ":map c X\rfcx", "ab|def", 0, 1},
		{"abc\ndef\n", ":map X 2x\r2X", "|def", 0, 0},
		{"abc abc\ndef\n", ":map X wx\r\"ayyX\"ap", "abc bc|abc abc|def", 1, 0},
		{"abc\ndef\n", ":map X :s/a/1/\x16\r\rX", "1bc|def", 0, 0},
		{"abc\ndef\n", ":map! Z zz\riZ\x1b", "zzabc|def", 0, 1},
		{"abc\ndef\n", ":imap <Up> UP\ria\x1bx", "abc|def", 0, 0},
		{"abc\ndef\n", ":map X dd|p\rX", "def", 0, 0},
		{"a\nb\nc\nd\n", ":map X ddj\rqaXq@a", "b|d", 1, 0},
		{"abc\ndef\n", ":map X fzx\rXx", "bc|def", 0, 0},
		{"\n", ":ab teh the\riteh cat teh\x1b", "the cat the", 0, 10},
		{"\n", ":ab teh the\ritehe teh.\x1b", "tehe the.", 0, 8},
		{"\n", ":iab hw Hello World\rihw\rhw,\x1b", "Hello World|Hello World,", 1, 11},
		{"x\n", ":ab teh the\r:una teh\rAteh \x1b", "xteh ", 0, 4},
		{"xteh\n", ":ab teh the\rA \x1b", "xteh ", 0, 4},
		{"x\n", ":ab teh the\rAteh \x1b", "xthe ", 0, 4},
		{"x \n", ":ab b1 a b\rAb1 b1\x1bA!\x1b", "x a b a b!", 0, 9},
		{"abcdefgh\n", "qaxq3@a", "efgh", 0, 0},
		{"abcdefgh\n", "xqalq@a.", "bcefgh", 0, 2},
		{"a b c d\n", "qadwq@a@a", "d", 0, 0},
		{"\taa\n", "qa0xq@a@aix", "x", 0, 0},
		{"aXbXc\n", "qafXr-q@a@aiz", "a-bz-c", 0, 3},
		{"a\nb\nc\nd\n", ":2\rqadd:1\rq@a", "c|d", 0, 0},
		{"1\n2\n3\n4\n5\n", "qayyPjjq2@a", "1|1|2|2|3|3|4|5", 6, 0},
		{"foo\nfoo\nfoo\n", ":s/foo/bar/\rj:&&\rj@:", "bar|bar|bar", 2, 0},
		{"one\ntwo\nthree\n", "qaA,\x1bjq:2,$normal @a\r", "one,|two,|three,", 2, 5},
		{"one\ntwo\nthree\n", ":%normal! I- \r", "- one|- two|- three", 2, 1},
		{"one\ntwo\nthree\n", ":g/o/normal wx\r", "one|wo|hree", 2, 0},
		{"x1\nx2\nx3\n", ":g/x/t$|s/x/y/\r", "x1|x2|x3|y1|y2|y3", 5, 0},
		{"a b\nc d\n", ":%s/ /\\r/g\r:g/^/m0\r", "d|c|b|a", 0, 0},
		{"foo foo\nfoo foo\n", ":s/foo/bar/g\rj:&\r", "bar bar|bar foo", 1, 0},
		{"foo foo\nfoo foo\n", ":s/foo/bar/g\rj:&&\r", "bar bar|bar bar", 1, 0},
		{"foo foo\nfoo foo\n", ":s/foo/bar/\rj:&g\r", "bar foo|bar bar", 1, 0},
		{"foo foo\nfoo foo\n", ":s/foo/bar/\rj&", "bar foo|bar foo", 1, 0},
		{"foo foo\nfoo foo\n", ":s/foo/bar/\r:%s\r", "bar bar|bar foo", 1, 0},
		{"foo foo\nfoo foo\n", ":s/foo/bar/\r:%&&\r", "bar bar|bar foo", 1, 0},
		{"foo foo\nfoo foo\n", "/oo\r:s//X/g\r", "fX fX|foo foo", 0, 0},
		{"foo\n", ":&\rix", "xfoo", 0, 0},
		// text objects
		{"one two three\n", "wdiw", "one  three", 0, 4},
		{"one two three\n", "wdaw", "one three", 0, 4},
		{"one two three\n", "wwdaw", "one two", 0, 6},
		{"one two three\n", "wciwX\x1b", "one X three", 0, 4},
		{"one two three\n", "wcawX\x1b", "one Xthree", 0, 4},
		{"one two three\n", "wyiwP", "one twotwo three", 0, 6},
		{"one two three\n", "wyiwx", "one wo three", 0, 4},
		{"one two three\n", "d2iw", "two three", 0, 0},
		{"one two three\n", "d3iw", " three", 0, 0},
		{"one two three\n", "d2aw", "three", 0, 0},
		{"one two three\n", "2daw", "three", 0, 0},
		{"one two three\n", "fwdiw", "one  three", 0, 4},
		{"one two three\n", "3ldiw", "onetwo three", 0, 3},
		{"one two three\n", "3ldaw", "one three", 0, 3},
		{"one   two\n", "4lciwX\x1b", "oneXtwo", 0, 3},
		{"foo.bar baz\n", "diw", ".bar baz", 0, 0},
		{"foo.bar baz\n", "fbdaw", "foo.baz", 0, 4},
		{"foo.bar baz\n", "daW", "baz", 0, 0},
		{"foo.bar baz\n", "ciWx\x1b", "x baz", 0, 0},
		{"foo.bar baz\n", "f.diw", "foobar baz", 0, 3},
		{"  foo\n", "wdaw", "  ", 0, 1},
		{"  foo bar\n", "wdaw", "  foo", 0, 4},
		{"  foo bar\n", "wwdaw", "  foo", 0, 4},
		{"one\n", "daw", "", 0, 0},
		{"one\n", "diw", "", 0, 0},
		{"\nx\n", "diwix", "x|x", 0, 0},
		{"\nx\n", "ciwy\x1b", "y|x", 0, 0},
		{"one two\n", "wciwx\x1bbb.", "x x", 0, 0},
		{"one two three\n", "wviwd", "one  three", 0, 4},
		{"one two three\n", "wvawd", "one three", 0, 4},
		{"one two\n", "yewviwp", "one one", 0, 6},
		{"say \"hi there\" ok\n", "fhci\"X\x1b", "say \"X\" ok", 0, 5},
		{"say \"hi there\" ok\n", "fhdi\"", "say \"\" ok", 0, 5},
		{"say \"hi there\" ok\n", "fhda\"", "say ok", 0, 4},
		{"say \"hi there\" ok\n", "ci\"X\x1b", "say \"X\" ok", 0, 5},
		{"say \"hi there\" ok\n", "f\"ci\"X\x1b", "say \"X\" ok", 0, 5},
		{"say \"hi there\" ok\n", "$ci\"X\x1bx", "say \"hi there\" ", 0, 14},
		{"say \"hi there\"\n", "fhda\"", "say", 0, 2},
		{"a \"\" b\n", "ci\"X\x1b", "a \"X\" b", 0, 3},
		{"a \"\" b\n", "di\"x", "a \" b", 0, 3},
		{"a \"b \\\" c\" d\n", "di\"", "a \"\" d", 0, 3},
		{"a \"b\" c \"d\" e\n", "fcdi\"", "a \"b\"\"d\" e", 0, 5},
		{"a \"b\" c \"d\" e\n", "fdci\"X\x1b", "a \"b\" c \"X\" e", 0, 9},
		{"a \"b\" c \"d\" e\n", "10lci\"X\x1b", "a \"b\" c \"X\" e", 0, 9},
		{"it's 'q' x\n", "fqdi'", "it's '' x", 0, 6},
		{"a `b c` d\n", "fcda`", "a d", 0, 2},
		{"say \"hi\" ok\n", "fhvi\"d", "say \"\" ok", 0, 5},
		{"say \"hi\" ok\n", "fhya\"P", "say \"hi\" \"hi\" ok", 0, 8},
		{"f(a, b)\n", "fbdi(", "f()", 0, 2},
		{"f(a, b)\n", "fbda(", "f", 0, 0},
		{"f(a, b)\n", "fbci)X\x1b", "f(X)", 0, 2},
		{"f(a, b)\n", "di(ix", "f(x)", 0, 2},
		{"f(a, b)\n", "ldi(", "f()", 0, 2},
		{"f(a, b)\n", "$di(", "f()", 0, 2},
		{"f(a, b)\n", "fbdib", "f()", 0, 2},
		{"f((a), b)\n", "fadi(", "f((), b)", 0, 3},
		{"f((a), b)\n", "fad2i(", "f()", 0, 2},
		{"f((a), b)\n", "fad2a(", "f", 0, 0},
		{"f()\n", "lci(X\x1b", "f(X)", 0, 2},
		{"f()\n", "ldi(x", "f(", 0, 1},
		{"x[1][2]\n", "f2di[", "x[1][]", 0, 5},
		{"x[1][2]\n", "f2ca]X\x1b", "x[1]X", 0, 4},
		{"a <b c> d\n", "fcdi<", "a <> d", 0, 3},
		{"a <b c> d\n", "fcda>", "a  d", 0, 2},
		{"{\n  a\n  b\n}\n", "jdi{", "{|}", 1, 0},
		{"{\n  a\n  b\n}\n", "jda{", "", 0, 0},
		{"{\n  a\n  b\n}\n", "jdiB", "{|}", 1, 0},
		{"if x {\n  a\n  b\n}\ny\n", "jci{X\x1b", "if x {|X|}|y", 1, 0},
		{"if x {\n  a\n  b\n}\ny\n", "jyi{P", "if x {|  a|  b|  a|  b|}|y", 1, 2},
		{"if x {\n  a\n  b\n}\ny\n", "f{di{", "if x {|}|y", 1, 0},
		{"f(a,\n  b)\n", "jdi(", "f()", 0, 2},
		{"f(a,\n  b)\n", "fadi(", "f()", 0, 2},
		{"f(\n  b)\n", "jdi(", "f(|)", 1, 0},
		{"f(a\n)\n", "fadi(", "f(|)", 0, 1},
		{"f(\n)\n", "ldi(", "f(|)", 1, 0},
		{"{\n}\n", "di{x", "{", 1, 0},
		{"{\n}\n", "ci{X\x1b", "{|X}", 1, 0},
		{"if x {\n  a\n}\n", "jvi{d", "if x {|}", 1, 0},
		{"f(a, b)\n", "fbvi(d", "f()", 0, 2},
		{"f(a, b)\n", "fbva(d", "f", 0, 0},
		{"f(a, b)\n", "fb>i(", "\tf(a, b)", 0, 1},
		{"{\n  a\n  b\n}\n", "j>i{", "{|\t  a|\t  b|}", 1, 3},
		{"a\nb\n\nc\nd\n", "dip", "|c|d", 0, 0},
		{"a\nb\n\nc\nd\n", "dap", "c|d", 0, 0},
		{"a\nb\n\nc\nd\n", "Gdap", "a|b", 1, 0},
		{"a\nb\n\nc\nd\n", "Gdip", "a|b", 2, 0},
		{"a\nb\n\nc\nd\n", "jjdip", "a|b|c|d", 2, 0},
		{"a\nb\n\nc\nd\n", "jjdap", "a|b", 1, 0},
		{"a\nb\n\n\nc\n", "d2ip", "c", 0, 0},
		{"a\nb\n\n\nc\n", "yipGp", "a|b|||c|a|b", 5, 0},
		{"a\nb\n\nc\nd\n", ">ip", "\ta|\tb||c|d", 0, 1},
		{"a\nb\n\nc\nd\n", "vipd", "|c|d", 0, 0},
		{"a\nb\n\nc\nd\n", "cipX\x1b", "X||c|d", 0, 0},
		{"a\n\nb\n\nc\n", "d2ap", "c", 0, 0},
		{"one two three\n", "wciwX\x1bw.", "one X X", 0, 6},
		{"one two three\n", "qaciwX\x1bwq2@a", "X X X", 0, 4},
		{"f(a) f(b)\n", "fadi(fb.", "f() f()", 0, 6},
		{"one two\n", "diz", "one two", 0, 0},
		{"{\n  }\n", "di{x", "{| }", 1, 0},
		{"{\n  }\n", "ci{X\x1b", "{|X  }", 1, 0},
		{"f(a, b) g(c)\n", "di(", "f() g(c)", 0, 2},
		{"x f(a, b) g(c)\n", "ci(X\x1b", "x f(X) g(c)", 0, 4},
		{"x f(a, b) g(c)\n", "wwda(", "x f g(c)", 0, 3},
		{"x (\n)\n", "di(", "x (|)", 1, 0},
		{"f(a\n  )\n", "fadi(", "f(|  )", 0, 1},
		{"f(\n\n)\n", "ldi(", "f(|)", 1, 0},
		{"f(\n\na)\n", "ldi(", "f(|)", 1, 0},
		{"f(a\n\n)\n", "ldi(", "f(|)", 0, 1},
		{"x y\n", "di(ix", "xx y", 0, 0},
		{"f(a, b) g(c)\n", "2di(ix", "xf(a, b) g(c)", 0, 0},
		{"f(a, b)\n", "d2i(ix", "xf(a, b)", 0, 0},
		{"a) b(c\n", "di(ix", "xa) b(c", 0, 0},
		{"{ a\n  b }\n", "di{", "{}", 0, 1},
		{"{ a\n  b }\n", "jyi{P", "{ a|  b  a|  b }", 0, 1},
		{"{\n", "di{ix", "x{", 0, 0},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte(test.text), 0o644); err != nil {
			t.Fatal(err)
		}
		editor, _ := newTestVi(t, dir, "f.txt", false, 80, 24)
		typeVi(editor, test.keys+"\x1b\x1b")
		got := strings.TrimRight(strings.ReplaceAll(viText(editor), "\n", "|"), "|")
		if got != test.want || editor.row != test.row || editor.col != test.col {
			t.Errorf("%q in %q left %q at %d,%d; vim leaves %q at %d,%d", test.keys, test.text, got, editor.row, editor.col, test.want, test.row, test.col)
		}
	}
}

// One typed command is one change to undo, whatever it sets off: a macro with a count, a mapping, a :g and a
// block's insert each go back with one u. vim's undo block.
func TestVi_undoesWhatOneCommandSetOff(t *testing.T) {
	const text = "aa\nbb\ncc\ndd\n"
	for _, keys := range []string{"@a", "3@a", ":g/./d\r", ":g/./s/$/!/\r", "\x16jjIX\x1b", "\x16jjcX\x1b", ":%normal Ax\r", "Q", ":2,3m0\r", ":%s/./&&/g|1d\r", "l\x16jd"} {
		dir := viFixture(t, text)
		editor, _ := newTestVi(t, dir, "f.txt", false, 60, 8)
		typeVi(editor, "qaA!\x1bj0xq:map Q :1d<CR>x\r")
		typeVi(editor, "uugg0")
		if got := viText(editor); got != strings.TrimSuffix(text, "\n") {
			t.Fatalf("recording was undone to %q", got)
		}
		typeVi(editor, keys)
		if viText(editor) == strings.TrimSuffix(text, "\n") {
			t.Errorf("%q changed nothing", keys)
		}
		typeVi(editor, "u")
		if got := viText(editor); got != strings.TrimSuffix(text, "\n") {
			t.Errorf("%q and u left %q", keys, got)
		}
	}
}

// A key that may begin a longer mapping waits a second for the rest, and then is what it is.
func TestVi_waitsForTheRestOfAMapping(t *testing.T) {
	editor, screen := newTestVi(t, viFixture(t, "abcdef\n"), "f.txt", false, 60, 6)
	typeVi(editor, ":map xx $\r:map gz x\rx")
	if got := viText(editor); got != "abcdef" {
		t.Fatalf("x did not wait: %q", got)
	}
	deadline := time.Now().Add(20 * time.Second)
	for viText(editor) == "abcdef" && time.Now().Before(deadline) {
		editor.handle(screen.PollEvent())
	}
	if got := viText(editor); got != "bcdef" {
		t.Errorf("after the wait the buffer is %q", got)
	}
	typeVi(editor, "xx")
	if editor.col != 4 || viText(editor) != "bcdef" {
		t.Errorf("xx went to column %d of %q", editor.col, viText(editor))
	}
	// An old wait's end is nothing to a new one.
	typeVi(editor, "0x")
	editor.handle(tcell.NewEventInterrupt(viMapWait(1)))
	if got := viText(editor); got != "bcdef" {
		t.Errorf("an old wait ended a new one: %q", got)
	}
}

// ^C ends a macro that never would, and one that calls itself ends where a command in it fails.
func TestVi_endsAMacro(t *testing.T) {
	editor, screen := newTestVi(t, viFixture(t, strings.Repeat("ab\n", 50)), "f.txt", false, 60, 6)
	typeVi(editor, "qaqqaxj@aq@a")
	if got := viText(editor); got != strings.TrimSuffix(strings.Repeat("b\n", 50), "\n") || len(editor.queue.keys) != 0 {
		t.Errorf("a macro that calls itself left %.40q and %d keys", got, len(editor.queue.keys))
	}
	typeVi(editor, "gg:map L hl\rqbq")
	editor.registers[1] = viRegister{text: []rune("~@b")}
	typeVi(editor, "Ax\x1b0")
	screen.InjectKey(tcell.KeyCtrlC, 3, tcell.ModCtrl)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for _, key := range "@b" {
			editor.handle(tcell.NewEventKey(tcell.KeyRune, key, tcell.ModNone))
		}
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("^C did not end the macro")
	}
}

func TestVi_saysWhatVimSays(t *testing.T) {
	for _, test := range []struct{ name, keys, want string }{
		{"recording", "qa", "- f.txt 1/3 33% recording @a"},
		{"recorded", "qaq", "- f.txt 1/3 33%"},
		{"an empty register", "@z", "Nothing in register z"},
		{"@@ with none run", "@@", "- f.txt 1/3 33%"},
		{"a block", "\x16", "-- VISUAL BLOCK --"},
		{"^Q too", "\x11", "-- VISUAL BLOCK --"},
		{"a pattern that matches nothing", ":g/zz/d\r", "Pattern not found: zz"},
		{"a pattern in every line", ":v/./d\r", "Pattern found in every line: ."},
		{":g in :g", ":g/./g/./d\r", "Cannot do :global recursive"},
		{":g alone", ":g\r", "Regular expression missing from global"},
		{":g with :s", ":g/o/s/o/0/\r", "2 substitutions on 2 lines"},
		{":g with one line", ":g/thr/p\r", "three"},
		{"into itself", ":1,3m2\r", "Cannot move a range of lines into itself"},
		{"nowhere", ":m\r", "Invalid address"},
		{"past the end", ":m9\r", "Invalid address"},
		{"no mapping", ":map\r", "No mapping found"},
		{"a mapping", ":nnoremap X dd\r:map\r", "n   * X  dd"},
		{"no such mapping", ":unmap X\r", "No such mapping"},
		{"a name that is none", ":map <Foo> x\r", "'<Foo>' names no key"},
		{"a mapping for ever", ":map X Y\r:map Y X\rX", "recursive mapping"},
		{"no abbreviation", ":una x\r", "No such abbreviation"},
		{"an abbreviation", ":ab x yz\r:ab\r", "x  yz"},
		{"> of a block", "\x16j>", "'>' of a block is not implemented"},
		{"& with none", "&", "No previous substitute"},
		{":normal alone", ":normal\r", "Argument required"},
		{"the rest after an error", ":zz|d\r", "'zz' is not implemented"},
		{"a function key", "K", "'K' is not implemented"},
	} {
		t.Run(test.name, func(t *testing.T) {
			editor, screen := newTestVi(t, viFixture(t, "one\ntwo\nthree\n"), "f.txt", false, 60, 8)
			for _, r := range test.keys {
				editor.handle(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
			}
			editor.draw()
			if got := viRow(t, screen, 7); got != test.want {
				t.Errorf("%q said %q, want %q", test.keys, got, test.want)
			}
		})
	}
}

// :g's :p shows every line at once, a key with no character can be mapped, and ~/.exrc's mappings are read.
func TestVi_readsMappingsFromExrc(t *testing.T) {
	dir := viFixture(t, "one\ntwo\nthree\n")
	if err := os.WriteFile(filepath.Join(dir, ".exrc"), []byte("map <F5> :g/o/p<CR>\nmap X :s/o/0/\x16\r\n\" a comment\nab hw hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := WithProcessView(context.Background(), cronView{cwd: dir, env: map[string]string{"HOME": dir}})
	editor := openVi(ctx, []string{"f.txt"}, false)
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Fini)
	screen.SetSize(40, 8)
	editor.screen, editor.width, editor.height = screen, 40, 8
	editor.start(nil, false)
	typeVi(editor, "XA hw \x1b")
	if got := viText(editor); got != "0ne hello \ntwo\nthree" {
		t.Errorf("the buffer is %q", got)
	}
	editor.handle(tcell.NewEventKey(tcell.KeyF5, 0, tcell.ModNone))
	if len(editor.shown) != 2 || editor.shown[0] != "0ne hello " || editor.shown[1] != "two" {
		t.Errorf("F5 showed %q", editor.shown)
	}
}

// A block is drawn as one: the columns between its corners, on each of its lines.
func TestVi_drawsABlock(t *testing.T) {
	editor, screen := newTestVi(t, viFixture(t, "abcd\nef\n\u4e2d\u6587x\n"), "f.txt", false, 60, 8)
	typeVi(editor, "l\x16jj")
	reversed := func(x, y int) bool {
		_, _, style, _ := screen.GetContent(x, y)
		_, _, attributes := style.Decompose()
		return attributes&tcell.AttrReverse != 0
	}

	for y, line := range [][]bool{{true, true, false, false}, {true, true, false, false}, {true, false, false, false}} {
		for x, want := range line {
			if got := reversed(x, y); got != want {
				t.Errorf("column %d of line %d is reversed %v, want %v", x, y, got, want)
			}
		}
	}
}
