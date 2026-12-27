package applets

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

// The line drawn while a copy goes on is drawn once a second at most, over itself, and is as
// TestDd_progressSaysTheTotal lets it be on a machine slow enough to see one.
func TestDdProgress_drawsALineASecond(t *testing.T) {
	var line strings.Builder
	long := time.Now().Add(-3 * time.Second)
	progress := &ddProgress{stderr: &line, started: long, drawn: long}
	progress.note(1_500_000)
	progress.note(1_600_000)
	if !regexp.MustCompile(`^\r1500000 bytes \(1\.5 MB, 1\.4 MiB\) copied, [0-9]+ s, [0-9.]+ kB/s$`).MatchString(line.String()) {
		t.Errorf("it drew %q", line.String())
	}
}
