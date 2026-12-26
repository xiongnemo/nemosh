package applets

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

// GNU's -X, -K, -r and -i, which busybox's less has not: `less -XFR` was an unknown option.
// On a pipe less is cat, so taking them is all there is to see there.
func TestLess_takesGNUOptions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.txt")
	if err := os.WriteFile(path, []byte("alpha\nbeta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"-X"}, {"-XFR"}, {"-K"}, {"-r"}, {"-i"}, {"-RXK"}} {
		var stdout, stderr strings.Builder
		err := newLessApplet().Run(context.Background(), append(args, path), strings.NewReader(""), &stdout, &stderr)
		if err != nil || stdout.String() != "alpha\nbeta\n" || stderr.String() != "" {
			t.Errorf("less %q: %q, stderr %q, err %v", args, stdout.String(), stderr.String(), err)
		}
	}
	for _, test := range []struct {
		value string
		want  lessOptions
	}{
		// git's LESS=FRX: X keeps the last screen on the terminal when less leaves, as GNU's
		// does, which tcell does by not entering the alternate screen.
		{"FRX", lessOptions{quitIfOne: true, raw: true, keepScreen: true}},
		{"-K", lessOptions{quitOnInterrupt: true}},
		{"-r", lessOptions{raw: true}},
		{"i", lessOptions{smartCase: true}},
	} {
		if got := lessFromEnvironment(lessOptions{}, test.value); got != test.want {
			t.Errorf("LESS=%q gave %+v, want %+v", test.value, got, test.want)
		}
	}
}

// -X is tcell's TCELL_ALTSCREEN=disable for as long as less has the screen, and whatever the
// process had before afterwards.
func TestLess_keepsTheScreenUnderX(t *testing.T) {
	t.Setenv("TCELL_ALTSCREEN", "enable")
	restore := lessKeepScreen()
	if got := os.Getenv("TCELL_ALTSCREEN"); got != "disable" {
		t.Errorf("under -X TCELL_ALTSCREEN is %q", got)
	}
	restore()
	if got := os.Getenv("TCELL_ALTSCREEN"); got != "enable" {
		t.Errorf("after -X TCELL_ALTSCREEN is %q, want it put back", got)
	}
	os.Unsetenv("TCELL_ALTSCREEN")
	lessKeepScreen()()
	if _, set := os.LookupEnv("TCELL_ALTSCREEN"); set {
		t.Error("after -X TCELL_ALTSCREEN is set, where it was not before")
	}

	// Leaving, the prompt row is cleared and the cursor put at its start, where the shell's
	// prompt will be written under the last screenful, as GNU's less leaves it.
	pager, screen := newTestPager(t, lessNumberedLines(10), 20, 4)
	pager.settings.keepScreen = true
	pager.draw()
	pager.leaveScreen()
	if got := rowOf(t, screen, 3, 20); strings.TrimSpace(got) != "" {
		t.Errorf("the prompt row is %q after leaving", got)
	}
	if x, y, visible := screen.GetCursor(); x != 0 || y != 3 || !visible {
		t.Errorf("the cursor is at %d,%d visible %v; want 0,3 and shown", x, y, visible)
	}
}

// -K: ^C leaves less, while it follows too, with status 2, as GNU's does; without it ^C stops F.
func TestLess_quitsOnInterruptUnderK(t *testing.T) {
	pager, _ := newTestPager(t, lessNumberedLines(3), 40, 5)
	pager.settings.quitOnInterrupt = true
	pager.start, _ = parseLessStart("+F")
	pager.settle()
	pager.handle(tcell.NewEventKey(tcell.KeyCtrlC, 0, tcell.ModNone))
	if !pager.quit || !pager.interrupted {
		t.Errorf("^C under -K while following: quit %v, interrupted %v", pager.quit, pager.interrupted)
	}
	pager, _ = newTestPager(t, lessNumberedLines(3), 40, 5)
	pager.settings.quitOnInterrupt = true
	pager.handle(tcell.NewEventKey(tcell.KeyRune, '/', tcell.ModNone))
	pager.handle(tcell.NewEventKey(tcell.KeyCtrlC, 0, tcell.ModNone))
	if !pager.quit {
		t.Error("^C under -K while typing a search did not leave")
	}
	if err := lessExit(pager); err == nil {
		t.Error("leaving on ^C under -K was status 0, want 2")
	} else if code, ok := StatusCode(err); !ok || code != 2 {
		t.Errorf("leaving on ^C under -K: %v, want status 2", err)
	}
	pager.settings.quitOnInterrupt, pager.interrupted = false, false
	if err := lessExit(pager); err != nil {
		t.Errorf("leaving with q: %v, want status 0", err)
	}
}

// -i ignores case unless the pattern has a capital, GNU's smart case; -I ignores it always.
func TestLess_smartCaseUnderI(t *testing.T) {
	lines := []string{"Alpha", "beta", "BETA"}
	for _, test := range []struct {
		pattern string
		want    int
	}{{"beta", 1}, {"BETA", 2}, {"alpha", 0}, {"Alpha", 0}} {
		pager, _ := newTestPager(t, lines, 40, 5)
		pager.settings.smartCase = true
		pager.pattern = test.pattern
		compiled, _ := pager.compiledPattern()
		found := -1
		for index := len(lines) - 1; index >= 0; index-- {
			if compiled.MatchString(lines[index]) {
				found = index
			}
		}
		if test.pattern == "beta" && !compiled.MatchString("BETA") || test.pattern == "BETA" && compiled.MatchString("beta") {
			t.Errorf("-i with %q: %v", test.pattern, compiled)
		}
		if found != test.want {
			t.Errorf("-i with %q found line %d, want %d", test.pattern, found, test.want)
		}
	}
}
