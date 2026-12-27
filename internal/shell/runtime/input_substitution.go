package runtime

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/xiongnemo/nemosh/internal/cancelio"
)

// `< <(command)` -- a process substitution that is the whole of an input redirection.
//
// No path is wanted there: the redirection opens the word and nothing else sees it. So the
// command writes into a pipe the redirection reads, and the two run at once, as in bash.
// Through the temporary file `<(command)` is as an argument, the reader waited for the command
// to end: `read -t 1 l < <(slow)` waited for slow, and `while read l; do ...; done < <(tail -f
// log)` never took its first turn.
//
// The command outlives its reader, as bash's does: `read l < <(echo a; tidy)` lets tidy finish,
// and one that writes on finds the pipe closed and ends there, as a pipeline's stage does. It is
// a goroutine of the shell where bash's is a process, so it cannot outlive the shell: see
// substitutionWait.

// inputSubstitution is the reading end of a `< <(cmd)`, for the redirection to take.
type inputSubstitution struct {
	reader *pipelineEndpoint
	taken  bool
	// settle keeps the command from ending with the construct it was made for, whose
	// interruption, until then, ends it too.
	settle func() bool
}

// abandon lets go of it as the construct ends: the reading end is the descriptor's to close,
// when a redirection took it, and closed here when one before it failed.
func (s *inputSubstitution) abandon() {
	s.settle()
	if !s.taken {
		_ = s.reader.Close()
	}
}

// streamedSubstitution is the script of an input redirection whose word is `<(cmd)` alone.
func (o redirectOperation) streamedSubstitution() *Script {
	if o.kind != redirectInput || len(o.operand.parts) != 1 || o.operand.parts[0].kind != wordPartProcessSubstitution {
		return nil
	}
	return o.operand.parts[0].script
}

// startInputSubstitution starts script writing into a new pipe and answers with its other end.
func (r *Runtime) startInputSubstitution(ctx context.Context, script Script, savedStatus int) (*inputSubstitution, error) {
	lifetime, cancel := context.WithCancelCause(context.WithoutCancel(ctx))
	child, err := r.subshellSnapshot(lifetime)
	if err != nil {
		cancel(nil)
		return nil, err
	}
	child.traceDepth++
	child.traceTurn = nil
	reader, writer, err := os.Pipe()
	if err != nil {
		child.jobScope.cancelAndDrain()
		_ = child.fds.closeAll()
		cancel(nil)
		return nil, err
	}
	readEnd, writeEnd := newPipelineEndpoints(reader, writer, nil, nil)
	if err := child.fds.bindOwnedWriter(1, writeEnd); err != nil {
		_ = readEnd.closeNow()
		child.jobScope.cancelAndDrain()
		_ = child.fds.closeAll()
		cancel(nil)
		return nil, err
	}
	child = child.withFDTable(child.fds)
	child.detach()
	child.traps = map[trapName]string{}
	settle := context.AfterFunc(ctx, func() { cancel(context.Cause(ctx)) })
	// A writer or a reader blocked in the pipe is let go of with the command.
	context.AfterFunc(lifetime, func() { _ = writeEnd.closeNow() })
	ended := r.substitutions.producing(cancel)
	go func() {
		defer ended()
		defer cancel(nil)
		stageCtx, stage, release := child.ownStage(lifetime, false)
		stage.guardedRun("running a process substitution", func() lineResult {
			defer cancelio.Pin(stageCtx)()
			stage.executeTypedScriptFrom(stageCtx, script, savedStatus)
			return lineResult{}
		})
		release()
		stage.jobScope.cancelAndDrain()
		_ = stage.fds.closeAll()
	}()
	made := &inputSubstitution{reader: readEnd, settle: settle}
	r.expansion.inputPipes = append(r.expansion.inputPipes, made)
	return made, nil
}

// streamRedirect starts the command of a `< <(cmd)`, answering false when it could not, said.
func (r *Runtime) streamRedirect(ctx context.Context, operation *redirectOperation, script Script, savedStatus int) bool {
	made, err := r.startInputSubstitution(ctx, script, savedStatus)
	if err != nil {
		fmt.Fprintf(r.streams.Stderr, "%sprocess substitution: %v\n", r.diagnosticPrefix(), err)
		return false
	}
	operation.input = made
	return true
}

// take is the reading end, the taker's to close.
func (s *inputSubstitution) take() *pipelineEndpoint {
	s.taken = true
	return s.reader
}

// producerGrace is how long the shell, ending, lets the commands of its `< <(cmd)`s go on.
const producerGrace = 200 * time.Millisecond

// substitutionWait is what the shell waits for before it ends: every `>(cmd)`, whose input has
// ended by then, and for a moment each `< <(cmd)`, which nothing reads by then. bash waits for
// neither and leaves both running. A `>(cmd)` is always waited for, so its output is all there;
// a `< <(cmd)` that is `sleep 100` or `tail -f` would keep the shell, so one still going after
// producerGrace is ended.
type substitutionWait struct {
	sync.WaitGroup
	mu        sync.Mutex
	producers map[int]context.CancelCauseFunc
	started   int
	// idle is closed when the last producer ends, while the shell waits for them.
	idle chan struct{}
}

// producing counts a `< <(cmd)` until the func it returns is called.
func (w *substitutionWait) producing(cancel context.CancelCauseFunc) func() {
	if w == nil {
		return func() {}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.started++
	number := w.started
	if w.producers == nil {
		w.producers = make(map[int]context.CancelCauseFunc)
	}
	w.producers[number] = cancel
	return func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		delete(w.producers, number)
		if len(w.producers) == 0 && w.idle != nil {
			close(w.idle)
			w.idle = nil
		}
	}
}

// finish waits as the shell ends.
func (w *substitutionWait) finish() {
	if w == nil {
		return
	}
	w.Wait()
	if w.producersEnd(producerGrace) {
		return
	}
	w.mu.Lock()
	for _, cancel := range w.producers {
		cancel(context.Canceled)
	}
	w.mu.Unlock()
	// A program is ended by its context's end, which takes it a moment; one that will not end
	// is not waited for.
	w.producersEnd(time.Second)
}

// producersEnd waits up to limit for every `< <(cmd)` to end, and reports whether they did.
func (w *substitutionWait) producersEnd(limit time.Duration) bool {
	w.mu.Lock()
	if len(w.producers) == 0 {
		w.mu.Unlock()
		return true
	}
	idle := make(chan struct{})
	w.idle = idle
	w.mu.Unlock()
	select {
	case <-idle:
		return true
	case <-time.After(limit):
		return false
	}
}
