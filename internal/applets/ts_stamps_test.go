package applets

import (
	"testing"
	"time"
)

// A stamp is kept for the second it is good for, and one with a fraction is good for no other line.
func TestTsStamps_followTheClock(t *testing.T) {
	at := time.Date(2026, 12, 28, 9, 59, 59, 250_000_000, time.UTC)
	for _, test := range []struct{ format, first, half, next string }{
		{"%H:%M:%S", "09:59:59", "09:59:59", "10:00:00"},
		{"%.S", "59.250000", "59.750000", "00.250000"},
		{"%H", "09", "09", "10"},
	} {
		stamps := newTsStamps(test.format)
		for _, step := range []struct {
			after time.Duration
			want  string
		}{{0, test.first}, {500 * time.Millisecond, test.half}, {time.Second, test.next}, {0, test.first}} {
			if got := stamps.of(at.Add(step.after)); got != step.want {
				t.Errorf("%s after %v is %q, want %q", test.format, step.after, got, step.want)
			}
		}
	}
}
