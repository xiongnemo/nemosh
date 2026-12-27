package runtime

import (
	"os"

	"golang.org/x/sys/windows"
)

// A job process's own standard output and error, which it is given open and must give up when what it
// runs writes elsewhere. The forked shell both references run `server >log 2>&1 &` in replaces its
// descriptors, and the pipe the script writes to ends with the script. Here a command's redirections are
// made on a copy of the table, the shell's own kept for what comes after it, and the pipe stayed open for
// as long as the server ran: `x=$(sh -c 'server >log 2>&1 &')` waited for it.
//
// Only a command that is the whole of the job has nothing after it, so only its redirections are the job's.

// standardHandle is one of the process's standard streams, closed and forgotten together: what is written
// to a number the system has given to another file since would go there.
type standardHandle struct {
	file  *os.File
	which uint32
}

func (h standardHandle) Close() error {
	_ = windows.SetStdHandle(h.which, 0)
	return h.file.Close()
}

// ownStandardStreams has the job's table close standard output and error when nothing in it is either.
func (r *Runtime) ownStandardStreams() {
	for fd, which := range map[int]uint32{1: windows.STD_OUTPUT_HANDLE, 2: windows.STD_ERROR_HANDLE} {
		entry, err := r.fds.lookup(fd)
		if err != nil || entry.description.closer != nil {
			continue
		}
		if file, ok := nativeWriter(entry.description.writer).(*os.File); ok {
			entry.description.closer = standardHandle{file: file, which: which}
		}
	}
}

// redirectedWhole is whether the job is one command with redirections of its own, a compound one or a
// simple one.
func redirectedWhole(job Script) bool {
	if len(job.program) != 1 {
		return false
	}
	value, ok := job.program[0].(listNode)
	if !ok || len(value.value.items) != 1 || len(value.value.items[0].value.pipelines) != 1 {
		return false
	}
	pipeline := value.value.items[0].value.pipelines[0]
	if len(pipeline.commands) != 1 || pipeline.timed != "" {
		return false
	}
	switch command := pipeline.commands[0].(type) {
	case simpleCommand:
		return len(command.redirects) > 0
	case braceGroup:
		return len(command.redirects) > 0
	case subshellCommand:
		return len(command.redirects) > 0
	}
	return false
}

// takeJobRedirects makes the job's descriptors those table has, when table is what the redirections of the
// job's one command made. It is asked once: what the command runs has redirections of its own.
func (r *Runtime) takeJobRedirects(table *fdTable) {
	if r.jobTable == nil || r.jobTable != r.fds {
		return
	}
	r.jobTable = nil
	for _, fd := range table.numbers() {
		entry, err := table.lookup(fd)
		if err != nil {
			_ = r.fds.close(fd)
			continue
		}
		if own, err := r.fds.lookup(fd); err == nil && own.description == entry.description {
			continue
		}
		if entry.description.retain() == nil {
			_ = r.fds.rebind(fd, &fdEntry{description: entry.description, capability: entry.capability})
		}
	}
}
