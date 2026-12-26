package applets

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// The rest of the everyday commands a clean Windows machine does not have.
//
// Measured: of the names on this list, Windows itself ships only `where`,
// `whoami` and `timeout` -- and the last of those is a trap, since Windows'
// `timeout.exe` is a *sleep*. `timeout 5 cmd` there waits five seconds and never
// runs cmd, silently, exit 0. Owning the name is the only way to stop a script
// getting nothing instead of a failure.

// clear empties the screen. Ctrl-L already did this in the line editor; the
// command is what a script -- or an alias, which is how most people reach it --
// can call.
//
// The sequence is the one the editor emits: home, then erase from there down.
func newClearApplet() Applet {
	return simpleApplet{name: "clear", run: func(args []string, _ io.Reader, stdout, _ io.Writer) error {
		if _, operands, err := parseAppletOptionsInOrder(args, "", ""); err != nil {
			return err
		} else if len(operands) > 0 {
			return fmt.Errorf("extra operand '%s'", operands[0])
		}
		// Erase below the cursor, at home the whole screen, as busybox-w32's clear writes it;
		// it was `ESC[2J`, which erases the screen wherever the cursor is.
		_, err := io.WriteString(stdout, "\033[H\033[J")
		return err
	}}
}

// whoami is the name that belongs to this process's identity, which under
// elevation is root.
//
// Windows ships whoami.exe and it answers differently: `DOMAIN\user`, where this
// says `user` -- or `root`, which Windows has no notion of at all. A script
// comparing the output needs the busybox answer, and inside this shell an applet
// is what it gets.
func newWhoamiApplet() Applet {
	return simpleApplet{name: "whoami", run: func(args []string, _ io.Reader, stdout, _ io.Writer) error {
		if _, operands, err := parseAppletOptionsInOrder(args, "", ""); err != nil {
			return err
		} else if len(operands) > 0 {
			return fmt.Errorf("extra operand '%s'", operands[0])
		}
		_, err := fmt.Fprintln(stdout, currentIdentity().user)
		return err
	}}
}

// mktemp makes a file nobody else has, which is the only safe way for a script
// to need a scratch file.
//
// The template's trailing X run is replaced by that many random characters, and
// -d makes a directory instead. Creation is what guarantees uniqueness: a name
// that is merely unused when it is chosen is a race. The rules about where the
// name lands and what a template must look like are in mktemp.go, along with what
// they were before.
func newMktempApplet() Applet {
	return simpleApplet{name: "mktemp", runContext: func(ctx context.Context, args []string, _ io.Reader, stdout, _ io.Writer) error {
		args, suffix, err := mktempLongOptions(args)
		if err != nil {
			return err
		}
		options, operands, err := parseAppletLongOptions(ctx, args, "directory=d dry-run=u quiet=q", "dqut", "p")
		if err != nil {
			return err
		}
		if len(operands) > 1 {
			return fmt.Errorf("extra operand '%s'", operands[1])
		}
		// GNU refuses this whatever -q says, as it refuses a suffix with a directory in it.
		if suffix != nil && len(operands) > 0 && !strings.HasSuffix(operands[0], "X") {
			return fmt.Errorf("with --suffix, template '%s' must end in X", operands[0])
		}
		created, err := runMktemp(ctx, options, operands, suffix)
		if err != nil {
			// -q asks for the status without the diagnostic, which is what a script
			// testing `mktemp ... || fallback` wants.
			if options.has('q') {
				return ErrExitFalse
			}
			return err
		}
		_, err = fmt.Fprintln(stdout, filepath.ToSlash(created))
		return err
	}}
}

// runMktemp resolves where the name goes and makes it. See mktemp.go for the four rules this
// gets right that the previous one did not.
func runMktemp(ctx context.Context, options appletOptions, operands []string, suffix *string) (string, error) {
	template := "tmp.XXXXXX"
	if len(operands) > 0 {
		template = operands[0]
	}
	spec, err := parseTemporaryTemplate(template, suffix)
	if err != nil {
		return "", err
	}
	// -p names the base directory and busybox has it imply -t; -t alone means $TMPDIR. A
	// template with no directory part of its own is relative to the current directory,
	// which is the rule both references apply and the one this applet did not.
	base := ""
	switch {
	case options.has('p'):
		base = options.values['p']
	case options.has('t') || len(operands) == 0:
		base = temporaryDirectory(ctx)
	}
	if base != "" {
		if spec.directory != "" {
			// `mktemp -t a/bXXXXXX` cannot mean anything: the base directory and the
			// template's own directory are two answers to one question. uutils words
			// the refusal this way and busybox ignores the template's directory
			// silently, which is worse.
			return "", fmt.Errorf("invalid template, '%s', contains directory separator", template)
		}
		spec.directory = base
	}
	// Always resolved, including the empty case as ".": a relative name has to be created
	// where the *shell* is, and `cd` here does not move the process. See mktemp.go.
	source := spec.directory
	if source == "" {
		source = "."
	}
	if spec.hostDirectory, err = resolveHostPath(ProcessViewFromContext(ctx), source); err != nil {
		return "", err
	}
	created, err := createTemporary(spec, options.has('d'), options.has('u'))
	if err != nil {
		return "", cannotCreate(template, err)
	}
	return created, nil
}

// temporaryDirectory is $TMPDIR as the shell sees it, falling back to the host's. The
// environment is consulted through the process view so a script that exported TMPDIR gets the
// directory it asked for.
func temporaryDirectory(ctx context.Context) string {
	if view := ProcessViewFromContext(ctx); view != nil {
		if value, ok := view.LookupEnv("TMPDIR"); ok && value != "" {
			return value
		}
	}
	return os.TempDir()
}
