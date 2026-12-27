package applets

import (
	"slices"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func topKeyPress(key tcell.Key, char rune) *tcell.EventKey {
	return tcell.NewEventKey(key, char, tcell.ModNone)
}

// The line top asks for a filter on is edited as any line is, and says what ended it.
func TestTopPrompt_editsItsLine(t *testing.T) {
	type key struct {
		key  tcell.Key
		char rune
	}
	typed := func(text string) []key {
		var keys []key
		for _, char := range text {
			keys = append(keys, key{tcell.KeyRune, char})
		}
		return keys
	}
	for _, test := range []struct {
		name  string
		start string
		keys  []key
		want  string
	}{
		{"typed at the end", "ab", typed("c d"), "abc d"},
		{"typed in the middle", "ab", append([]key{{key: tcell.KeyLeft}}, typed("日")...), "a日b"},
		{"typed at the beginning", "ab", append([]key{{key: tcell.KeyHome}}, typed("x")...), "xab"},
		{"no further left than the beginning", "a", append([]key{{key: tcell.KeyLeft}, {key: tcell.KeyLeft}}, typed("x")...), "xa"},
		{"backspace", "abc", []key{{key: tcell.KeyBackspace2}, {key: tcell.KeyBackspace}}, "a"},
		{"backspace with nothing there", "", []key{{key: tcell.KeyBackspace2}}, ""},
		{"delete", "abc", []key{{key: tcell.KeyHome}, {key: tcell.KeyDelete}, {key: tcell.KeyRight}, {key: tcell.KeyDelete}, {key: tcell.KeyDelete}}, "b"},
		{"the line cleared", "abc", append([]key{{key: tcell.KeyCtrlU}}, typed("z")...), "z"},
		{"the word before", "one two ", []key{{key: tcell.KeyCtrlW}}, "one "},
		{"to the end", "abc", []key{{key: tcell.KeyHome}, {key: tcell.KeyRight}, {key: tcell.KeyCtrlK}}, "a"},
	} {
		t.Run(test.name, func(t *testing.T) {
			prompt := newTopPrompt("filter: ", test.start)
			var told []string
			var ended []tcell.Key
			prompt.changed = func(text string) { told = append(told, text) }
			prompt.done = func(key tcell.Key) { ended = append(ended, key) }
			press := prompt.InputHandler()
			for _, key := range test.keys {
				press(topKeyPress(key.key, key.char), nil)
			}
			if got := string(prompt.text); got != test.want {
				t.Errorf("the line is %q, want %q", got, test.want)
			}
			if test.want != test.start && (len(told) == 0 || told[len(told)-1] != test.want) {
				t.Errorf("changed was told %q, want %q last", told, test.want)
			}
			press(topKeyPress(tcell.KeyEnter, 0), nil)
			press(topKeyPress(tcell.KeyEscape, 0), nil)
			if !slices.Equal(ended, []tcell.Key{tcell.KeyEnter, tcell.KeyEscape}) {
				t.Errorf("ended by %v", ended)
			}
		})
	}
}

// The question's first answer is the harmless one, and Enter without looking gives it.
func TestTopConfirm_answersNoUnlessAsked(t *testing.T) {
	for _, test := range []struct {
		keys []tcell.Key
		want bool
	}{
		{[]tcell.Key{tcell.KeyEnter}, false},
		{[]tcell.Key{tcell.KeyTab, tcell.KeyEnter}, true},
		{[]tcell.Key{tcell.KeyRight, tcell.KeyLeft, tcell.KeyEnter}, false},
		{[]tcell.Key{tcell.KeyRight, tcell.KeyEscape}, false},
	} {
		confirm := newTopConfirm("Terminate a.exe (pid 4)?", "Cancel", "Terminate")
		var answers []bool
		confirm.done = func(yes bool) { answers = append(answers, yes) }
		press := confirm.InputHandler()
		press(topKeyPress(tcell.KeyRune, 'q'), nil)
		for _, key := range test.keys {
			press(topKeyPress(key, 0), nil)
		}
		if !slices.Equal(answers, []bool{test.want}) {
			t.Errorf("%v answered %v, want %v once", test.keys, answers, test.want)
		}
	}
}

func drawnOn(t *testing.T, width, height int, what tview.Primitive) (tcell.SimulationScreen, []string) {
	t.Helper()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Fini)
	screen.SetSize(width, height)
	what.SetRect(0, 0, width, height)
	what.Focus(func(tview.Primitive) {})
	what.Draw(screen)
	screen.Show()
	lines := make([]string, height)
	for row := range height {
		var line strings.Builder
		for column := 0; column < width; {
			cell, _, wide := screen.Get(column, row)
			line.WriteString(cell)
			column += max(wide, 1)
		}
		lines[row] = strings.TrimRight(line.String(), " ")
	}
	return screen, lines
}

// A line longer than its field shows the end being typed, the cursor on it, and a character two
// columns wide counts for two.
func TestTopPrompt_showsWhereTheCursorIs(t *testing.T) {
	for _, test := range []struct {
		text   string
		line   string
		column int
	}{
		{"abc", "find: abc", 9},
		{"日本", "find: 日本", 10},
		{"0123456789abcdefghij", "find: 789abcdefghij", 19},
	} {
		screen, lines := drawnOn(t, 20, 1, newTopPrompt("find: ", test.text))
		column, row, seen := screen.GetCursor()
		if lines[0] != test.line || column != test.column || row != 0 || !seen {
			t.Errorf("%q is drawn %q with the cursor at %d,%d (%v), want %q and %d", test.text, lines[0], column, row, seen, test.line, test.column)
		}
	}
}

// The question fits the screen it is on, its answers with it.
func TestTopConfirm_fitsTheScreen(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {40, 12}, {30, 8}} {
		question := topKillQuestion([]topRow{{}})
		_, lines := drawnOn(t, size[0], size[1], newTopConfirm(question, "Cancel", "Terminate"))
		drawn := strings.Join(lines, "\n")
		t.Logf("%dx%d\n%s", size[0], size[1], drawn)
		if !strings.Contains(drawn, "Cancel") || !strings.Contains(drawn, "Terminate  ") && !strings.HasSuffix(strings.TrimSpace(drawn), "Terminate") {
			t.Errorf("at %dx%d the answers are not all there:\n%s", size[0], size[1], drawn)
		}
	}
}

func TestWrapWords(t *testing.T) {
	for _, test := range []struct {
		text  string
		width int
		want  []string
	}{
		{"one two three", 7, []string{"one two", "three"}},
		{"a\n\nb", 5, []string{"a", "", "b"}},
		{"abcdefgh", 3, []string{"abc", "def", "gh"}},
		{"日本語", 4, []string{"日本", "語"}},
		{"日本", 1, []string{"日", "本"}},
	} {
		if got := wrapWords(test.text, test.width); !slices.Equal(got, test.want) {
			t.Errorf("wrapWords(%q, %d) = %q, want %q", test.text, test.width, got, test.want)
		}
	}
}
