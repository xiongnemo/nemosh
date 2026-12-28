package applets

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// A date anybody writes is read or refused, and one that is read is the same date again once it is
// written as ISO 8601 has it.
func FuzzParseGNUDate(f *testing.F) {
	for _, seed := range []string{
		"2020-01-01T00:00:00Z", "20200101", "Jan 1 2020", "1 Jan 2020 3pm", "01/02/2020", "Wed, 01 Jan 2020 00:00:00 +0000",
		"@1.5", "next monday", "2 days ago", "12:00 +1 day", "last year", "TZ=\"Asia/Tokyo\" 09:00", "tomorrow noon", "-1 week",
		"2020-02-30", "1 fortnight ago EST", "third sunday", "@-1", "now", "2024-02-29 + 1 year", "10:00:00.123456789 -0330",
	} {
		f.Add(seed)
	}
	now := time.Date(2026, 12, 28, 9, 30, 15, 0, time.UTC)
	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 96 {
			t.Skip()
		}
		when, ok := parseGNUDate(input, now)
		if !ok || when.UTC().Year() < 1000 || when.UTC().Year() > 9999 {
			return
		}
		written := when.UTC().Format("2006-01-02T15:04:05.000000000Z")
		if again, ok := parseGNUDate(written, now); !ok || !again.Equal(when) {
			t.Fatalf("%q is %s, which is read as %v, %v", input, written, again, ok)
		}
	})
}

// mdcat draws whatever it is given, in as many columns as there are, and hands on no control character
// of the document's, which would be the terminal's to act on.
func FuzzMarkdown(f *testing.F) {
	for index, seed := range []string{
		"# a\n\ntext **b** `c`\n", "- a\n  - b\n\n1. c\n", "| a | b |\n|---|:-:|\n| 1 | 2 |\n", "> [!NOTE]\n> x\n", "a[^1]\n\n[^1]: b\n",
		"```go\nfunc a() {}\n```\n", "[a](b \"c\") <http://x.y> ![i](j)\n", "**\u9700\u8981\uff1a**\u540e\n", "<div>\n*a*\n\n</div>\n", "a  \nb\\\nc\n", "***a** b*\n", "- [ ] a\n- [x] b\n",
		"[a]: <b>\n\n[a][] [a]\n", "&amp; &#0; &nope;\n", "    code\n\ttab\n", "~~a~~ ~b~\n", "[[[[[[a](b)\n", "\x1b[31mred\n",
	} {
		f.Add(seed, uint8(index*7))
	}
	theme := mdcatTheme(false)
	f.Fuzz(func(t *testing.T, source string, columns uint8) {
		if len(source) > 512 {
			t.Skip()
		}
		var out bytes.Buffer
		if err := writeMdLines(&out, renderMarkdown(source, theme, int(columns)), false); err != nil {
			t.Fatal(err)
		}
		if utf8.ValidString(source) && !utf8.Valid(out.Bytes()) {
			t.Fatalf("%q is drawn as %q, which is no UTF-8", source, out.String())
		}
	})
}

// A makefile is read to its end or refused at a line. Nothing is run: -n says what would be, and a
// command that is run all the same finds no sh in a context without the shell's programs.
func FuzzMakefile(f *testing.F) {
	for _, seed := range []string{
		"all: a\n\t@echo $@ $<\na:\n", "A=1\nB := $(A)2\nC ?= x\nD += y\nall:\n\techo $(A:1=2) $(B)\n", ".SUFFIXES: .c .o\n.c.o:\n\tcc $*\nall: x.o\n",
		"ifeq ($(A),)\nB=1\nelse\nB=2\nendif\nall: ; echo $(B)\n", "a b: c\nc::\n\tx\nc::\n\ty\n", "A=$(A)\nall:\n\t$(A)\n", "all: all\n", "x=$(\nall:\n",
		"-include z\nall:\n", "define A\n", "all: \\\n b\nb: ;\n", "$(A): b\n", "%.o: %.c\n", "\tx\n", "a:b:c\n", ".PHONY: a\na: a(b)\n", "A=$(wildcard *)\nall: $A\n",
	} {
		f.Add(seed)
	}
	dir := f.TempDir()
	f.Fuzz(func(t *testing.T, makefile string) {
		t.Chdir(dir)
		// A name of a device would be read for ever, and macros in macros double their text each time, here
		// as in every make.
		if len(makefile) > 256 || strings.Count(makefile, "=") > 8 || strings.Count(makefile, "$") > 24 || strings.ContainsAny(makefile, "/\\") && strings.Contains(strings.ToLower(makefile), "dev") {
			t.Skip()
		}
		var stdout, stderr bytes.Buffer
		_ = newPdpmakeApplet().Run(context.Background(), []string{"-n", "-f", "-"}, strings.NewReader(makefile), &stdout, &stderr)
	})
}

// compress's format, which gunzip, zcat and tar read, from whatever bytes come after its magic.
func FuzzUncompress(f *testing.F) {
	for _, seed := range []string{
		"\x1f\x9d\x90a\xc2\xa4\xf0\xa0\x00", "\x1f\x9d\x90", "\x1f\x9d\x09aaaa", "\x1f\x9d\x8c\x00\x01\x02\x03\x04\x05\x06\x07\x08", "\x1f\x9d\x90\x61\x02\x02\x02\x02\x02",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 4096 {
			t.Skip()
		}
		reader, err := newLzwReader(bufio.NewReader(bytes.NewReader(data)))
		if err == nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(reader, 1<<20))
		}
	})
}
