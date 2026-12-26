package applets

import (
	"context"
	"os"
	"syscall"
	"time"
)

// consoleInterruptGrace is how long an empty console read waits to hear whether it was Ctrl-C.
const consoleInterruptGrace = 250 * time.Millisecond

// awaitConsoleInterrupt is called when a read of file gave nothing. Ctrl-C ends a console read at
// once with nothing read, which Go hands on as the end of input, the same as Ctrl-Z; the interrupt
// itself comes by another thread, a moment later. Taken for the end of input, `read -p 'Continue? '`
// failed and the script went on to its next command, and `cat` ended well. So the interrupt is
// given that moment, which the end of input typed at a console waits too, and nothing else does.
func awaitConsoleInterrupt(ctx context.Context, file *os.File) {
	const processedInput = 0x1 // ENABLE_PROCESSED_INPUT: without it Ctrl-C is a character
	var mode uint32
	if ctx.Err() != nil || syscall.GetConsoleMode(syscall.Handle(file.Fd()), &mode) != nil || mode&processedInput == 0 {
		return
	}
	timer := time.NewTimer(consoleInterruptGrace)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}
