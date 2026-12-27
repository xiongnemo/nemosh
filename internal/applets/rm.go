package applets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// rm is busybox's (coreutils/rm.c): `rm [-fiRrv] FILE...`, each FILE removed as libbb's
// remove_file removes it (libbb/remove_file.c). -R and -r remove a directory and what it holds,
// -v says `removed 'x'` and `removed directory: 'x'`, -i asks before each, and -f says nothing
// of a FILE that is not there; of -f and -i the later wins. A FILE whose last component is .
// or .. is refused.
//
// That refusal was missing, so `rm -rf ..` removed everything in the parent directory, where
// busybox answers `can't remove '.' or '..'` and touches nothing. -R, -i and -v were refused as
// invalid options.
//
// What cannot be written is asked about first, as busybox asks, when stdin is a terminal and
// -f was not given; otherwise it is removed, a read-only file too, as busybox-w32 removes one.
// A directory's contents are all tried even after one fails, and the directory is removed only
// if every one of them was, so one file in use yields one line and not a line per directory
// above it.
type rmRun struct {
	// applet names it in messages, rm unless mv is removing what it copied across volumes.
	applet                                 string
	force, interactive, recursive, verbose bool
	// directories is -d, GNU's: an empty directory goes without -r.
	directories bool
	// terminal is whether stdin is one, the condition for asking about what cannot be written.
	terminal       bool
	stdin          io.Reader
	stdout, stderr io.Writer
	failed         bool
}

func newRmApplet() Applet {
	return simpleApplet{name: "rm", runContext: func(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
		options, operands, err := parseAppletLongOptions(ctx, args, longNames("rm")+rmLongOnly, "fiIRrvd\x01\x02\x03", "")
		if err != nil {
			return err
		}
		last, err := rmPrompting(options)
		if err != nil {
			return err
		}
		run := &rmRun{force: last == 'f', interactive: last == 'i', recursive: options.has('R') || options.has('r'), directories: options.has('d'),
			verbose: options.has('v'), terminal: last != 'n' && inputIsTerminal(ctx, stdin), stdin: stdin, stdout: stdout, stderr: stderr}
		if len(operands) == 0 {
			// -f makes no operand at all acceptable, which is what `rm -f $unset` in a cleanup
			// script relies on.
			if run.force {
				return nil
			}
			return missingOperand()
		}
		if last == 'I' && !run.confirmOnce(len(operands)) {
			return nil
		}
		view := ProcessViewFromContext(ctx)
		for _, operand := range operands {
			if err := ctx.Err(); err != nil {
				return err
			}
			if base := lastPathComponent(operand); base == "." || base == ".." {
				run.fail(errors.New("cannot remove '.' or '..'"))
				continue
			}
			native, err := resolveHostPath(view, operand)
			if err != nil {
				run.fail(err)
				continue
			}
			if run.recursive && options.last("\x02\x03") != 3 && isVolumeRoot(native) {
				run.fail(fmt.Errorf("it is dangerous to operate recursively on '%s'; --no-preserve-root does it all the same", operand))
				continue
			}
			run.remove(native, operand)
		}
		if run.failed {
			return ExitStatus(1)
		}
		return nil
	}}
}

// confirmOnce is GNU's -I: before removing more than three FILEs, or removing recursively, it asks
// once, `rm: remove 4 arguments? `, and anything but yes removes nothing, status 0, as GNU's does.
// Fewer, not recursively, it asks nothing.
func (r *rmRun) confirmOnce(count int) bool {
	if count <= 3 && !r.recursive {
		return true
	}
	plural, recursively := "s", ""
	if count == 1 {
		plural = ""
	}
	if r.recursive {
		recursively = " recursively"
	}
	fmt.Fprintf(r.stderr, "rm: remove %d argument%s%s? ", count, plural, recursively)
	return askYes(r.stdin)
}

// remove is libbb's remove_file: it removes native, shown as display, and everything under it,
// and answers whether it did or was told not to.
func (r *rmRun) remove(native, display string) bool {
	// Lstat, so a symbolic link is removed and never followed: `rm -rf link-to-home` removes the
	// link.
	native = heldPath(native)
	info, err := rmLstat(native)
	if err != nil {
		if !isNotThere(err) {
			return r.fail(cannotStat(display, err))
		}
		if !r.force {
			return r.fail(cannotRemove(display, err))
		}
		return true
	}
	return r.removeEntry(native, display, info)
}

// removeEntry is remove for what info says native is: what Lstat said of an operand, or what a
// directory's listing said of an entry, which rm stat'd again and then, to be sure a file was
// no directory, a third time.
func (r *rmRun) removeEntry(native, display string, info os.FileInfo) bool {
	if !info.IsDir() {
		if r.interactive || !r.force && r.terminal && info.Mode()&os.ModeSymlink == 0 && !canWrite(native, info) {
			if !r.ask("remove '%s'? ", display) {
				return true
			}
		}
		if err := removeFile(native); err != nil {
			return r.fail(cannotRemove(display, err))
		}
		if r.verbose {
			fmt.Fprintf(r.stdout, "removed '%s'\n", display)
		}
		return true
	}
	// Without -r a directory is refused whether or not it is empty, and -f does not excuse it:
	// os.Remove would take an empty one, which made this shell more destructive than busybox.
	if !r.recursive && r.directories {
		return r.removeEmpty(native, display)
	}
	if !r.recursive {
		return r.fail(fmt.Errorf("'%s' is a directory", display))
	}
	if r.interactive || !r.force && r.terminal && !canWrite(native, info) {
		if !r.ask("descend into directory '%s'? ", display) {
			return true
		}
	}
	entries, err := os.ReadDir(native)
	if err != nil {
		return r.fail(cannotRemove(display, err))
	}
	removed := true
	for _, entry := range entries {
		path, shown := literalPath(filepath.Join(native, entry.Name())), joinOperand(display, entry.Name())
		// An entry gone or changed since it was listed is asked about as an operand is.
		if listed, err := entry.Info(); err == nil {
			removed = r.removeEntry(path, shown, listed) && removed
		} else {
			removed = r.remove(path, shown) && removed
		}
	}
	if r.interactive && !r.ask("remove directory '%s'? ", display) {
		return removed
	}
	if !removed {
		// Still here because of something already said above.
		return false
	}
	if err := removeDirectory(native); err != nil {
		return r.fail(cannotRemove(display, err))
	}
	if r.verbose {
		fmt.Fprintf(r.stdout, "removed directory: '%s'\n", display)
	}
	return true
}

// ask puts a question on stderr and reads the answer from stdin.
func (r *rmRun) ask(question, display string) bool {
	fmt.Fprintf(r.stderr, r.name()+": "+question, display)
	return askYes(r.stdin)
}

// fail names a failure and makes rm's status 1. It answers false, for a file not removed.
func (r *rmRun) fail(err error) bool {
	r.failed = true
	fmt.Fprintf(r.stderr, "%s: %v\n", r.name(), err)
	return false
}

// name is the applet the messages are from.
func (r *rmRun) name() string {
	if r.applet == "" {
		return "rm"
	}
	return r.applet
}

// rmLstat is how remove asks about an operand, which a test counts through.
var rmLstat = os.Lstat
