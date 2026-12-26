package applets_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/xiongnemo/nemosh/internal/applets"
)

// variableView is a view with one variable set, NAME=VALUE.
type variableView struct {
	findTestProcessView
	variable string
}

func (v variableView) LookupEnv(name string) (string, bool) {
	return strings.CutPrefix(v.variable, name+"=")
}

func runWithVariable(t *testing.T, variable, stdin, name string, args ...string) (string, string, error) {
	t.Helper()
	applet, _ := applets.DefaultRegistry.Lookup(name)
	var stdout, stderr bytes.Buffer
	ctx := applets.WithProcessView(context.Background(), variableView{findTestProcessView{cwd: t.TempDir()}, variable})
	err := applet.Run(ctx, args, strings.NewReader(stdin), &stdout, &stderr)
	return stdout.String(), stderr.String(), err
}

// Each answer is GNU bc 1.07.1's and busybox-w32's, which agree. The first five were wrong here:
// print wrote \n as two characters, a fraction had as many digits in any base as in ten, an obase
// above sixteen, read() and the line lengths were not there, and `5 5` was two statements.
func TestBc_printsAsTheReferencesDo(t *testing.T) {
	const long = "20370359763344860862684456884093781610514683936659362506361404493543\\\n81299763336706183397376\n"
	for _, test := range []struct {
		name, variable, program, want string
		fails                         bool
	}{
		{name: "print's escapes", program: `print 1, "\n", "a\tb\\c\qd"` + "\n", want: "1\na\tb\\c\"d"},
		{name: "a string statement has none", program: `"x\ny"` + "\n", want: `x\ny`},
		{name: "fractions in binary", program: "obase=2; 0.5; 0.25; 5.5; 0.1\n", want: ".1000\n.0100000\n101.1000\n.0001\n"},
		{name: "in octal", program: "obase=8; 0.1; 0.125; scale=5; 1/7\n", want: ".06\n.1000\n.111107\n"},
		{name: "in hexadecimal", program: "obase=16; scale=10; 1/3; 0.1; 255.75\n", want: ".555555553\n.1\nFF.C0\n"},
		{name: "a base above sixteen", program: "obase=100; 12345.678; -5; 0; 0.05\n", want: " 01 23 45.67 80\n- 05\n0\n.05\n"},
		{name: "and 256", program: "obase=256; 65535; 3.5; -1000.25\n", want: " 255 255\n 003.128\n- 003 232.064\n"},
		{name: "read", program: "read()+1\n41\n5\n", want: "42\n5\n"},
		{name: "two expressions", program: "5 5\n", fails: true},
		{name: "blocks", program: "i=3; while (i>0) { i--; if (i==1) break }; i\n", want: "3\n2\n1\n"},
		{name: "a line by itself", program: "2^300\n", want: long},
		{name: "no line length", variable: "BC_LINE_LENGTH=0", program: "2^300\n", want: "2037035976334486086268445688409378161051468393665936250636140449354381299763336706183397376\n"},
		{name: "a short one", variable: "BC_LINE_LENGTH=5", program: "2^40\n", want: "109\\\n951\\\n162\\\n777\\\n6\n"},
		{name: "too short a one", variable: "BC_LINE_LENGTH=2", program: "2^300\n", want: long},
	} {
		stdout, stderr, err := runWithVariable(t, test.variable, test.program, "bc")
		if stdout != test.want || (err != nil) != test.fails {
			t.Errorf("%s: %q, %q, %v; want %q", test.name, stdout, stderr, err, test.want)
		}
	}
}

// dc puts one more digit on a line than bc, as both references' dc does.
func TestDc_lineLength(t *testing.T) {
	for variable, want := range map[string]string{
		"":                  "203703597633448608626844568840937816105146839366593625063614044935438\\\n1299763336706183397376\n",
		"DC_LINE_LENGTH=0":  "2037035976334486086268445688409378161051468393665936250636140449354381299763336706183397376\n",
		"DC_LINE_LENGTH=50": "2037035976334486086268445688409378161051468393665\\\n936250636140449354381299763336706183397376\n",
	} {
		stdout, stderr, err := runWithVariable(t, variable, "", "dc", "-e", "2 300 ^ p")
		if stdout != want || err != nil {
			t.Errorf("%s: %q, %q, %v; want %q", variable, stdout, stderr, err, want)
		}
	}
	if stdout, _, err := runWithVariable(t, "", "", "dc", "-e", "20 o 12345 p"); stdout != " 01 10 17 05\n" || err != nil {
		t.Errorf("dc in base 20: %q, %v", stdout, err)
	}
}
