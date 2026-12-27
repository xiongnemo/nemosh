package applets

import (
	"strings"
	"testing"

	"github.com/xiongnemo/nemosh/internal/proc"
)

// F9, F7 and F8 are for the tagged processes, or the one the cursor is on when none is, as htop's.
// Only the choice and the question are asked for here: nothing is ended.
func TestTopTargets_areTheTaggedOrTheSelected(t *testing.T) {
	row := func(pid int, name string, tagged bool) topRow {
		return topRow{Process: proc.Process{PID: pid, Name: name}, Tagged: tagged}
	}
	rows := []topRow{row(4, "a.exe", false), row(8, "b.exe", true), row(8, "b.exe", true), row(12, "c.exe", false), row(16, "d.exe", true)}
	if got := topTargets(rows, 12); len(got) != 2 || got[0].Process.PID != 8 || got[1].Process.PID != 16 {
		t.Errorf("tagged: %v", got)
	}
	if got := topTargets(rows[3:4], 12); len(got) != 1 || got[0].Process.PID != 12 {
		t.Errorf("selected: %v", got)
	}
	if got := topTargets(rows[:1], 12); len(got) != 0 {
		t.Errorf("neither: %v", got)
	}

	if got := topKillQuestion(topTargets(rows, 12)); !strings.HasPrefix(got, "Terminate the 2 tagged processes?\n\nb.exe (pid 8)\nd.exe (pid 16)\n\nWindows has no gentle signal") {
		t.Errorf("asked %q", got)
	}
	if got := topKillQuestion(rows[:1]); !strings.HasPrefix(got, "Terminate a.exe (pid 4)?\n\nWindows") {
		t.Errorf("asked %q", got)
	}
	var many []topRow
	for pid := 4; pid <= 40; pid += 4 {
		many = append(many, row(pid, "x", true))
	}
	if got := topKillQuestion(many); !strings.Contains(got, "x (pid 24)\nand 4 more\n") || strings.Contains(got, "pid 28") {
		t.Errorf("asked %q", got)
	}
}
