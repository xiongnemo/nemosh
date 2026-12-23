package applets

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// mdcat draws Markdown as Codex's TUI draws it, and these hold the layout: what a block looks
// like, how it is set apart from the next, and where a line breaks. Every case names a width,
// since without one mdcat asks the terminal, and a test has none.

func mdcat(t *testing.T, source string, args ...string) string {
	t.Helper()
	out, stderr, status := runApplet(t, "mdcat", args, source)
	if status != 0 || stderr != "" {
		t.Fatalf("mdcat %v: status %d, stderr %q", args, status, stderr)
	}
	return out
}

func TestMdcatLayout(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ name, source, want string }{
		{"heading and paragraph", "# Title\n\nSome text.\n", "# Title\n\nSome text.\n"},
		{"heading levels keep their marks", "### Three\n", "### Three\n"},
		// A soft break is a space, as GitHub draws it, and the paragraph is wrapped again.
		{"soft break", "one\ntwo\n", "one two\n"},
		{"hard break", "one  \ntwo\n", "one\ntwo\n"},
		// Between two CJK characters a soft break is nothing, where a space would be a gap.
		{"soft break between CJK", "中文\n中文\n", "中文中文\n"},
		{"emphasis drops its marks", "*a* **b** ~~c~~ `d`\n", "a b c d\n"},
		{"bullets", "- one\n- two\n", "• one\n• two\n"},
		// After an item that took more than one line, the next is set apart, as Codex has it.
		{"nested bullets", "- one\n- two\n  - nested\n- three\n", "• one\n• two\n    • nested\n\n• three\n"},
		{"ordered", "3. three\n4. four\n", "3. three\n4. four\n"},
		{"task items", "- [ ] todo\n- [x] done\n", "☐ todo\n☑ done\n"},
		{"list after paragraph", "intro\n\n- a\n", "intro\n\n• a\n"},
		{"paragraph after list", "- a\n\nafter\n", "• a\n\nafter\n"},
		{"quote", "> quoted\n> more\n", "> quoted more\n"},
		{"quote of two paragraphs", "> one\n>\n> two\n", "> one\n>\n> two\n"},
		{"fenced code", "text\n\n```go\nfunc main() {}\n```\n\nafter\n", "text\n\nfunc main() {}\n\nafter\n"},
		{"indented code", "text\n\n    code\n", "text\n\n    code\n"},
		{"rule", "a\n\n---\n\nb\n", "a\n\n———\n\nb\n"},
		{"link", "[docs](https://example.com/docs)\n", "docs (https://example.com/docs)\n"},
		// An autolink is its own label, so it is drawn once.
		{"autolink", "<https://x.org> and www.example.com\n", "https://x.org and www.example.com\n"},
		{"image is its text", "![a cat](cat.png)\n", "a cat\n"},
		{"br is a line break", "one<br>two\n", "one\ntwo\n"},
	} {
		if got := mdcat(t, test.source, "--columns=40"); got != test.want {
			t.Errorf("%s: got\n%q\nwant\n%q", test.name, got, test.want)
		}
	}
}

// GitHub's footnotes and alerts, which Codex does not draw. A reference is its number; the
// definitions come last, in the order they are first referred to, under a rule, each as an item
// whose marker is its number. An alert is a quote that says what it is.
func TestMdcatFootnotesAndAlerts(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ name, source, want string }{
		{"footnotes", "One[^a] two[^b].\n\n[^b]: Bee.\n[^a]: Ay.\n", "One[1] two[2].\n\n———\n\n[1] Ay.\n[2] Bee.\n"},
		{"a long footnote wraps under its text", "x[^1]\n\n[^1]: A footnote long enough to wrap at forty columns.\n",
			"x[1]\n\n———\n\n[1] A footnote long enough to wrap at\n    forty columns.\n"},
		{"a footnote of two paragraphs", "x[^1] y[^2]\n\n[^1]: one\n\n    two\n\n[^2]: three\n", "x[1] y[2]\n\n———\n\n[1] one\n\n    two\n\n[2] three\n"},
		{"a footnote's list", "x[^1]\n\n[^1]: items\n    - a\n", "x[1]\n\n———\n\n[1] items\n    • a\n"},
		{"alert", "> [!NOTE]\n> Remember.\n", "> Note\n> Remember.\n"},
		{"alert of two paragraphs", "> [!WARNING]\n> one\n>\n> two\n", "> Warning\n> one\n>\n> two\n"},
		{"alert after text", "text\n\n> [!TIP]\n> - a\n", "text\n\n> Tip\n> • a\n"},
	} {
		if got := mdcat(t, test.source, "--columns=40"); got != test.want {
			t.Errorf("%s: got\n%q\nwant\n%q", test.name, got, test.want)
		}
	}
	// Ten or more, and the numbers are right-aligned, as an ordered list's are.
	var source, refs strings.Builder
	for n := 1; n <= 10; n++ {
		fmt.Fprintf(&refs, "[^%d]", n)
		fmt.Fprintf(&source, "[^%d]: n%d\n", n, n)
	}
	got := mdcat(t, refs.String()+"\n\n"+source.String(), "--columns=40")
	if !strings.Contains(got, "\n [9] n9\n[10] n10\n") {
		t.Errorf("ten footnotes:\n%s", got)
	}
	blue := "\x1b[0;38;2;137;180;250m"
	if got := mdcat(t, "> [!NOTE]\n> text\n", "-C", "--columns=40"); got != blue+"> \x1b[0;1;38;2;137;180;250mNote\x1b[0m\n"+blue+"> \x1b[0mtext\n" {
		t.Errorf("alert in colour: %q", got)
	}
	if got := mdcat(t, "x[^1]\n\n[^1]: n\n", "-C", "--columns=40"); !strings.HasPrefix(got, "x"+blue+"[1]\x1b[0m\n") {
		t.Errorf("reference in colour: %q", got)
	}
}

func TestMdcatWraps(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		source  string
		columns string
		want    string
	}{
		{"aaa bbb ccc ddd\n", "7", "aaa bbb\nccc ddd\n"},
		// A continuation lines up under the text, not the marker.
		{"- aaa bbb ccc\n", "9", "• aaa bbb\n  ccc\n"},
		{"> aaa bbb ccc\n", "9", "> aaa bbb\n> ccc\n"},
		{"中文中文中文\n", "8", "中文中文\n中文\n"},
		// A word wider than the line is broken; a URL is left whole, wider or not.
		{"abcdefghij\n", "4", "abcd\nefgh\nij\n"},
		{"see https://example.com/a/very/long/path ok\n", "20", "see\nhttps://example.com/a/very/long/path\nok\n"},
		// Code is never wrapped.
		{"```\naaa bbb ccc\n```\n", "5", "aaa bbb ccc\n"},
		// Nor is anything when the width is 0.
		{"aaa bbb ccc ddd\n", "0", "aaa bbb ccc ddd\n"},
	} {
		if got := mdcat(t, test.source, "--columns="+test.columns); got != test.want {
			t.Errorf("%q at %s: got\n%q\nwant\n%q", test.source, test.columns, got, test.want)
		}
	}
}

func spaces(n int) string { return strings.Repeat(" ", n) }

func TestMdcatTables(t *testing.T) {
	t.Parallel()
	// Columns are at least three wide, padded by one, two apart, and aligned as the delimiter
	// row says; the header is ruled off heavily and the rows lightly.
	got := mdcat(t, "| a | bb |\n|---|---:|\n| 1 | 2 |\n| 33 | 4 |\n", "--columns=40")
	want := " a" + spaces(7) + "bb\n" +
		"━━━━━  ━━━━━\n" +
		" 1" + spaces(8) + "2\n" +
		"─────  ─────\n" +
		" 33" + spaces(7) + "4\n"
	if got != want {
		t.Errorf("table: got\n%s\nwant\n%s", got, want)
	}
	// A line with no pipe run on after the table is a paragraph that lost its blank line, not a
	// row, and is drawn after the table as text.
	got = mdcat(t, "| a | b |\n|---|---|\n| 1 | 2 |\nloose\n", "--columns=40")
	want = " a" + spaces(6) + "b\n━━━━━  ━━━━━\n 1" + spaces(6) + "2\nloose\n"
	if got != want {
		t.Errorf("spillover: got\n%s\nwant\n%s", got, want)
	}
}

// A table whose grid would leave its long values in strips becomes records, a field to a line,
// with the value beside its name when there is room for it and under it when there is not.
func TestMdcatTableRecords(t *testing.T) {
	t.Parallel()
	const path = "internal/applets/mdcat_table_records.go"
	got := mdcat(t, "| k | p | q | z |\n|---|---|---|---|\n| 1 | "+path+" | "+path+" | 2 |\n", "--columns=40")
	want := " k  1\n p  internal/applets/\n    mdcat_table_records.go\n q  internal/applets/\n    mdcat_table_records.go\n z  2\n"
	if got != want {
		t.Errorf("beside: got\n%s\nwant\n%s", got, want)
	}
	got = mdcat(t, "| id | path |\n|---|---|\n| 1 | "+path+" |\n", "--columns=16")
	want = " id\n  1\n path\n  internal/\n  applets/\n  mdcat_table_re\n  cords.go\n"
	if got != want {
		t.Errorf("under: got\n%s\nwant\n%s", got, want)
	}
}

const (
	mdcatH1    = "\x1b[0;1;4;38;2;243;139;168m"
	mdcatReset = "\x1b[0m"
)

func TestMdcatColours(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		source string
		args   []string
		want   string
	}{
		{"# T\n", []string{"-C"}, mdcatH1 + "# T" + mdcatReset + "\n"},
		{"# T\n", []string{"--color=always"}, mdcatH1 + "# T" + mdcatReset + "\n"},
		{"# T\n", []string{"-C", "--theme=light"}, "\x1b[0;1;4;38;2;210;15;57m# T" + mdcatReset + "\n"},
		{"*a* **b** `c`\n", []string{"-C"},
			"\x1b[0;3;38;2;243;139;168ma" + mdcatReset + " \x1b[0;1;38;2;243;139;168mb" + mdcatReset +
				" \x1b[0;38;2;166;227;161mc" + mdcatReset + "\n"},
		{"- x\n", []string{"-C"}, "\x1b[0;38;2;148;226;213m• " + mdcatReset + "x\n"},
		{"> q\n", []string{"-C"}, "\x1b[0;38;2;245;194;231m> q" + mdcatReset + "\n"},
		// Into a pipe, auto is no colour, and -c is none whatever else was asked.
		{"# T\n", []string{"--color=auto"}, "# T\n"},
		{"# T\n", []string{"-C", "-c"}, "# T\n"},
	} {
		if got := mdcat(t, test.source, append(test.args, "--columns=40")...); got != test.want {
			t.Errorf("%q %v: got %q, want %q", test.source, test.args, got, test.want)
		}
	}
	// Code is highlighted by the editor's highlighter, in the theme's colours.
	if got := mdcat(t, "```go\nfunc main() {}\n```\n", "-C", "--columns=40"); !strings.Contains(got, "\x1b[0;38;2;203;166;247mfunc") {
		t.Errorf("go code: %q", got)
	}
}

func TestMdcatReadsFilesAndRefusesNonsense(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	first, second := filepath.Join(dir, "a.md"), filepath.Join(dir, "b.md")
	if err := os.WriteFile(first, []byte("# A\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, []byte("b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := mdcat(t, "", "--columns=40", first, second); got != "# A\n\nb\n" {
		t.Errorf("two files: %q", got)
	}
	for _, args := range [][]string{{"--theme=sepia"}, {"--columns=wide"}, {"--color=sometimes"}, {filepath.Join(dir, "absent.md")}} {
		if _, stderr, status := runApplet(t, "mdcat", args, ""); status == 0 || stderr == "" {
			t.Errorf("mdcat %v: status %d, stderr %q", args, status, stderr)
		}
	}
	// -C wins over NO_COLOR, which only takes the place of auto.
	view := newStaticProcessView(ProcessViewFromContext(context.Background()), []string{"NO_COLOR=1"})
	var stdout, stderr strings.Builder
	err := newMdcatApplet().Run(WithProcessView(context.Background(), view), []string{"-C", "--columns=40"}, strings.NewReader("# T\n"), &stdout, &stderr)
	if err != nil || stdout.String() != mdcatH1+"# T"+mdcatReset+"\n" {
		t.Errorf("NO_COLOR with -C: %q, %v", stdout.String(), err)
	}
}
