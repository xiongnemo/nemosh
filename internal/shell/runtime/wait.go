package runtime

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// wait is POSIX `wait`, plus bash's `-n` (wait_next.go).
//
// With no operands it waits for every job and answers 0. With operands it waits for each in
// turn and answers the last one's status: `wait $a $b` is 4 in both references when b exits
// 4. It used to take exactly one operand, and refuse two with status 2.
//
// **An operand this shell does not know is 127.** POSIX says so for a process id -- one the
// shell does not know is treated as a process that exited 127 -- and both references answer
// `wait 99999` that way. For a job spec busybox says 2 and bash 127, and here the choice is
// made by `$!`: it *is* a job spec, so `wait $!` has to answer what `wait <pid>` answers
// everywhere else. That includes a job whose end `jobs` has already reported, which the shell
// no longer knows (POSIX 2.9.3). This used to be 2, "unknown or busy job", for both.
func (r *Runtime) wait(ctx context.Context, args []string) int {
	options, args, status := r.parseWaitOptions(args)
	if status != 0 {
		return status
	}
	r.startWaitVariable(ctx, options)
	if options.next {
		return r.waitNext(ctx, args, options)
	}
	if len(args) == 0 {
		return r.waitAll(ctx)
	}
	// A pid that is no child leaves the status as it was, 127 before any operand, as
	// busybox's waitcmd leaves its retval: `wait $! 99999` is $!'s status. It was 127.
	status = 127
	for _, operand := range args {
		if answer := r.waitOperand(ctx, operand, options); answer != waitNoChild {
			status = answer
		}
		if ctx.Err() != nil {
			return status
		}
	}
	return status
}

// waitNoChild is waitOperand's answer for a pid that names no child of this shell.
const waitNoChild = -1

func (r *Runtime) waitAll(ctx context.Context) int {
	records, ok := r.jobScope.claimAll()
	if !ok {
		fmt.Fprintln(r.streams.Stderr, r.diagnosticPrefix()+"wait: job is already being waited for")
		return 2
	}
	if err := r.throughSignals(ctx, func(ctx context.Context) error {
		_, err := waitJobs(ctx, records)
		return err
	}); err != nil {
		r.jobScope.releaseAll(records)
		return waitStatus(ctx, err)
	}
	// Silent about how each ended, as busybox's is: its waitcmd hands dowait no job to report
	// for, so `kill %1; wait` says nothing, where `wait %1` says Terminated. Each said its word.
	r.disposeCoprocs(records)
	r.jobScope.consumeAll(records)
	return 0
}

// waitOperand waits for one `%N` or process id, and answers its status.
func (r *Runtime) waitOperand(ctx context.Context, operand string, options waitOptions) int {
	id, status := r.waitTarget(operand)
	if status != 0 {
		return status
	}
	record, claimed := r.jobScope.claim(id)
	if !claimed {
		return r.unclaimable(operand, id)
	}
	if err := r.throughSignals(ctx, func(ctx context.Context) error {
		var err error
		status, err = waitJob(ctx, record)
		return err
	}); err != nil {
		r.jobScope.release(record)
		return waitStatus(ctx, err)
	}
	r.reportSignalled([]*jobRecord{record})
	r.disposeCoprocs([]*jobRecord{record})
	if !r.jobScope.consumeAll([]*jobRecord{record}) {
		return 2
	}
	r.noteWaited(options, record)
	return status
}

// waitTarget reads an operand as a job: its id, or the status to answer instead.
func (r *Runtime) waitTarget(operand string) (jobID, int) {
	if !strings.HasPrefix(operand, "%") {
		if pid, err := strconv.Atoi(operand); err == nil {
			// A job that is a process answers to its pid (job_process.go).
			if id, found := r.jobScope.lookupPID(pid); found {
				return id, 0
			}
			// Otherwise no number names a child of this shell, and busybox says nothing of
			// it; see wait. It said bash's `pid N is not a child of this shell`, which bash mode
			// says, the operand's status 127 as bash has it.
			if r.BashMode() {
				fmt.Fprintf(r.streams.Stderr, "%swait: pid %d is not a child of this shell\n", r.diagnosticPrefix(), pid)
				return 0, 127
			}
			return 0, waitNoChild
		}
		// As the ash family says it, and as exit and shift do here; it was bash's "`abc': not a
		// pid or valid job spec", status 1, which bash mode says.
		if r.BashMode() {
			fmt.Fprintf(r.streams.Stderr, "%swait: `%s': not a pid or valid job spec\n", r.diagnosticPrefix(), operand)
			return 0, 1
		}
		fmt.Fprintf(r.streams.Stderr, "%swait: Illegal number: %s\n", r.diagnosticPrefix(), operand)
		return 0, 2
	}
	// %%, %- and the rest; see job_spec.go. A spec that names no job is the 127 above.
	id := r.jobScope.resolveJobSpec(operand)
	if id == 0 {
		fmt.Fprintf(r.streams.Stderr, "%swait: %s\n", r.diagnosticPrefix(), noSuchJob(operand))
		return 0, 127
	}
	return id, 0
}

// unclaimable says why a job could not be waited for. Another `wait` holding it is a
// conflict, 2; not knowing it at all is the 127 above.
func (r *Runtime) unclaimable(operand string, id jobID) int {
	if _, known := r.jobScope.lookup(id); known {
		fmt.Fprintf(r.streams.Stderr, "%swait: %s: is already being waited for\n", r.diagnosticPrefix(), operand)
		return 2
	}
	fmt.Fprintf(r.streams.Stderr, "%swait: %s\n", r.diagnosticPrefix(), noSuchJob(operand))
	return 127
}

func waitJob(ctx context.Context, record *jobRecord) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	select {
	case <-record.done:
		return record.status, nil
	case <-ctx.Done():
		// Both, when it is the job's own end that ended the wait; see jobRecord.ended.
		select {
		case <-record.done:
			return record.status, nil
		default:
		}
		return 0, ctx.Err()
	}
}

func waitJobs(ctx context.Context, records []*jobRecord) ([]int, error) {
	statuses := make([]int, len(records))
	for index, record := range records {
		status, err := waitJob(ctx, record)
		if err != nil {
			return nil, err
		}
		statuses[index] = status
	}
	return statuses, nil
}
