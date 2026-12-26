package applets

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"
)

// busybox's sleep sleeps until it is stopped when its first operand begins with inf, in any
// case (coreutils/sleep.c, strncasecmp of three letters), so `sleep infx` is forever too, and
// an inf after the first operand is an invalid number. Measured with busybox-w32 FRP-6075
// under `timeout 1`: inf, INF, infinity, Infinity, infx, `inf 1` all 124; `1 inf` 1.
func TestSleep_takesInfinityAsBusyboxDoes(t *testing.T) {
	for _, args := range [][]string{{"inf"}, {"INF"}, {"infinity"}, {"Infinity"}, {"infx"}, {"inf", "1"}, {"--", "inf"}} {
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		var stderr bytes.Buffer
		err := newSleepApplet().Run(ctx, args, nil, nil, &stderr)
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) || stderr.Len() != 0 {
			t.Errorf("sleep %q: err %v, stderr %q; want it to sleep until stopped", args, err, stderr.String())
		}
	}
	var stderr bytes.Buffer
	err := newSleepApplet().Run(context.Background(), []string{"1", "inf"}, nil, nil, &stderr)
	if !errors.Is(err, ErrExitFalse) || stderr.String() != "sleep: invalid number 'inf'\n" {
		t.Errorf("sleep 1 inf: err %v, stderr %q; want busybox's invalid number", err, stderr.String())
	}
}
