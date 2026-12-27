package runtime

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// The command a job runs, written back from what was parsed, as bash writes it: beside a job in bash
// mode and at a prompt, and what %NAME and %?TEXT find one by. busybox's script says nothing after
// `Running`, as nothing was said here anywhere.

// text is the job's command on one line, where bash writes a compound one over several.
func (j *jobRecord) text() string {
	if j.node == nil {
		return ""
	}
	return (&scriptPrinter{asWritten: true}).inline(j.node)
}

// jobReport is one job's line: busybox's, or where a command is shown, bash's in bash mode, with the
// status an `Exit N`, and an & after what is still running.
func (r *Runtime) jobReport(record *jobRecord, marker byte, long bool) (string, bool) {
	line, finished := jobLine(record, marker, long)
	if !r.BashMode() && !r.interactive.session {
		return line, finished
	}
	text := record.text()
	if !r.BashMode() {
		return strings.TrimSuffix(line, "\n") + text + "\n", finished
	}
	state, _ := jobCondition(record)
	if number, exited := strings.CutPrefix(state, "Done("); exited {
		state = "Exit " + strings.TrimSuffix(number, ")")
	}
	prefix := fmt.Sprintf("[%d]%c  ", record.id, marker)
	if long && record.pid != 0 {
		prefix += strconv.Itoa(record.pid) + " "
	}
	if !finished {
		text += " &"
	}
	return prefix + fmt.Sprintf("%-27s", state) + text + "\n", finished
}

// jobNamed is the one job whose command begins with name, or with a ? before it holds it; 0 for none,
// or for more than one.
func (s *jobScope) jobNamed(name string) jobID {
	within, anywhere := strings.CutPrefix(name, "?")
	found := jobID(0)
	for _, record := range s.snapshot() {
		text := record.text()
		if text == "" || within == "" || anywhere && !strings.Contains(text, within) || !anywhere && !strings.HasPrefix(text, within) {
			continue
		}
		if found != 0 {
			return 0
		}
		found = record.id
	}
	return found
}

// holdsExit is checkjobs: an exit at a prompt with jobs running lists them and does not end the session,
// but for one that follows it at once.
func (r *Runtime) holdsExit() bool {
	if !r.options.checkJobs || !r.interactive.session || r.subshellDepth > 0 || r.options.exitWarnedAt == r.interactive.linesRead-1 && r.options.exitWarnedAt > 0 {
		return false
	}
	running := slices.ContainsFunc(r.jobScope.snapshot(), func(record *jobRecord) bool {
		_, finished := jobCondition(record)
		return !finished
	})
	if !running {
		return false
	}
	r.options.exitWarnedAt = r.interactive.linesRead
	_, _ = io.WriteString(r.streams.Stderr, "There are running jobs.\n")
	r.jobs(nil)
	return true
}
