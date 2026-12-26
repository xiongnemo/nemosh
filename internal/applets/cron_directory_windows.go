package applets

import (
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// Where a crontab is, and what a running crond holds for it, which crontab looks for.

func cronHome(view ProcessView) string {
	for _, name := range []string{"HOME", "USERPROFILE"} {
		if home, ok := view.LookupEnv(name); ok && home != "" {
			return filepath.ToSlash(home)
		}
	}
	return ""
}

// crontabDirectory is where the crontabs are: given, which must be there, or this user's own.
func crontabDirectory(view ProcessView, given string) (string, error) {
	if given != "" {
		native, err := resolveHostPath(view, given)
		if err == nil {
			var info os.FileInfo
			if info, err = os.Stat(native); err == nil && !info.IsDir() {
				err = errNotADirectory
			}
		}
		if err != nil {
			return "", fmt.Errorf("cannot change directory to '%s': %s", given, causeText(err))
		}
		return native, nil
	}
	base, _ := view.LookupEnv("XDG_CONFIG_HOME")
	if base == "" {
		home := cronHome(view)
		if home == "" {
			return "", errors.New("HOME is not set, so there is nowhere a crontab is: -c DIR says where")
		}
		base = home + "/.config"
	}
	native, err := resolveHostPath(view, base+"/nemosh/crontabs")
	if err != nil {
		return "", err
	}
	return native, os.MkdirAll(native, 0o700)
}

// crondMark names what a running crond holds for its crontab.
func crondMark(directory string) (*uint16, error) {
	sum := fnv.New64a()
	io.WriteString(sum, strings.ToLower(filepath.Join(filepath.Clean(directory), accountName())))
	return windows.UTF16PtrFromString(fmt.Sprintf(`Global\nemosh-crond-%016x`, sum.Sum64()))
}

func holdCrontab(directory string) (windows.Handle, error) {
	name, err := crondMark(directory)
	if err != nil {
		return 0, err
	}
	held, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		windows.CloseHandle(held)
		return 0, errors.New("a crond runs this crontab already")
	}
	return held, err
}

// crondRuns is whether a crond runs the crontab in directory.
func crondRuns(directory string) bool {
	name, err := crondMark(directory)
	if err != nil {
		return false
	}
	held, err := windows.OpenMutex(windows.SYNCHRONIZE, false, name)
	if err != nil {
		return false
	}
	windows.CloseHandle(held)
	return true
}
