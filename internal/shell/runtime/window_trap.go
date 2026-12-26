package runtime

import (
	"context"
	"os"
	"sync"
	"time"

	"golang.org/x/term"
)

// WINCH's trap runs when the console has changed size. Windows tells only whoever reads the
// console's input of that, and that is the program in the foreground, so the size is looked at
// instead: after each command, and four times a second while `read` or `wait` waits, which is where
// a script that draws a screen spends its time.

type windowSize struct{ columns, lines int }

// watchWindowEvery is how often it is looked at while the shell waits.
const watchWindowEvery = 250 * time.Millisecond

// consoleOutput is the console the shell is on, whatever its own output is, opened once and kept.
var (
	consoleOnce   sync.Once
	consoleOutput *os.File
)

// consoleWindowSize is replaced by a test, which has no console to pull at.
var consoleWindowSize = func() (windowSize, bool) {
	consoleOnce.Do(func() { consoleOutput, _ = os.OpenFile("CONOUT$", os.O_RDWR, 0) })
	if consoleOutput == nil {
		return windowSize{}, false
	}
	columns, lines, err := term.GetSize(int(consoleOutput.Fd()))
	return windowSize{columns, lines}, err == nil
}

// noteWindow raises WINCH if the size is not what it was when it was last looked at.
func (b *signalInbox) noteWindow() {
	if !b.window.Load() {
		return
	}
	size, known := consoleWindowSize()
	if !known {
		return
	}
	b.mu.Lock()
	changed := size != b.size
	b.size = size
	b.mu.Unlock()
	if changed {
		b.offer(windowSignal)
	}
}

func (b *signalInbox) watchWindow(ctx context.Context) {
	ticker := time.NewTicker(watchWindowEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			b.noteWindow()
		}
	}
}
