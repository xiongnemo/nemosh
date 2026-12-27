package runtime

import (
	"time"

	"github.com/xiongnemo/nemosh/internal/applets"
)

// now is the time in the shell's zone, an exported TZ's or else Windows', for the prompt and the rest
// of what the shell writes itself.
func (r *Runtime) now() time.Time { return time.Now().In(applets.ZoneOf(*r)) }
