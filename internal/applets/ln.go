package applets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ln is busybox-w32's (coreutils/ln.c): `[-sfnbv] [-S SUF] [-T] TARGET... LINK|DIR`.
//
// It took -s alone and exactly two operands, so `ln -sf target link` -- the way a script
// replaces a link -- failed on the option, and so did `ln -f a b`, `ln a b dir` and `ln
// dir/file`. What busybox does, measured:
//
//   - one operand links it into the working directory under its last component;
//   - several operands, or a last operand that is a directory, link each into that
//     directory under its own last component;
//   - -f removes a link name that is there, -b renames it to NAME~ first (-S sets the
//     suffix), -v says `'link' -> 'target'` for each;
//   - -n does not follow a last operand that is a symbolic link to a directory, and -T
//     takes the last operand as the link name whatever it is, and at most two operands;
//   - a target that cannot be linked is named and the rest are still linked, status 1.
//
// GNU's are taken as well: -t DIR, -i, -r, a symbolic link that holds the way from it to its target,
// -L, a hard link to what a symbolic link names, -P, to the link, which is what is done anyway,
// --backup=CONTROL, and the long names.
func newLnApplet() Applet {
	return simpleApplet{name: "ln", runContext: func(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
		options, operands, err := parseAppletLongOptions(ctx, args, longNames("ln"), "sfnbvTirLP", "St")
		if err != nil {
			return err
		}
		view := ProcessViewFromContext(ctx)
		backup, err := backupFrom(view, options, options.value('b'))
		if err != nil {
			return err
		}
		if len(operands) == 0 {
			return missingOperand()
		}
		if options.has('T') && len(operands) > 2 {
			return errors.New("-T accepts 2 args max")
		}
		if options.has('T') && options.has('t') {
			return errors.New("-t and -T cannot both be given")
		}
		if options.has('r') && !options.has('s') {
			return errors.New("-r is for a symbolic link, -s")
		}
		last := operands[len(operands)-1]
		targets := operands[:len(operands)-1]
		switch {
		case options.has('t'):
			targets, last = operands, options.value('t')
		case len(operands) == 1:
			targets, last = operands, lastPathComponent(operands[0])
		}
		request := lnRequest{view: view, options: options, stdout: stdout, stdin: stdin, stderr: stderr, backup: backup}
		if directory, err := request.isDirectory(last); err != nil {
			return err
		} else if !directory && options.has('t') {
			return fmt.Errorf("target '%s' is not a directory", last)
		}
		failed := false
		for _, target := range targets {
			if err := request.link(target, last); err != nil {
				if len(targets) == 1 || !reportOperand(ctx, err) {
					return err
				}
				failed = true
			}
		}
		if failed {
			return ExitStatus(1)
		}
		return nil
	}}
}

type lnRequest struct {
	view           ProcessView
	options        appletOptions
	stdin          io.Reader
	stdout, stderr io.Writer
	backup         backupPlan
}

// link makes one link to target, named last or, when last is a directory, named for target
// inside it.
func (r lnRequest) link(target, last string) error {
	name := last
	directory, err := r.isDirectory(last)
	if err != nil {
		return err
	}
	if directory {
		if r.options.has('T') {
			return fmt.Errorf("'%s' is a directory", last)
		}
		name = strings.TrimRight(last, `/\`) + "/" + lastPathComponent(target)
	}
	host, err := resolveHostPath(r.view, name)
	if err != nil {
		return err
	}
	// An empty NAME names nothing, ENOENT as link(2) has it; Windows asks for the privilege to
	// make a symbolic link before it looks at the name.
	if host == "" {
		return operandFailure(name, fs.ErrNotExist)
	}
	targetHost, err := resolveHostPath(r.view, target)
	if err != nil {
		return err
	}
	symbolic := r.options.has('s')
	if !symbolic {
		// A hard link needs a target that is there, or a symbolic link that is, dangling or not.
		if _, err := os.Lstat(targetHost); err != nil {
			return operandFailure(target, err)
		}
		if r.options.last("LP") == 'L' {
			if targetHost, err = FollowLinks(targetHost); err != nil {
				return operandFailure(target, err)
			}
		}
	}
	if r.options.has('r') {
		if target, err = relativeTarget(host, targetHost); err != nil {
			return operandFailure(name, err)
		}
	}
	if r.options.last("if") == 'i' {
		if _, err := os.Lstat(host); err == nil {
			fmt.Fprintf(r.stderr, "ln: replace '%s'? ", name)
			if !askYes(r.stdin) {
				return ErrExitFalse
			}
		}
	}
	backedUp, err := r.clearName(targetHost, host, name)
	if err != nil {
		return err
	}
	if r.options.has('v') {
		fmt.Fprintf(r.stdout, "'%s' -> '%s'%s\n", name, target, backupNote(backedUp))
	}
	if symbolic {
		// A symbolic link holds its target as written, to be read from where the link is.
		if err = os.Symlink(target, host); err != nil {
			err = symlinkFailure(host, err)
		}
	} else {
		err = os.Link(targetHost, host)
	}
	if err != nil {
		return operandFailure(name, err)
	}
	return nil
}

// symlinkFailure is why a symbolic link could not be made, as busybox says it: a NAME that is
// there is `File exists`, and one in a directory that is not is `No such file or directory`.
// Go's Symlink on Windows tries again without the unprivileged flag after any failure, so both
// came back as the privilege that second try lacked, "Permission denied".
func symlinkFailure(host string, err error) error {
	if _, statErr := os.Lstat(host); statErr == nil {
		return fs.ErrExist
	}
	if _, statErr := os.Stat(filepath.Dir(host)); errors.Is(statErr, fs.ErrNotExist) {
		return fs.ErrNotExist
	}
	return err
}

// clearName makes way for the link under -b, -f or -i, as busybox does for the first two: -b renames
// what is there to its backup, and the others remove it. Nothing being there is no failure.
func (r lnRequest) clearName(targetHost, host, name string) (string, error) {
	if r.backup.method != 0 {
		source := targetHost
		if r.options.has('s') || !sameName(targetHost, host) {
			// Nor is a name that is already a link to the target the target itself.
			source = ""
		}
		return r.backup.take(source, pathOperand{host: host, operand: name})
	}
	if r.options.has('f') || r.options.has('i') {
		os.Remove(host)
	}
	return "", nil
}

// relativeTarget is the way from the directory link is in to target, both with their links followed as
// far as they are there, as GNU's -r makes it.
func relativeTarget(link, target string) (string, error) {
	directory, err := realpathMissing(filepath.Dir(link))
	if err != nil {
		return "", err
	}
	resolved, err := realpathMissing(target)
	if err != nil {
		return "", err
	}
	way, err := filepath.Rel(filepath.FromSlash(directory), filepath.FromSlash(resolved))
	return filepath.ToSlash(way), err
}

// isDirectory reports whether the last operand is a directory to link into. A symbolic link to
// one counts unless -n or -T says to take the link itself.
func (r lnRequest) isDirectory(last string) (bool, error) {
	host, err := resolveHostPath(r.view, last)
	if err != nil {
		return false, err
	}
	stat := os.Stat
	if r.options.has('n') || r.options.has('T') {
		stat = os.Lstat
	}
	info, err := stat(host)
	return err == nil && info.IsDir(), nil
}

// lastPathComponent is an operand's last component, trailing separators dropped, as busybox's
// bb_get_last_path_component_strip has it: `dir/file` and `dir/file/` are both file.
func lastPathComponent(operand string) string {
	trimmed := strings.TrimRight(operand, `/\`)
	if trimmed == "" {
		return operand
	}
	return trimmed[strings.LastIndexAny(trimmed, `/\`)+1:]
}
