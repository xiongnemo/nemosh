package applets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// crontab installs, lists, edits or removes the crontab crond runs: `crontab FILE`, or - for stdin, -l, -e
// by VISUAL, EDITOR or vi, and -r. The options are busybox's. busybox-w32's own installs a crontab once: a
// second is `setegid: Function not implemented`, and -r removes nothing.
//
// A crontab with a line crond could not read is not installed, as Debian's says, and it is said when no
// crond is running to run it: Windows starts none, and a crontab nothing runs looks like one that works.
// crontab alone, which busybox reads from stdin, is refused: at a prompt ^D there emptied the crontab.
type crontabApplet struct{}

func newCrontabApplet() Applet { return crontabApplet{} }

func (crontabApplet) Name() string { return "crontab" }

func (crontabApplet) Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	options, operands, err := parseAppletOptions(ctx, args, "ler", "cu")
	if err != nil {
		return err
	}
	asked := 0
	for _, letter := range []byte("ler") {
		if options.has(letter) {
			asked++
		}
	}
	if asked+len(operands) != 1 {
		return errors.New("one of FILE, -l, -e and -r is needed, and - is standard input")
	}
	user := accountName()
	if options.has('u') && !strings.EqualFold(options.value('u'), user) {
		return fmt.Errorf("-u %s: crond here runs the crontab of who runs it, %s's", options.value('u'), user)
	}
	view := ProcessViewFromContext(ctx)
	directory, err := crontabDirectory(view, options.value('c'))
	if err != nil {
		return err
	}
	file := filepath.Join(directory, user)
	kept, err := os.ReadFile(file)
	if err != nil && (!os.IsNotExist(err) || options.has('l') || options.has('r')) {
		if os.IsNotExist(err) {
			return fmt.Errorf("no crontab for %s", user)
		}
		return cannotOpen(file, err)
	}
	text := ""
	switch {
	case options.has('l'):
		_, err := stdout.Write(kept)
		return err
	case options.has('r'):
		if err := os.Remove(file); err != nil {
			return cannotRemove(file, err)
		}
		return nil
	case options.has('e'):
		edited, err := editCrontab(ctx, string(kept), stdin, stdout, stderr)
		if err != nil || edited == string(kept) {
			return err
		}
		text = edited
	default:
		input, err := OpenProcessOperand(ctx, view, operands[0], stdin)
		if err != nil {
			return cannotOpen(operands[0], err)
		}
		data, err := io.ReadAll(input)
		input.Close()
		if err != nil {
			return operandFailure(operands[0], err)
		}
		text = string(data)
		if err := checkCrontab(text); err != nil {
			return err
		}
	}
	if err := installCrontab(file, text); err != nil {
		return err
	}
	if !crondRuns(directory) {
		fmt.Fprintln(stderr, "crontab: installed, and no crond is running to run it: `nohup crond &` starts one")
	}
	return nil
}

func checkCrontab(text string) error {
	if _, faults := parseCrontab(text); len(faults) > 0 {
		return fmt.Errorf("%w: not installed", errors.Join(faults...))
	}
	return nil
}

// installCrontab puts the text in the crontab's place whole, so crond never reads half of one.
func installCrontab(file, text string) error {
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	made, err := os.CreateTemp(filepath.Dir(file), ".crontab-*")
	if err != nil {
		return err
	}
	_, err = made.WriteString(text)
	if closeErr := made.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(made.Name(), file)
	}
	if err != nil {
		os.Remove(made.Name())
		return cannotCreate(file, err)
	}
	return nil
}

// editCrontab gives the text to the editor and answers with what it left. One that will not do is kept, and
// where is said, rather than lost.
func editCrontab(ctx context.Context, text string, stdin io.Reader, stdout, stderr io.Writer) (string, error) {
	made, err := os.CreateTemp("", "crontab-*")
	if err != nil {
		return "", err
	}
	name := made.Name()
	_, err = made.WriteString(text)
	if closeErr := made.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(name)
		return "", err
	}
	view, words := ProcessViewFromContext(ctx), []string{"vi"}
	for _, variable := range []string{"EDITOR", "VISUAL"} {
		if value, ok := view.LookupEnv(variable); ok && strings.TrimSpace(value) != "" {
			words = strings.Fields(value)
		}
	}
	editor, ok := commandFor(ctx, words[0])
	if !ok {
		os.Remove(name)
		return "", commandNotFound(words[0])
	}
	if err := editor.Run(ctx, append(words[1:], filepath.ToSlash(name)), stdin, stdout, stderr); err != nil {
		os.Remove(name)
		return "", fmt.Errorf("%s failed, and the crontab is as it was", words[0])
	}
	edited, err := os.ReadFile(name)
	if err != nil {
		return "", err
	}
	if err := checkCrontab(string(edited)); err != nil {
		return "", fmt.Errorf("%w; what was edited is in %s", err, filepath.ToSlash(name))
	}
	os.Remove(name)
	return string(edited), nil
}
