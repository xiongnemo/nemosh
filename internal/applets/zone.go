package applets

import (
	"context"
	"time"

	"github.com/xiongnemo/nemosh/internal/timezone"
)

// zoneOf is the time zone a process whose environment view is lives in: TZ's, as `TZ=Asia/Tokyo date`
// asks, and otherwise Windows'. Every applet that writes a time, or reads one with no zone in it, asks
// here; TZ was not looked at, since Go on Windows does not.
func zoneOf(view ProcessView) *time.Location { return timezone.Of(view.LookupEnv) }

// ZoneOf is zoneOf for the shell, whose prompt and history write times.
func ZoneOf(view ProcessView) *time.Location { return zoneOf(view) }

// nowIn is the time, in the zone of the applet run under ctx.
func nowIn(ctx context.Context) time.Time {
	return time.Now().In(zoneOf(ProcessViewFromContext(ctx)))
}

// inZone is when in zone, or in Windows' for a nil one.
func inZone(when time.Time, zone *time.Location) time.Time {
	if zone == nil {
		zone = time.Local
	}
	return when.In(zone)
}
