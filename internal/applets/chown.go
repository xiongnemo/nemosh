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

	"golang.org/x/sys/windows"
)

// chown and chgrp, GNU's: `chown [-RhvcfHLP] [--reference=FILE] [OWNER][:[GROUP]] FILE...`. busybox-w32
// has neither. A file on Windows has an owner and a primary group, and these set them: root is the
// Administrators group, whose files `ls -l` shows as root's, this session's account is itself, and any
// other name is one Windows knows. Windows lets an ordinary session give a file only to itself, and one
// run as administrator to anyone; anything else is `Operation not permitted`. A file that is the
// OWNER's already is left as it is, which is what `chown -R "$USER" dir` in a script comes to.
type chownRun struct {
	ctx                                    context.Context
	name                                   string
	owner, group                           *windows.SID
	ownerName, groupName                   string
	recurse, link, verbose, changes, quiet bool
	stdout, stderr                         io.Writer
	failed                                 bool
}

func newChownApplet() Applet { return newOwnershipApplet("chown") }
func newChgrpApplet() Applet { return newOwnershipApplet("chgrp") }

func newOwnershipApplet(name string) Applet {
	return simpleApplet{name: name, runContext: func(ctx context.Context, args []string, _ io.Reader, stdout, stderr io.Writer) error {
		options, operands, err := parseAppletLongOptions(ctx, args, longNames(name)+" reference=\x01 dereference=\x02 preserve-root=\x03 no-preserve-root=\x04",
			"RhvcfHLP\x02\x03\x04", "\x01")
		if err != nil {
			return err
		}
		run := &chownRun{ctx: ctx, name: name, recurse: options.has('R'), link: options.last("h\x02") == 'h', verbose: options.has('v'),
			changes: options.has('c'), quiet: options.has('f'), stdout: stdout, stderr: stderr}
		view := ProcessViewFromContext(ctx)
		if options.has(1) {
			err = run.like(view, options.value(1))
		} else if len(operands) == 0 {
			return missingOperand()
		} else {
			err = run.named(operands[0])
			operands = operands[1:]
		}
		if err != nil {
			return err
		}
		if len(operands) == 0 {
			return missingOperand()
		}
		withOwnerPrivileges(func() {
			for _, operand := range operands {
				native, err := resolveHostPath(view, operand)
				if err != nil {
					run.fail(operand, err)
					continue
				}
				if run.recurse && options.last("\x03\x04") != 4 && isVolumeRoot(native) {
					run.fail(operand, errors.New("it is dangerous to operate recursively on a whole drive; --no-preserve-root does it all the same"))
					continue
				}
				run.change(native, operand, 0)
			}
		})
		if err := ctx.Err(); err != nil {
			return err
		}
		if run.failed {
			return ExitStatus(1)
		}
		return nil
	}}
}

// named reads OWNER, OWNER:GROUP, OWNER: -- its own group -- or :GROUP, and chgrp's GROUP.
func (r *chownRun) named(text string) error {
	owner, group, both := strings.Cut(text, ":")
	if r.name == "chgrp" {
		owner, group, both = "", text, true
	}
	if owner != "" {
		found, err := accountSID(owner, false)
		if err != nil {
			return fmt.Errorf("invalid user: '%s'", text)
		}
		r.owner, r.ownerName = found, owner
	}
	if both && group == "" && owner != "" {
		group = owner
	}
	if group != "" {
		found, err := accountSID(group, true)
		if err != nil {
			return fmt.Errorf("invalid group: '%s'", text)
		}
		r.group, r.groupName = found, group
	}
	return nil
}

// like takes the owner and group of --reference's file.
func (r *chownRun) like(view ProcessView, path string) error {
	native, err := resolveHostPath(view, path)
	if err != nil {
		return err
	}
	if _, err := os.Stat(native); err != nil {
		return cannotStat(path, err)
	}
	owner, group, err := ownershipOf(native, false)
	if err != nil {
		return operandFailure(path, err)
	}
	r.group, r.groupName = group, sidName(group)
	if r.name == "chown" {
		r.owner, r.ownerName = owner, sidName(owner)
	}
	return nil
}

// change gives one file to the owner and group, with -R after what a directory holds, as GNU's does. A link met on the
// way is passed over, and one named is followed but under -h.
func (r *chownRun) change(native, shown string, depth int) {
	if r.ctx.Err() != nil {
		return
	}
	info, err := os.Lstat(native)
	if err != nil {
		r.fail(shown, err)
		return
	}
	isLink := isSymbolicLink(info)
	if isLink && depth > 0 && !r.link {
		return
	}
	if isLink && !r.link {
		if info, err = os.Stat(native); err != nil {
			r.fail(shown, err)
			return
		}
	}
	if r.recurse && info.IsDir() && !(isLink && r.link) {
		entries, err := os.ReadDir(native)
		if err != nil {
			r.fail(shown, err)
		}
		for _, entry := range entries {
			r.change(filepath.Join(native, entry.Name()), joinOperand(shown, entry.Name()), depth+1)
		}
	}
	if err := r.give(native, shown); err != nil {
		r.fail(shown, err)
	}
}

func (r *chownRun) give(native, shown string) error {
	owner, group, err := ownershipOf(native, r.link)
	if err != nil {
		return err
	}
	var what windows.SECURITY_INFORMATION
	var before, after []string
	if r.owner != nil {
		before, after = append(before, sidName(owner)), append(after, r.ownerName)
		if !r.owner.Equals(owner) {
			what |= windows.OWNER_SECURITY_INFORMATION
		}
	}
	if r.group != nil {
		before, after = append(before, sidName(group)), append(after, r.groupName)
		if !r.group.Equals(group) {
			what |= windows.GROUP_SECURITY_INFORMATION
		}
	}
	kind := "ownership"
	if r.owner == nil {
		kind = "group"
	}
	if what == 0 {
		if r.verbose {
			fmt.Fprintf(r.stdout, "%s of '%s' retained as %s\n", kind, shown, strings.Join(before, ":"))
		}
		return nil
	}
	handle, err := openForOwner(native, r.link, windows.READ_CONTROL|windows.WRITE_OWNER)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(handle)
	if err := windows.SetSecurityInfo(handle, windows.SE_FILE_OBJECT, what, r.owner, r.group, nil, nil); err != nil {
		if errors.Is(err, windows.ERROR_INVALID_OWNER) || errors.Is(err, windows.ERROR_INVALID_PRIMARY_GROUP) || errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return errors.New("Operation not permitted")
		}
		return err
	}
	if r.verbose || r.changes {
		fmt.Fprintf(r.stdout, "changed %s of '%s' from %s to %s\n", kind, shown, strings.Join(before, ":"), strings.Join(after, ":"))
	}
	return nil
}

func (r *chownRun) fail(shown string, err error) {
	r.failed = true
	if !r.quiet {
		what := "changing ownership of"
		if r.name == "chgrp" {
			what = "changing group of"
		}
		if errors.Is(err, fs.ErrNotExist) {
			what = "cannot access"
		}
		fmt.Fprintf(r.stderr, "%s: %s '%s': %s\n", r.name, what, shown, causeText(err))
	}
}
