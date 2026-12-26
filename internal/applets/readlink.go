package applets

import (
	"context"
	"fmt"
	"io"
	"os"
)

// readlink is busybox's (coreutils/readlink.c), with GNU's -e, -m, -z and several FILEs:
// `readlink [-femnvsqz] FILE...` prints what the
// symbolic link FILE points at. -f prints FILE's canonical path instead, as realpath does, with
// every link in it followed, and FILE itself need not be there so long as its directory is. -n
// leaves the newline off. A failure says nothing and answers 1, as busybox's does unless -v asks
// it why; -s and -q ask for the quiet that is already the default.
//
// -f was refused, and `readlink -f "$0"` is how a script commonly finds its own directory, so
// such a script ended at its first line.
func newReadlinkApplet() Applet {
	return simpleApplet{name: "readlink", runContext: func(ctx context.Context, args []string, _ io.Reader, stdout, stderr io.Writer) error {
		options, paths, err := parseAppletLongOptions(ctx, args, longNames("readlink"), "nfvsqemz", "")
		if err != nil {
			return err
		}
		if len(paths) == 0 {
			return missingOperand()
		}
		view := ProcessViewFromContext(ctx)
		end := lineEnd(options.has('z'))
		// One FILE's end may be left off, not the ends that keep several apart, as GNU's has it.
		if options.has('n') && len(paths) == 1 {
			end = ""
		}
		canonical := options.last("fem")
		failed := false
		for _, path := range paths {
			target, err := readlinkOne(view, path, canonical)
			if err != nil {
				failed = true
				if options.last("vsq") == 'v' {
					what := "cannot read link: "
					if canonical != 0 {
						what = ""
					}
					fmt.Fprintf(stderr, "readlink: %s: %s%s\n", path, what, causeText(err))
				}
				continue
			}
			if _, err := io.WriteString(stdout, target+end); err != nil {
				return err
			}
		}
		if failed {
			return ErrExitFalse
		}
		return nil
	}}
}

// readlinkOne is what readlink prints for one FILE: where the link points, or the whole path with
// every link followed, whose last component need not be there under -f, any need not under -m and
// all must be under -e. -e and -m are GNU's, and realpath's.
func readlinkOne(view ProcessView, path string, canonical byte) (string, error) {
	switch canonical {
	case 0:
		return readLink(view, path)
	case 'f':
		return canonicalPath(view, path)
	}
	resolved, err := ResolveProcessPath(view, currentIfEmpty(path))
	if err != nil {
		return "", err
	}
	if resolved.Device {
		return canonicalPath(view, path)
	}
	run := realpathRun{view: view, existing: canonical == 'e', missing: canonical == 'm'}
	native, err := run.canonical(resolved.Native)
	if err != nil {
		return "", err
	}
	return canonicalizeGeneratedPath(view, resolved.Canonical, native), nil
}

// readLink is the target a link holds, or why there is none, as busybox words it: a file that
// is not a link is `not a symlink`, where strerror would say `Invalid argument`.
func readLink(view ProcessView, operand string) (string, error) {
	native, err := resolveHostPath(view, operand)
	if err != nil {
		return "", err
	}
	target, err := readLinkTarget(native)
	if err == nil {
		return target, nil
	}
	if info, statErr := os.Lstat(native); statErr == nil && info.Mode()&os.ModeSymlink == 0 {
		return "", fmt.Errorf("not a symlink")
	}
	return "", fmt.Errorf("%s", causeText(err))
}

// canonicalPath is readlink -f's answer, the path realpath prints, except that the last
// component need not exist, as busybox's xmalloc_realpath_coreutils has it.
//
// An empty operand is the working directory, as busybox-w32 answers for readlink -f and realpath
// both, where GNU refuses it.
func canonicalPath(view ProcessView, operand string) (string, error) {
	resolved, err := ResolveProcessPath(view, currentIfEmpty(operand))
	if err != nil {
		return "", err
	}
	if resolved.Device {
		if info, statErr := statDeviceOperand(view, operand); statErr != nil || info == nil {
			return "", fmt.Errorf("No such file or directory")
		}
		return string(resolved.Canonical), nil
	}
	native, err := realpathAbs(resolved.Native, true)
	if err != nil {
		return "", err
	}
	return canonicalizeGeneratedPath(view, resolved.Canonical, native), nil
}

// currentIfEmpty is an empty operand read as the working directory.
func currentIfEmpty(operand string) string {
	if operand == "" {
		return "."
	}
	return operand
}
