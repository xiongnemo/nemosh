package applets

import (
	"context"
	"io"
	"strings"
	"testing"
)

// What is not UTF-8 goes through fold as it came: 中文 in GBK is four bytes, and each was made U+FFFD.
func TestFold_leavesBytesItCannotRead(t *testing.T) {
	const gbk = "\xd6\xd0\xce\xc4 A\n"
	applet, _ := DefaultRegistry.Lookup("fold")
	for _, test := range []struct {
		args       []string
		text, want string
	}{
		{nil, gbk, gbk},
		{[]string{"-w", "3"}, gbk, "\xd6\xd0\xce\n\xc4 A\n"},
		{[]string{"-s", "-w", "5"}, gbk, "\xd6\xd0\xce\xc4 \nA\n"},
		{[]string{"-w", "2"}, "日本語", "日本\n語"},
		{[]string{"-b", "-w", "3"}, "日本", "日\n本"},
		{[]string{"-s", "-w", "4"}, "a b cdefgh\n", "a b \ncdef\ngh\n"},
		{[]string{"-w", "4"}, "a\tb\n", "a\n\t\nb\n"},
		{[]string{"-w", "4"}, "", ""},
	} {
		var out strings.Builder
		if err := applet.Run(context.Background(), test.args, strings.NewReader(test.text), &out, io.Discard); err != nil || out.String() != test.want {
			t.Errorf("fold %q of %q = %q, %v, want %q", test.args, test.text, out.String(), err, test.want)
		}
	}
}
