package applets

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

// screenRows is the text of a screen's first rows, a character of two columns once.
func screenRows(screen tcell.SimulationScreen, count int) []string {
	width, _ := screen.Size()
	rows := make([]string, count)
	for row := range rows {
		var out strings.Builder
		for column := 0; column < width; column++ {
			text, _, cells := screen.Get(column, row)
			if text == "" {
				text = " "
			}
			out.WriteString(text)
			column += max(cells, 1) - 1
		}
		rows[row] = strings.TrimRight(out.String(), " ")
	}
	return rows
}

func pressed(pager *lessPager, keys ...any) {
	for _, key := range keys {
		switch key := key.(type) {
		case rune:
			pager.handle(tcell.NewEventKey(tcell.KeyRune, key, tcell.ModNone))
		case tcell.Key:
			pager.handle(tcell.NewEventKey(key, 0, tcell.ModNone))
		}
	}
	pager.draw()
}

// A line wider than the screen goes on in the next rows, as every less has it: the text moves by rows,
// the last screenful is counted in them, and -S cuts instead. Everything was cut, and the end of a long
// line could be seen by no key at all.
func TestLess_foldsLongLines(t *testing.T) {
	lines := []string{"short", strings.Repeat("0123456789", 3), "中文中文中文", "a\tb\tc", "last"}
	pager, screen := newTestPager(t, lines, 12, 5)
	rows := func() string { return strings.Join(screenRows(screen, 4), "|") }
	pager.draw()
	for _, step := range []struct {
		keys []any
		want string
	}{
		{nil, "short|012345678901|234567890123|456789"},
		{[]any{'j'}, "012345678901|234567890123|456789|中文中文中文"},
		{[]any{'j'}, "234567890123|456789|中文中文中文|a       b"},
		{[]any{'k', 'k'}, "short|012345678901|234567890123|456789"},
		{[]any{' '}, "中文中文中文|a       b|        c|last"},
		{[]any{'j', 'j'}, "中文中文中文|a       b|        c|last"},
		{[]any{'k'}, "456789|中文中文中文|a       b|        c"},
		{[]any{'g'}, "short|012345678901|234567890123|456789"},
		{[]any{'G'}, "中文中文中文|a       b|        c|last"},
		{[]any{'g', '-', 'S'}, "short|012345678901|中文中文中文|a       b"},
		{[]any{tcell.KeyRight}, "|678901234567|文中文|  b       c"},
		{[]any{tcell.KeyLeft, '-', 'S', '-', 'N'}, "     1  shor|        t|     2  0123|        4567"},
		{[]any{'-', 'N', 'j', 'j'}, "234567890123|456789|中文中文中文|a       b"},
	} {
		if len(step.keys) > 0 {
			pressed(pager, step.keys...)
		}
		if got := rows(); got != step.want {
			t.Errorf("after %v the screen is\n%s\nwant\n%s", step.keys, got, step.want)
		}
	}
	if pager.rowsUpTo(100) != 8 {
		t.Errorf("the text is %d rows, not 8", pager.rowsUpTo(100))
	}
	// Past the end -~ draws nothing.
	short, screen := newTestPager(t, []string{"one"}, 12, 4)
	short.settings.noTildes = true
	short.draw()
	if got := strings.Join(screenRows(screen, 3), "|"); got != "one||" {
		t.Errorf("under -~ the screen is %q", got)
	}
}

// A match in a row further on is reversed there, and a colour goes on from one row into the next.
func TestLess_marksAcrossRows(t *testing.T) {
	rows := lessFold("\x1b[31mabcdefgh\x1b[0m", 3, true)
	if len(rows) != 3 || rows[1].runes != 3 || rows[2].runes != 6 || rows[1].style != tcell.StyleDefault.Foreground(tcell.ColorMaroon) {
		t.Errorf("the rows are %+v", rows)
	}
	if rows := lessFold("abc", 3, false); len(rows) != 1 {
		t.Errorf("a line that fits is %d rows", len(rows))
	}
	if rows := lessFold("", 3, false); len(rows) != 1 {
		t.Errorf("an empty line is %d rows", len(rows))
	}
	if rows := lessFold("a中中b", 4, false); len(rows) != 2 || rows[1].at != 4 {
		t.Errorf("a character two columns wide is not cut in half: %+v", rows)
	}
}
