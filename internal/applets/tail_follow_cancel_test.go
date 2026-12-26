package applets

import (
	"bytes"
	"context"
	"errors"
	"testing"
)

// cancelledRead is a FILE whose read was interrupted, as a cancellable reader's is when the
// context it reads under ends during the read.
type cancelledRead struct{ err error }

func (c cancelledRead) Read([]byte) (int, error) { return 0, c.err }

// tail -f that `timeout` ends during a read ends as it does between reads, saying nothing: it
// said `tail: read error: context deadline exceeded` three times in four under `timeout 1 tail
// -f f`, where busybox's says nothing. A read that fails for its own reason is still said.
func TestTailFollow_saysNothingOfAnInterruptedRead(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var stdout, stderr bytes.Buffer
	follower := &tailFollower{ctx: ctx, stdout: &stdout, stderr: &stderr,
		files: []*tailFile{{name: "f", reader: cancelledRead{err: context.Canceled}}}}
	if err := follower.pass(make([]byte, 16)); !errors.Is(err, context.Canceled) || stderr.Len() != 0 {
		t.Errorf("an interrupted read: %v, stderr %q; want the context's end and nothing said", err, stderr.String())
	}
	stderr.Reset()
	follower = &tailFollower{ctx: context.Background(), stdout: &stdout, stderr: &stderr,
		files: []*tailFile{{name: "f", reader: cancelledRead{err: errors.New("broken")}}}}
	if err := follower.pass(make([]byte, 16)); err != nil || stderr.String() != "tail: read error: broken\n" {
		t.Errorf("a read that failed: %v, stderr %q", err, stderr.String())
	}
}
