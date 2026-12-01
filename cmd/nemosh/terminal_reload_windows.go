package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/xiongnemo/nemosh/internal/proc"
)

// A Windows Terminal reads fragments when it loads its settings, and every window it opens is the
// one process, so a profile a fragment added was in no new window: the user's Terminal had been
// running for three days when an update wrote nemosh's. It loads them again whenever its
// settings.json's last-write time changes -- AppLogic watches the folder for that file's name and
// last-write time, waits 100 ms, and runs CascadiaSettings::LoadAll, which reads every fragment
// afresh -- so writing the fragment and taking it away set that time, of each running Terminal's
// file, and change nothing in it.

// runningTerminals is the executable of each Windows Terminal running that this user may ask.
func runningTerminals() []string {
	processes, err := proc.List()
	if err != nil {
		return nil
	}
	details := proc.NewDetailCache()
	var executables []string
	for _, process := range processes {
		if !strings.EqualFold(process.Name, "WindowsTerminal.exe") {
			continue
		}
		if path := details.Lookup(process).Path; path != "" && !slices.Contains(executables, path) {
			executables = append(executables, path)
		}
	}
	return executables
}

// terminalSettingsFile is the settings.json the Windows Terminal started from executable reads,
// localAppData the user's LocalAppData: beside it in settings for the portable one, which a
// .portable file beside it marks; in its package family's LocalState for one from WindowsApps,
// the Store's and Windows 11's own, whose folder is the package's full name,
// Name_Version_Architecture_ResourceId_PublisherId, and its family Name_PublisherId; and in
// LocalAppData's Microsoft\Windows Terminal for the unpackaged one. Empty when it is none of them.
func terminalSettingsFile(executable, localAppData string) string {
	directory := filepath.Dir(filepath.FromSlash(executable))
	if _, err := os.Lstat(filepath.Join(directory, ".portable")); err == nil {
		return filepath.Join(directory, "settings", "settings.json")
	}
	if strings.EqualFold(filepath.Base(filepath.Dir(directory)), "WindowsApps") {
		parts := strings.Split(filepath.Base(directory), "_")
		if len(parts) != 5 {
			return ""
		}
		return filepath.Join(localAppData, "Packages", parts[0]+"_"+parts[4], "LocalState", "settings.json")
	}
	return filepath.Join(localAppData, "Microsoft", "Windows Terminal", "settings.json")
}

// reloadTerminals sets the last-write time of each running Terminal's settings.json, once a
// file, and answers whether any was set; a Terminal whose file is not there has nothing to load.
func (t terminalProfileRun) reloadTerminals() bool {
	if t.terminals == nil {
		return false
	}
	localAppData, err := t.folder(false)
	if err != nil {
		return false
	}
	now := time.Now()
	var reached []string
	for _, executable := range t.terminals() {
		settings := terminalSettingsFile(executable, localAppData)
		if settings == "" || slices.Contains(reached, settings) {
			continue
		}
		if info, err := os.Stat(settings); err == nil && info.Mode().IsRegular() && os.Chtimes(settings, now, now) == nil {
			reached = append(reached, settings)
		}
	}
	return len(reached) > 0
}
