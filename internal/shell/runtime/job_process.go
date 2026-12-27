package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"sync/atomic"
)

// Background jobs as processes, docs/design/background-processes.md: a `cmd &` is this
// binary started as `nemosh --job <handle>`, given the job's state over an inherited pipe
// (job_state.go). `$!` is its pid; `wait` and `kill` take the pid as they take `%N`. The
// default since step five. NEMOSH_JOBS=goroutine is the way back, to the goroutine each
// job used to be: microseconds to start rather than milliseconds, at the price of `$!`
// being `%N`.
//
// Signals, and the Job Object KILL ends, are job_process_signal.go.

// processJobsAllowed is set by a binary that answers `--job`: cmd/nemosh, and the tests'
// TestMain. Anything else that links this package -- another package's tests -- would start
// a job as a copy of itself that does not know the argument, so its jobs stay goroutines.
var processJobsAllowed atomic.Bool

// AllowJobProcesses says this binary is one a job can be: it runs `--job <handle>` as
// RunJob. cmd/nemosh calls it before anything else.
func AllowJobProcesses() {
	processJobsAllowed.Store(true)
}

// processJobsEnabled reports whether this shell's jobs are processes: the binary can be one,
// NEMOSH_JOBS does not ask for goroutines, and the applets are the ones a child of this
// binary would have. A runtime given its own registry -- a test's applet that answers over
// a channel -- cannot be reproduced in another process, so its jobs stay goroutines.
func (r *Runtime) processJobsEnabled() bool {
	value, _ := r.env.LookupEnv("NEMOSH_JOBS")
	return processJobsAllowed.Load() && jobsAreProcesses(value) && r.registry.IsDefault()
}

// jobsAreProcesses is the launcher NEMOSH_JOBS names: goroutines for "goroutine", and
// processes otherwise, unset included.
func jobsAreProcesses(value string) bool {
	return value != "goroutine"
}

// jobExecutable is the program a job process runs: this binary. A variable so a test,
// whose binary is not nemosh, can point it at one that is.
var jobExecutable = os.Executable

// launchProcessJob starts node as a job process and records it, written the command as it was given:
// node is without the parentheses of a subshell, which the process is.
func (r Runtime) launchProcessJob(node, written programNode) lineResult {
	state := r.captureJobState(node)
	// The job's own first line, where `$LINENO` counts from; the shell's current line is
	// the command before it.
	if line := firstCommandLine(node); line > 0 {
		state.Line = line
	}
	// A job starts with the traps jobTraps gives it, as the goroutine's worker does.
	traps, listed := r.jobTraps()
	state.Traps, state.ListedTraps = map[string]string{}, map[string]string{}
	for name, action := range traps {
		state.Traps[string(name)] = action
	}
	for name, action := range listed {
		state.ListedTraps[string(name)] = action
	}
	executable, err := jobExecutable()
	if err != nil {
		return r.jobLaunchFailure(err)
	}
	// Under the scope's context, so a scope that is torn down -- an interrupt, or a command
	// substitution ending with a job still running -- ends its process as it ends a goroutine.
	// A subshell that ends lets its jobs run on (letRun), and the root scope is not cancelled
	// when the shell exits, so a job started at the top can outlive it, as both references'
	// jobs do.
	command := exec.CommandContext(r.jobScope.ctx, executable)
	prepareJobCommand(command)
	tree := &jobTree{}
	command.Cancel = func() error { return tree.kill(command.Process, 9) }
	handoff, descriptors, err := r.handOffDescriptors(command)
	if err != nil {
		return r.jobLaunchFailure(err)
	}
	state.Descriptors = descriptors
	sender, control, err := handoff.control()
	if err != nil {
		return r.jobLaunchFailure(errors.Join(err, handoff.abandon()))
	}
	state.Control = control
	if err := r.startJobProcess(command, handoff, executable, state); err != nil {
		sender.close()
		return r.jobLaunchFailure(errors.Join(err, handoff.abandon()))
	}
	tree.attach(command.Process.Pid)
	record, err := r.jobScope.registerCancellable(func() { _ = tree.kill(command.Process, 9) })
	if err != nil {
		_ = tree.kill(command.Process, 9)
		go func() { _ = command.Wait(); _ = handoff.finish(); tree.close(); sender.close() }()
		return r.jobLaunchFailure(err)
	}
	record.pid, record.deliver, record.ended, record.node = command.Process.Pid, sender.send, r.signals.childEnded, written
	r.vars["!"] = strconv.Itoa(record.pid)
	r.markVarMutation("!")
	if r.announcesJobs() {
		fmt.Fprintf(r.streams.Stderr, "[%d] %d\n", record.id, record.pid)
	}
	go func() {
		status, signal := jobOutcome(command, command.Wait())
		tree.close()
		sender.close()
		if signal != 0 {
			r.jobScope.noteExitSignal(record, signal)
		}
		if err := handoff.finish(); err != nil && status == 0 {
			fmt.Fprintf(r.streams.Stderr, "%s%v\n", r.diagnosticPrefix(), err)
			status = 1
		}
		r.jobScope.complete(record, status)
	}()
	return lineResult{}
}

// startJobProcess starts command as `nemosh --job <handle>`, the handle an inherited pipe
// the state is then written to.
func (r *Runtime) startJobProcess(command *exec.Cmd, handoff *jobHandoff, executable string, state jobState) error {
	data := encodeJobState(state)
	reader, writer, err := os.Pipe()
	if err != nil {
		return err
	}
	handoff.given = append(handoff.given, reader.Close)
	argument, err := handoff.give(reader)
	if err != nil {
		return errors.Join(err, writer.Close())
	}
	command.Args = []string{executable, "--job", argument}
	command.Env = r.env.Environ()
	if directory, err := r.nativeWorkingDirectory(); err == nil {
		command.Dir = directory
	}
	if err := command.Start(); err != nil {
		return errors.Join(err, writer.Close())
	}
	if err := handoff.started(); err != nil {
		fmt.Fprintf(r.streams.Stderr, "%s%v\n", r.diagnosticPrefix(), err)
	}
	r.jobScope.supervisor.handOff(func() {
		_, _ = writer.Write(data)
		_ = writer.Close()
	})
	return nil
}

// lookupPID finds the job whose process this is, for a `wait` or `kill` given a pid.
func (s *jobScope) lookupPID(pid int) (jobID, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, record := range s.records {
		if record.pid != 0 && record.pid == pid {
			return id, true
		}
	}
	return 0, false
}

func (r *Runtime) jobLaunchFailure(err error) lineResult {
	fmt.Fprintf(r.streams.Stderr, "%sstarting a background job: %v\n", r.diagnosticPrefix(), err)
	return lineResult{status: 1}
}

// jobExitStatus reads a Windows exit code as a shell status, as busybox-w32's
// exit_code_to_wait_status reads one (win32/process.c): 128+n for a code that says signal n
// ended the process, and the low byte otherwise -- but 255 where that byte is 0 and the code
// is not, which the low byte alone took for success.
func jobExitStatus(code uint32) int {
	if signal := exitCodeSignal(code); signal != 0 {
		return 128 + signal
	}
	if code != 0 && code&0xff == 0 {
		return 255
	}
	return int(code & 0xff)
}

// exitCodeSignal is the signal a Windows exit code says ended its process, or 0. The signal in
// the top byte and nothing below it, `n << 24`, is how busybox's kill and proc.Terminate end a
// process, for a signal busybox-w32 has a name for; an access violation is SEGV's and a
// console's Ctrl-C exit INT's, as busybox reads them.
func exitCodeSignal(code uint32) int {
	switch {
	case code == 0xc0000005:
		return 11
	case code == 0xc000013a:
		return 2
	case code&0xffffff == 0 && windowsSignals(code>>24):
		return int(code >> 24)
	}
	return 0
}

// windowsSignals are the signals busybox-w32 names, HUP to TERM and Windows' ABRT, 22, and the
// three of ours that end what has no trap for them, USR1, USR2 and ALRM.
func windowsSignals(key uint32) bool {
	switch key {
	case 1, 2, 3, 4, 8, 9, 10, 11, 12, 13, 14, 15, 22:
		return true
	}
	return false
}

// JobStateFile is the child's end of the state pipe, from the argument after --job.
func JobStateFile(argument string) (*os.File, error) {
	return inheritedFile(argument, "job-state")
}

// RunJob is the child's side, `nemosh --job`: the state read, the job run, its status.
func (r *Runtime) RunJob(ctx context.Context, data []byte) int {
	state, err := decodeJobState(data)
	if err != nil {
		fmt.Fprintf(r.streams.Stderr, "%sjob state: %v\n", r.diagnosticPrefix(), err)
		return 2
	}
	ctx, end := context.WithCancelCause(ctx)
	defer end(nil)
	program, err := r.restoreJobState(ctx, state)
	if err == nil {
		err = r.bindJobDescriptors(state.Descriptors)
	}
	var control *os.File
	if err == nil && state.Control != "" {
		control, err = inheritedFile(state.Control, "job-control")
	}
	if err != nil {
		fmt.Fprintf(r.streams.Stderr, "%sjob: %v\n", r.diagnosticPrefix(), err)
		return 2
	}
	if control != nil {
		go r.receiveSignals(control, end)
	}
	defer r.signals.listen(endedBy(end))()
	job := *r
	job.jobTop = true
	if job.ownStandardStreams(); redirectedWhole(program) {
		job.jobTable = job.fds
	}
	status, _ := job.executePrepared(ctx, program)
	status = r.CloseBatch(status)
	if signal, ok := errors.AsType[jobSignal](context.Cause(ctx)); ok {
		endBySignal(int(signal))
	}
	return status
}

// firstCommandLine is the source line of the first command in node, or 0 when it has none
// the parser numbered.
func firstCommandLine(node programNode) int {
	switch value := node.(type) {
	case listNode:
		for _, item := range value.value.items {
			for _, pipeline := range item.value.pipelines {
				for _, command := range pipeline.commands {
					if line := firstLineOfCommand(command); line > 0 {
						return line
					}
				}
			}
		}
	case backgroundNode:
		return firstCommandLine(value.value)
	case loopNode:
		return value.line
	case caseNode:
		return value.line
	case ifNode:
		return firstCommandLine(listNode{value: value.condition})
	}
	return 0
}

func firstLineOfCommand(command commandNode) int {
	switch value := command.(type) {
	case simpleCommand:
		return value.line
	case braceGroup:
		if len(value.body.program) > 0 {
			return firstCommandLine(value.body.program[0])
		}
	case subshellCommand:
		if len(value.body.program) > 0 {
			return firstCommandLine(value.body.program[0])
		}
	}
	return 0
}
