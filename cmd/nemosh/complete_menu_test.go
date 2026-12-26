package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xiongnemo/nemosh/internal/shell/runtime"
)

// menuStep is keys typed, and what the screen shows once they have been: the line and what is under it, from
// the last prompt down.
type menuStep struct {
	keys string
	want []string
}

// menuKeys gives the editor a step at a time, looking at the screen as it asks for the next.
type menuKeys struct {
	t      *testing.T
	name   string
	screen *screenModel
	steps  []menuStep
	next   int
}

func (k *menuKeys) Read(into []byte) (int, error) {
	k.t.Helper()
	if k.next > 0 {
		step := k.steps[k.next-1]
		if got := k.shown(); step.want != nil && strings.Join(got, "\n") != strings.Join(step.want, "\n") {
			k.t.Errorf("%s: after %q the screen shows\n%s\nwant\n%s", k.name, step.keys, strings.Join(got, "\n"), strings.Join(step.want, "\n"))
		}
	}
	if k.next == len(k.steps) {
		return 0, io.EOF
	}
	k.next++
	return copy(into, k.steps[k.next-1].keys), nil
}

// shown is the rows from the last prompt, with the reversed cell's row marked by brackets about it.
func (k *menuKeys) shown() []string {
	first := 0
	for row := range k.screen.rows {
		if strings.HasPrefix(k.screen.text(row), "$ ") || k.screen.text(row) == "$" {
			first = row
		}
	}
	var rows []string
	for row := first; row < len(k.screen.rows); row++ {
		text := k.screen.text(row)
		for col := range k.screen.rows[row] {
			if k.screen.styleAt(row, col) == "7" {
				chosen := k.screen.styledRun(row, col)
				text = strings.Replace(text, strings.TrimRight(chosen, " "), "["+strings.TrimRight(chosen, " ")+"]", 1)
				break
			}
		}
		rows = append(rows, text)
	}
	for len(rows) > 0 && rows[len(rows)-1] == "" {
		rows = rows[:len(rows)-1]
	}
	return rows
}

func menuEditor(t *testing.T, name, directory string, steps []menuStep) (*lineEditor, *screenModel) {
	t.Helper()
	screen := newScreenModel(t, 60)
	editor := newLineEditor(&menuKeys{t: t, name: name, screen: screen, steps: steps}, screen, directory)
	editor.styling = theme{enabled: true, colours: defaultPalette()}
	editor.styling.colours.suggestion = nil
	editor.width, editor.height = func() int { return 60 }, func() int { return 20 }
	return editor, screen
}

// A second Tab opens a menu under the line, zsh's and fish's: Tab and the arrows go through it, Shift-Tab back,
// Enter keeps the one chosen and runs nothing, another key keeps it and is itself, and ^G, ^C, Escape and
// Backspace put back what was typed. Nothing of it is left on the screen.
func TestMenu_goesThroughTheCandidates(t *testing.T) {
	directory := t.TempDir()
	for _, name := range []string{"alpha", "almond", "a b", "albedo/"} {
		path := filepath.Join(directory, name)
		if strings.HasSuffix(name, "/") {
			if err := os.Mkdir(path, 0o755); err != nil {
				t.Fatal(err)
			}
		} else if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	menu := func(line, chosen, said string) []string {
		names := "a b  albedo/  almond  alpha"
		return []string{"$ " + line, strings.Replace(names, chosen, "["+chosen+"]", 1), said}
	}
	grid := func(line, chosen, said string) []string {
		rows := menu(line, chosen, said)
		cells := []string{"a b", "albedo/", "almond", "alpha"}
		out := ""
		for index, cell := range cells {
			shown := cell
			if cell == chosen {
				shown = "[" + cell + "]"
			}
			if out += shown; index < len(cells)-1 {
				out += strings.Repeat(" ", 7-len(cell)+2)
			}
		}
		rows[1] = out
		return rows
	}
	for _, test := range []struct {
		name  string
		steps []menuStep
		want  string
	}{
		{"Tab goes on and round", []menuStep{
			{"cat a\t", []string{"$ cat a"}},
			{"\t", grid(`cat a\ b`, "a b", "1/4")},
			{"\t", grid("cat albedo/", "albedo/", "2/4")},
			{"\t", grid("cat almond", "almond", "3/4")},
			{"\t", grid("cat alpha", "alpha", "4/4")},
			{"\t", grid(`cat a\ b`, "a b", "1/4")},
			{"\033[Z", grid("cat alpha", "alpha", "4/4")},
			{"\r", []string{"$ cat alpha"}},
			{"x\r", nil},
		}, "cat alpha x"},
		{"the arrows", []menuStep{
			{"cat a\t", nil}, {"\t", nil}, {"\033[B", grid("cat albedo/", "albedo/", "2/4")}, {"\033[C", grid("cat almond", "almond", "3/4")},
			{"\033[A", grid("cat albedo/", "albedo/", "2/4")}, {"\033[D\033[D", grid(`cat a\ b`, "a b", "1/4")}, {"\r", nil}, {"\r", nil},
		}, `cat a\ b `},
		{"a directory is gone into", []menuStep{{"cat a\t", nil}, {"\t", nil}, {"\t", nil}, {"\r", []string{"$ cat albedo/"}}, {"\r", nil}}, "cat albedo/"},
		{"another key keeps it", []menuStep{{"cat a\t", nil}, {"\t\t\t", nil}, {"!", []string{"$ cat almond!"}}, {"\r", nil}}, "cat almond!"},
		{"^G puts back the word", []menuStep{{"cat a\t", nil}, {"\t\t", nil}, {"\a", []string{"$ cat a"}}, {"l\r", nil}}, "cat al"},
		{"^C does, and keeps the line", []menuStep{{"cat a\t", nil}, {"\t\t", nil}, {"\x03", []string{"$ cat a"}}, {"\r", nil}}, "cat a"},
		{"Escape does", []menuStep{{"cat a\t", nil}, {"\t\t", nil}, {"\033", []string{"$ cat a"}}, {"\r", nil}}, "cat a"},
		{"Backspace does", []menuStep{{"cat a\t", nil}, {"\t\t", nil}, {"\x7f", []string{"$ cat a"}}, {"\r", nil}}, "cat a"},
		{"a key between is no second Tab", []menuStep{{"cat a\t", nil}, {"l\x7f\t", []string{"$ cat a"}}, {"\r", nil}}, "cat a"},
		{"in the middle of a line", []menuStep{{"cat a zz\x02\x02\x02\t", nil}, {"\t\t", grid("cat albedo/ zz", "albedo/", "2/4")}, {"\r\r", nil}}, "cat albedo/ zz"},
		{"in a quote", []menuStep{{"cat \"a\t", nil}, {"\t", grid(`cat "a b`, "a b", "1/4")}, {"\r\r", nil}}, `cat "a b" `},
		{"Shift-Tab with none open", []menuStep{{"cat a\033[Z", grid("cat alpha", "alpha", "4/4")}, {"\r\r", nil}}, "cat alpha "},
	} {
		editor, _ := menuEditor(t, test.name, directory, test.steps)
		got, err := editor.readLine(context.Background(), "$ ")
		if err != nil || got != test.want {
			t.Errorf("%s: the line is %q, %v; want %q", test.name, got, err, test.want)
		}
	}
}

// What is said beside a candidate is its command's own help for an option, a command's first line, and a
// variable's value; the menu says it of the one chosen. A colour is all that marks it, so without colour there
// is no menu, and a second Tab lists again.
func TestOffer_saysWhatACandidateIs(t *testing.T) {
	editor, screen := menuEditor(t, "options", t.TempDir(), []menuStep{{"crontab -\t", []string{"$ crontab -"}}, {"\r", nil}})
	if got, err := editor.readLine(context.Background(), "$ "); err != nil || got != "crontab -" {
		t.Fatalf("the line is %q, %v", got, err)
	}
	var listed []string
	for row := 1; row < 6; row++ {
		listed = append(listed, screen.text(row))
	}
	want := []string{"-c  the directory the crontabs are in", "-e  edit it, by VISUAL, EDITOR or vi", "-l  print it", "-r  remove it", "-u  accepted for yourself alone"}
	if strings.Join(listed, "\n") != strings.Join(want, "\n") {
		t.Errorf("the first Tab listed\n%s\nwant\n%s", strings.Join(listed, "\n"), strings.Join(want, "\n"))
	}
	if screen.styleAt(1, 0) != "" || screen.styleAt(1, 4) != "90" {
		t.Errorf("the name is drawn %q and what it is %q", screen.styleAt(1, 0), screen.styleAt(1, 4))
	}
	// The menu takes the listing back, so the candidates are on the screen once.
	editor, screen = menuEditor(t, "options' menu", t.TempDir(), []menuStep{
		{"crontab -\t", nil}, {"\t", []string{"$ crontab -c", "[-c]  -e  -l  -r  -u", "1/5  the directory the crontabs are in"}}, {"\t\r", nil}, {"\r", nil},
	})
	if got, err := editor.readLine(context.Background(), "$ "); err != nil || got != "crontab -e " || screen.text(0) != "$ crontab -e" || screen.text(1) != "" {
		t.Errorf("the line is %q, %v, under %q and %q", got, err, screen.text(0), screen.text(1))
	}

	editor, screen = menuEditor(t, "variables", t.TempDir(), []menuStep{
		{"echo $NV\t", []string{"$ echo $NV_"}}, {"x\x7f", nil}, {"\t", []string{"$ echo $NV_"}},
		{"\t\t", []string{"$ echo $NV_TWO", "$NV_ONE  [$NV_TWO]", "2/2  " + strings.Repeat("x", 51) + "..."}},
		{"\r\r", nil},
	})
	values := map[string]string{"NV_ONE": "first\n  second", "NV_TWO": strings.Repeat("x", 100)}
	editor.variables = func() []string { return []string{"NV_ONE", "NV_TWO", "OTHER"} }
	editor.variableValue = func(name string) (string, bool) { value, ok := values[name]; return value, ok }
	if got, err := editor.readLine(context.Background(), "$ "); err != nil || got != "echo $NV_TWO " {
		t.Errorf("the line is %q, %v", got, err)
	}
	if got := screen.text(1); got != "$NV_ONE  first second" {
		t.Errorf("the variable is listed %q", got)
	}

	editor, screen = menuEditor(t, "commands", t.TempDir(), []menuStep{{"cron\t", nil}, {"\r", nil}})
	editor.commands = newShellCommands(newPathIndex())
	editor.commands.set([]string{"cronicle"})
	if _, err := editor.readLine(context.Background(), "$ "); err != nil {
		t.Fatal(err)
	}
	for row, want := range []string{"crond     Run the jobs of a crontab at their times", "cronicle  defined in this session", "crontab   Install, list, edit or remove the crontab cron..."} {
		if got := screen.text(row + 1); got != want {
			t.Errorf("row %d is %q, want %q", row, got, want)
		}
	}

	editor, screen = menuEditor(t, "no colour", t.TempDir(), []menuStep{{"crontab -\t", nil}, {"\t", []string{"$ crontab -"}}, {"\r", nil}})
	editor.styling = theme{}
	if got, err := editor.readLine(context.Background(), "$ "); err != nil || got != "crontab -" || screen.text(7) != want[0] {
		t.Errorf("without colour the line is %q, %v, and row 7 %q", got, err, screen.text(7))
	}
	editor, _ = menuEditor(t, "no colour, Shift-Tab", t.TempDir(), []menuStep{{"crontab -\033[Z", []string{"$ crontab -u"}}, {"\033[Z", []string{"$ crontab -r"}}, {"\r\r", nil}})
	editor.styling = theme{}
	if got, err := editor.readLine(context.Background(), "$ "); err != nil || got != "crontab -r " {
		t.Errorf("without colour Shift-Tab left %q, %v", got, err)
	}
}

// A menu longer than it may be shows the part about the one chosen; a screen too low for one has none, and Tab
// goes through the candidates all the same.
func TestMenu_showsAPartOfALongList(t *testing.T) {
	directory := t.TempDir()
	for index := range 60 {
		name := "entry-number-" + string(rune('a'+index/26)) + string(rune('a'+index%26)) + "-with-a-long-name"
		if err := os.WriteFile(filepath.Join(directory, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	editor, screen := menuEditor(t, "long", directory, []menuStep{{"cat e\t", nil}, {"n", nil}, {"\t", nil}, {"\033[Z", nil}, {"\r\r", nil}})
	rows := 0
	editor.height = func() int { rows++; return 20 }
	if got, err := editor.readLine(context.Background(), "$ "); err != nil || !strings.HasPrefix(got, "cat entry-number-") {
		t.Errorf("the line is %q, %v", got, err)
	}
	if rows == 0 {
		t.Error("the menu did not ask how high the screen is")
	}
	for row := range screen.rows {
		if strings.Contains(screen.text(row), "60/60") {
			t.Errorf("the menu was left on the screen: %q", screen.text(row))
		}
	}
	editor, _ = menuEditor(t, "low", directory, []menuStep{{"cat e\t", nil}, {"n", nil}, {"\t", nil}, {"\t", nil}, {"\t", []string{"$ cat entry-number-ac-with-a-long-name"}}, {"\r\r", nil}})
	editor.height = func() int { return 3 }
	if got, err := editor.readLine(context.Background(), "$ "); err != nil || got != "cat entry-number-ac-with-a-long-name " {
		t.Errorf("on a low screen the line is %q, %v", got, err)
	}
}

// cobra's bash scripts answer several candidates as `name  (what it is)`: the menu puts the name alone in.
func TestMenu_ofAProgrammedCompletion(t *testing.T) {
	editor, _ := menuEditor(t, "programmed", t.TempDir(), []menuStep{
		{"gh pr\t", []string{"$ gh pr"}},
		{"\t", []string{"$ gh pr", "[pr]       preview", "1/2  Manage pull requests"}},
		{"\t\r\r", nil},
	})
	editor.programmable = func(string, int) (runtime.ProgrammableCompletion, bool) {
		return runtime.ProgrammableCompletion{Start: 3, Candidates: []string{"pr       (Manage pull requests)", "preview  (Execute previews)"}, Options: map[string]bool{}}, true
	}
	if got, err := editor.readLine(context.Background(), "$ "); err != nil || got != "gh preview " {
		t.Errorf("the line is %q, %v", got, err)
	}
}
