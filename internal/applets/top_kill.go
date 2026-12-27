package applets

import (
	"fmt"
	"strings"

	"github.com/rivo/tview"

	"github.com/xiongnemo/nemosh/internal/proc"
)

// topTargets are the rows a kill or a change of priority is for: every one tagged with space, as
// htop has it, or else the one the cursor is on. A process shown a row a thread is one target.
func topTargets(rows []topRow, selected int) []topRow {
	var tagged, under []topRow
	seen := map[int]bool{}
	for _, row := range rows {
		if seen[row.Process.PID] {
			continue
		}
		seen[row.Process.PID] = true
		if row.Tagged {
			tagged = append(tagged, row)
		}
		if row.Process.PID == selected {
			under = append(under, row)
		}
	}
	if len(tagged) > 0 {
		return tagged
	}
	return under
}

// topKillQuestion names what is about to be ended, as many as a question can hold.
func topKillQuestion(targets []topRow) string {
	const most = 6
	what := fmt.Sprintf("Terminate %s (pid %d)?", targets[0].Process.Name, targets[0].Process.PID)
	if len(targets) > 1 {
		var names strings.Builder
		for index, row := range targets {
			if index == most {
				fmt.Fprintf(&names, "\nand %d more", len(targets)-most)
				break
			}
			fmt.Fprintf(&names, "\n%s (pid %d)", row.Process.Name, row.Process.PID)
		}
		what = fmt.Sprintf("Terminate the %d tagged processes?\n%s", len(targets), names.String())
	}
	return what + "\n\nWindows has no gentle signal: the process gets\nno chance to close handles or remove lock files."
}

// confirmKill asks before terminating, because on Windows there is no gentler option.
//
// TerminateProcess gives the target no chance to close a handle or remove a lock file -- the same
// thing `kill` in this shell already documents. A monitor that did that on one keypress would be
// a trap, so the modal names the process, or each of those tagged.
func (v *topView) confirmKill() {
	v.rememberSelection()
	targets := topTargets(v.rows, v.session.model.Selected)
	if len(targets) == 0 {
		return
	}
	modal := tview.NewModal().SetText(topKillQuestion(targets)).AddButtons([]string{"Cancel", "Terminate"})
	modal.SetDoneFunc(func(index int, label string) {
		v.prompting = false
		if label == "Terminate" {
			v.eachTarget(targets, "terminated", func(row topRow) (string, error) {
				err := proc.Terminate(row.Process.PID, 15)
				if err == nil {
					delete(v.session.model.Tagged, row.Process.PID)
				}
				return fmt.Sprintf("terminated %d", row.Process.PID), err
			})
		}
		v.application.SetRoot(v.root, true)
		v.refresh()
	})
	// The modal owns the keyboard too, and for the sharper version of the same reason: without
	// this, the `k` that opened it would be read again as another kill.
	v.prompting = true
	v.application.SetRoot(modal, true)
}

// eachTarget does something to every target and says on the status line how it went: the last
// failure, or what was done, which for one alone is do's own words.
func (v *topView) eachTarget(targets []topRow, did string, do func(topRow) (string, error)) {
	done, said := 0, ""
	var failure error
	for _, row := range targets {
		if words, err := do(row); err != nil {
			failure = err
		} else {
			done, said = done+1, words
		}
	}
	switch {
	case failure != nil && len(targets) > 1:
		said = fmt.Sprintf("[red]%v[white]; %s %d of %d", failure, did, done, len(targets))
	case failure != nil:
		// `cannot signal pid N: why`, which names the pid itself.
		said = fmt.Sprintf("[red]%v", failure)
	case done > 1:
		said = fmt.Sprintf("[green]%s %d processes", did, done)
	default:
		said = "[green]" + said
	}
	v.status.SetText(said)
}

// adjustPriority moves the targets one step along the priority ladder.
//
// One step, because that is what F7 and F8 mean in htop. The result goes to the status line either
// way: most processes on a Windows machine cannot be opened for this at all -- they belong to
// SYSTEM or to another user -- and a keypress that silently does nothing is the failure this whole
// applet is written against.
func (v *topView) adjustPriority(step int) {
	v.rememberSelection()
	targets := topTargets(v.rows, v.session.model.Selected)
	if len(targets) == 0 {
		return
	}
	v.eachTarget(targets, "changed", func(row topRow) (string, error) {
		name, err := proc.AdjustPriority(row.Process.PID, step)
		return fmt.Sprintf("%s (pid %d) is now %s", row.Process.Name, row.Process.PID, name), err
	})
	v.refresh()
}
