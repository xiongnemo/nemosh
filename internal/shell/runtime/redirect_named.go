package runtime

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Two things a redirection's descriptor can be besides a number written into the script.
//
// A duplication's source is a word, and POSIX expands it: `exec 3>log; fd=3; echo x >&$fd`
// writes to the log in busybox and bash. It was read as a number while the script was
// parsed, so `>&$fd` was a malformed redirection. It is kept as a word when it is not a
// plain number or `-`, and read once expanded. When `>&` has no number in front and the
// word is not a descriptor, both references take it as a file for stdout and stderr --
// `&>word` -- and so does this; with a number in front it is refused, as in both.
//
// `{name}>file` is bash's: the shell picks a free descriptor from 10 up, opens it, and
// puts its number in name. `exec {fd}>&-` closes it again. busybox has no form of it.

// namedDescriptorFloor is where bash starts looking for a descriptor to give a `{name}`.
const namedDescriptorFloor = 10

// isDescriptorName reports `{name}` as it stands in front of a redirection operator, or
// `{name[n]}`, an element: `exec {COPROC[1]}>&-` is how bash closes a coprocess's input.
func isDescriptorName(text string) bool {
	name, ok := strings.CutPrefix(text, "{")
	if !ok {
		return false
	}
	name, ok = strings.CutSuffix(name, "}")
	base, _, _ := descriptorElement(name)
	return ok && isVariableName(base)
}

// descriptorElement splits `name[n]` into the array and the index; a plain name has none.
func descriptorElement(name string) (string, int64, bool) {
	base, subscript, found := strings.Cut(name, "[")
	if !found {
		return name, 0, false
	}
	index, err := strconv.ParseInt(strings.TrimSuffix(subscript, "]"), 10, 64)
	if err != nil || !strings.HasSuffix(subscript, "]") || index < 0 {
		return "", 0, false
	}
	return base, index, true
}

// descriptorVariable is the number a `{name}` or `{name[n]}` holds.
func (r *Runtime) descriptorVariable(name string) string {
	base, index, element := descriptorElement(name)
	if !element {
		return r.vars[name]
	}
	value, _ := r.arrays.valueAt(base, index)
	return value
}

// splitDescriptorName separates `{name}` from the operator after it.
func splitDescriptorName(value string) (string, string) {
	if end := strings.IndexByte(value, '}'); end > 0 && isDescriptorName(value[:end+1]) {
		return value[1:end], value[end+1:]
	}
	return "", value
}

// resolveDuplication reads a duplication's source once its word is expanded, as a file
// redirection's word is and as busybox expands both: no field splitting and no pathname
// expansion, and "$@" joined. The word was split and globbed, so `>& 1*` duplicated the
// descriptor a file named 10 matched, and `>& $x` with a blank in x was ambiguous; busybox
// writes both streams to a file of that name.
func (r *Runtime) resolveDuplication(ctx context.Context, operation redirectOperation, savedStatus int) (redirectOperation, error) {
	word := strings.Join(r.expandingAssignment().expandWord(ctx, operation.operand, savedStatus), " ")
	if word == "" {
		return operation, errors.New("bad fd number")
	}
	resolved, _, err := parseDupRedirect(operation.target, word, word)
	if err != nil && operation.bothStreams {
		// Not a descriptor, and `>&` had no number in front: a file for both streams.
		return redirectOperation{kind: redirectOutput, target: 1, bothStreams: true, path: word}, nil
	}
	if err != nil {
		return operation, fmt.Errorf("%s: bad file descriptor", word)
	}
	resolved.name = operation.name
	return resolved, nil
}

// namedTarget is the descriptor a `{name}` redirection works on: for a close, the one name
// holds; otherwise the lowest free one from 10, which name is then set to.
func (r *Runtime) namedTarget(table *fdTable, operation redirectOperation) (int, error) {
	if operation.kind == redirectClose {
		fd, err := strconv.Atoi(r.descriptorVariable(operation.name))
		if err != nil {
			return 0, fmt.Errorf("%s: not a descriptor number", operation.name)
		}
		return fd, nil
	}
	fd := table.lowestFree(namedDescriptorFloor)
	if fd < 0 {
		return 0, fmt.Errorf("no descriptor free from %d to %d", namedDescriptorFloor, maxDescriptor)
	}
	if base, index, element := descriptorElement(operation.name); element {
		r.arrays.setElement(base, index, strconv.Itoa(fd))
		r.markVarMutation(base)
		return fd, nil
	}
	if status := r.assignVar(operation.name, strconv.Itoa(fd)); status != 0 {
		return 0, fmt.Errorf("%s: cannot be set", operation.name)
	}
	return fd, nil
}

// lowestFree is the lowest descriptor from floor up that nothing holds, or -1.
func (t *fdTable) lowestFree(floor int) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	for fd := floor; fd <= maxDescriptor; fd++ {
		if entry, held := t.entries[fd]; !held || entry == nil {
			return fd
		}
	}
	return -1
}

// keepNamed has a `{name}` redirection outlive the command it is on, as bash's does: `: {fd}>log`
// opens a log for the commands after it, and `: {fd}>&-` closes it. table is the command's own, and
// for exec's the shell's, which needs nothing. `shopt -s varredir_close` leaves it the command's.
func (r *Runtime) keepNamed(table *fdTable, operation redirectOperation) error {
	if table == r.fds || r.options.varRedirClose {
		return nil
	}
	if operation.kind == redirectClose {
		return r.fds.close(operation.target)
	}
	return r.fds.share(operation.target, table)
}

// share gives t the descriptor fd that from has, open until both have closed it.
func (t *fdTable) share(fd int, from *fdTable) error {
	entry, err := from.lookup(fd)
	if err != nil {
		return err
	}
	if err := entry.description.retain(); err != nil {
		return err
	}
	t.mu.Lock()
	previous := t.entries[fd]
	t.entries[fd] = &fdEntry{description: entry.description, capability: entry.capability}
	t.mu.Unlock()
	if previous != nil {
		return previous.description.release()
	}
	return nil
}
