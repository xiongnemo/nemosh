package applets

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/xiongnemo/nemosh/internal/pathmodel"
)

// directoryView is a view whose working directory is another, GNU env's -C: a relative path of an
// applet's is under it, and what the applet asks of the shell besides is as it was. A program is
// launched there by WithLaunchDirectory.
type directoryView struct {
	staticProcessView
	directory string
}

// enterDirectory is view with its working directory moved to operand, and where that is on the host.
func enterDirectory(view staticProcessView, operand string) (directoryView, string, error) {
	native, err := resolveHostPath(view, operand)
	if err != nil {
		return directoryView{}, "", fmt.Errorf("cannot change directory to '%s': %w", operand, err)
	}
	info, err := os.Stat(native)
	if err == nil && !info.IsDir() {
		return directoryView{}, "", fmt.Errorf("cannot change directory to '%s': Not a directory", operand)
	}
	if err != nil {
		return directoryView{}, "", fmt.Errorf("cannot change directory to '%s': %s", operand, causeText(err))
	}
	directory := operand
	if isRelativePath(operand) {
		directory = strings.TrimRight(view.WorkingDirectory(), `/\`) + "/" + operand
	}
	return directoryView{staticProcessView: view, directory: directory}, native, nil
}

func isRelativePath(path string) bool {
	return !strings.HasPrefix(path, "/") && !strings.HasPrefix(path, `\`) && !(len(path) > 1 && path[1] == ':')
}

func (v directoryView) under(path string) string {
	if path == "" || !isRelativePath(path) {
		return path
	}
	return strings.TrimRight(v.directory, `/\`) + "/" + path
}

func (v directoryView) WorkingDirectory() string { return v.directory }
func (v directoryView) ResolvePath(path string) string {
	return v.staticProcessView.ResolvePath(v.under(path))
}
func (v directoryView) ResolveNemoshPath(path string) (pathmodel.ResolvedPath, error) {
	return v.staticProcessView.ResolveNemoshPath(v.under(path))
}
func (v directoryView) OpenProcessInput(path string) (io.ReadCloser, error) {
	return v.staticProcessView.OpenProcessInput(v.under(path))
}
func (v directoryView) OpenProcessOutput(path string, flag int, perm os.FileMode) (io.WriteCloser, error) {
	return v.staticProcessView.OpenProcessOutput(v.under(path), flag, perm)
}
