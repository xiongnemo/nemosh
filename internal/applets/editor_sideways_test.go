package applets

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// A line too long for the window moves by itself in nano, and the lines around it stay where
// they are. The text area scrolls every line together, so pasting some lines whose last was
// long left the others blank, or showing their middles, and the paste looked lost.

// longLine is n words, each saying which it is.
func longLine(words int) string {
	var line strings.Builder
	for word := range words {
		line.WriteString("w" + itoa(word+1) + " ")
	}
	return strings.TrimSuffix(line.String(), " ")
}

// sidewaysFrame draws an area and returns the screen and its rows, each with a wide character once.
func sidewaysFrame(t *testing.T, area *highlightedArea, width, height int) (tcell.SimulationScreen, []string) {
	t.Helper()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Fini)
	screen.SetSize(width, height)
	area.SetRect(0, 0, width, height)
	area.Focus(func(tview.Primitive) {})
	area.Draw(screen)
	screen.Show()
	rows := make([]string, height)
	for row := range rows {
		var text strings.Builder
		for column := 0; column < width; {
			cell, _, cells := screen.Get(column, row)
			text.WriteString(cell)
			column += max(cells, 1)
		}
		rows[row] = strings.TrimRight(text.String(), " ")
	}
	return screen, rows
}

// nanoArea is nano's area with the cursor at an offset in the text, which it has only once it
// has been drawn: the first draw is what lays out the lines a cursor is found in.
func nanoArea(t *testing.T, syntax *highlightSyntax, text string, at int) *highlightedArea {
	t.Helper()
	area := newHighlightedArea(syntax)
	area.lineScrolls = true
	area.SetText(text, false)
	area.relex()
	sidewaysFrame(t, area, 30, 6)
	area.Select(at, at)
	sidewaysFrame(t, area, 30, 6)
	return area
}

func TestEditor_aPasteEndingInALongLineLeavesTheOthersInPlace(t *testing.T) {
	harness := startEditor(t, "nano", filepath.Join(t.TempDir(), "paste.txt"))
	defer harness.stop(t)
	harness.postPaste(t, "first line\n    second line\n"+longLine(60))
	screen := harness.waitForScreen(t, "w60")
	for _, want := range []string{"1 first line", "2     second line"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the line %q is not where it was; the frame is:\n%s", want, screen)
		}
	}
}

func TestLineScrolls_onlyTheCursorsLineMoves(t *testing.T) {
	long := longLine(40)
	text := "short\n" + long + "\n" + long + "\nend\n"
	// The cursor at the end of the second line, column 150 of a window 30 wide: nano's page
	// starts at 150 - 6 - (150-6)%22 = 132.
	area := nanoArea(t, nil, text, len("short\n")+len(long))
	screen, rows := sidewaysFrame(t, area, 30, 6)
	if len(long) != 150 {
		t.Fatalf("the line is %d long, and the columns below are for 150", len(long))
	}
	want := []string{
		"short",
		"<" + long[133:],
		long[:29] + ">",
		"end",
		"", "",
	}
	for row := range want {
		if rows[row] != want[row] {
			t.Errorf("row %d is %q, want %q", row, rows[row], want[row])
		}
	}
	if x, y, visible := screen.GetCursor(); !visible || x != 18 || y != 1 {
		t.Errorf("the cursor is at %d,%d (visible %v), want 18,1", x, y, visible)
	}
	// Moved to another line, the long one is back at its start.
	area.Select(0, 0)
	if _, rows = sidewaysFrame(t, area, 30, 6); rows[1] != long[:29]+">" {
		t.Errorf("with the cursor elsewhere the long line is %q", rows[1])
	}
}

func TestLineScrolls_marksWhatIsCutOffAndNothingElse(t *testing.T) {
	cases := []struct {
		name, line, want string
	}{
		{"as wide as the window", strings.Repeat("x", 30), strings.Repeat("x", 30)},
		{"one wider", strings.Repeat("x", 31), strings.Repeat("x", 29) + ">"},
		{"a tab is four", "\t" + strings.Repeat("x", 27), "    " + strings.Repeat("x", 25) + ">"},
		// The mark takes half of the last character, which goes with it: its other half
		// cannot be drawn alone.
		{"a wide character under the mark", strings.Repeat("中", 16), strings.Repeat("中", 14) + " >"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, rows := sidewaysFrame(t, nanoArea(t, nil, "\n"+c.line+"\n", 0), 30, 3)
			if rows[1] != c.want {
				t.Errorf("drew %q, want %q", rows[1], c.want)
			}
		})
	}
}

func TestLineScrolls_coloursTheLineWhereItMovedTo(t *testing.T) {
	highlightSyntaxList()
	line := strings.Repeat("x", 40) + " return 1"
	area := nanoArea(t, highlightByName["go"], line+"\nreturn 2\n", len(line))
	screen, rows := sidewaysFrame(t, area, 30, 3)
	at := strings.Index(rows[0], "return")
	if at < 0 {
		t.Fatalf("the end of the line is not shown: %q", rows[0])
	}
	for _, cell := range []struct{ column, row int }{{at, 0}, {0, 1}} {
		if got := styleAt(t, screen, cell.column, cell.row); got != tcell.ColorFuchsia {
			t.Errorf("the keyword at %d,%d is %v, want the keyword's colour", cell.column, cell.row, got)
		}
	}
}

// tview says where a selection starts and ends and not at which end the cursor is, and it is
// the cursor's line that moves.
func TestLineScrolls_followsTheCursorsEndOfASelection(t *testing.T) {
	long := longLine(40)
	text := long + "\nmiddle\n" + long + "\n"
	second := len(long) + len("\nmiddle\n")
	for _, c := range []struct {
		name          string
		anchor        int
		key           tcell.Key
		first, second bool
	}{
		{"down to the second", len(long), tcell.KeyDown, false, true},
		{"up to the first", second + len(long), tcell.KeyUp, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			area := nanoArea(t, nil, text, c.anchor)
			for range 2 {
				area.InputHandler()(tcell.NewEventKey(c.key, 0, tcell.ModShift), func(tview.Primitive) {})
			}
			if !area.HasSelection() {
				t.Fatal("nothing is selected")
			}
			_, rows := sidewaysFrame(t, area, 30, 4)
			if got := strings.HasPrefix(rows[0], "<"); got != c.first {
				t.Errorf("the first line moved: %v, want %v (%q)", got, c.first, rows[0])
			}
			if got := strings.HasPrefix(rows[2], "<"); got != c.second {
				t.Errorf("the second line moved: %v, want %v (%q)", got, c.second, rows[2])
			}
		})
	}
}
func TestLineStart_isWhereNanoStartsALine(t *testing.T) {
	for _, c := range []struct{ column, width, want int }{
		{0, 60, 0}, {57, 60, 0}, {58, 60, 52}, {100, 60, 52}, {110, 60, 104},
		{5, 8, 0}, {6, 8, 0}, {7, 8, 1}, {150, 30, 132},
	} {
		if got := lineStart(c.column, c.width); got != c.want {
			t.Errorf("lineStart(%d, %d) = %d, want %d", c.column, c.width, got, c.want)
		}
	}
}
