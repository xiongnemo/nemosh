package applets

import (
	"io"
	"os"
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"golang.org/x/term"
)

// GNU less's -X, -K, -r and -i, which busybox's has not; -F, -R and the rest are in less.go.
//
// -X keeps the last screenful on the terminal when less leaves, which is why git's LESS is FRX:
// tcell is told not to enter the alternate screen, through the variable it reads when it takes
// and gives back the terminal (tscreen.go engage and disengage, console_win.go Init), and the
// prompt row is cleared on the way out for the shell's prompt to take, as GNU's leaves it.
// -K makes ^C leave less, while F follows too, with status 2. ^C at the prompt leaves anyway,
// as it did. -r is -R: GNU's sends every control character to the terminal as it is, which a
// screen drawn cell by cell cannot do, so colour sequences are drawn as colour and the rest as
// their letters. -i ignores case unless the pattern has a capital in it, and -I always.

// lessKeepScreen sets TCELL_ALTSCREEN=disable for -X, and returns what puts the process's back.
// Set in the process because that is where tcell looks; the shell's children are given the
// shell's environment, not the process's, so none of them sees it.
func lessKeepScreen() (restore func()) {
	previous, had := os.LookupEnv("TCELL_ALTSCREEN")
	_ = os.Setenv("TCELL_ALTSCREEN", "disable")
	return func() {
		if had {
			_ = os.Setenv("TCELL_ALTSCREEN", previous)
			return
		}
		_ = os.Unsetenv("TCELL_ALTSCREEN")
	}
}

// leaveScreen clears the prompt row under -X and puts the cursor at its start, where the shell's
// prompt is written under the last screenful.
func (p *lessPager) leaveScreen() {
	row := p.height - 1
	for column := 0; column < p.width; column++ {
		p.screen.SetContent(column, row, ' ', nil, tcell.StyleDefault)
	}
	p.screen.ShowCursor(0, row)
	p.screen.Show()
}

// interruptQuits is -K's ^C, which leaves whatever less is doing.
func (p *lessPager) interruptQuits(event *tcell.EventKey) bool {
	if !p.settings.quitOnInterrupt || event.Key() != tcell.KeyCtrlC {
		return false
	}
	p.quit, p.interrupted = true, true
	return true
}

// lessExit is the status less leaves with: 2 after -K's ^C, as GNU's, and 0 otherwise.
func lessExit(p *lessPager) error {
	if p.interrupted {
		return ExitStatus(2)
	}
	return nil
}

// lessIgnoresCase is -I, or -i with a pattern that has no capital.
func lessIgnoresCase(settings lessOptions, pattern string) bool {
	return settings.ignoreCase || settings.smartCase && strings.IndexFunc(pattern, unicode.IsUpper) < 0
}

// lessTextRows is how many columns and rows of text the terminal at stdout has, asked before the screen is
// taken, so that -F can write a text that fits without taking it at all: no alternate screen
// entered and left, and under -X nothing cleared, as GNU's less has done since 530.
func lessTextRows(stdout io.Writer) (int, int, bool) {
	file := stdoutFile(stdout)
	if file == nil {
		return 0, 0, false
	}
	columns, rows, err := term.GetSize(int(file.Fd()))
	if err != nil || rows < 2 {
		return 0, 0, false
	}
	return columns, rows - 1, true
}
