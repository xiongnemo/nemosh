package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/xiongnemo/nemosh/internal/proc"
	"github.com/xiongnemo/nemosh/internal/shell/runtime"
)

// A session at a prompt in Windows Terminal, where there is no profile for nemosh, asks once
// whether to add one, before its first prompt -- the first time a nemosh that can is started,
// whether it was just installed or just updated to one -- and never again, whatever the answer:
// the user asked for it once, on 2026-12-01, rather than a notice at every start or a profile
// written unasked. Yes writes what `nemosh --terminal-profile` writes. That it asked is kept in
// $XDG_STATE_HOME/nemosh/terminal-profile-asked, or ~/.local/state/nemosh, the XDG state
// directory, which the user chose, and written before the question, so that a window closed on
// it is not asked again either; a home where it cannot be written is not asked at all, since it
// would be asked at every start.
//
// Windows Terminal says it is there with WT_SESSION, and which profile started the session with
// WT_PROFILE_ID, so a session nemosh's own profile started asks nothing; nor does one a profile
// of the user's started, which runs nemosh itself, as the user's own did, or one with a fragment
// there already, the user's or every user's, such as Scoop's install writes. Each is kept as the
// answer too, "present", so that a session after it stops at the stat. A profile of the user's
// is known only from a session it started: a nemosh typed in another tab asks once. Over ssh
// and in conhost, which set no WT_SESSION, and with stdin anything but a terminal, nothing is
// asked.

const terminalProfileAskedName = "terminal-profile-asked"

// terminalProfileOffer is one session's offer: its variables, how it spells a path natively,
// where fragments are, the line typed in answer, and whether Ctrl+C was pressed meanwhile, which
// is taken, so that it is no rather than the interrupt of the first command typed after it --
// waiting for it when the read ended with no Enter, which is what Ctrl+C typed does, before the
// interrupt reaches the shell from the thread Windows runs it on. Measured over ssh, through
// ConPTY: taken at once, it was not there yet, and `echo` typed next printed nothing. Python's
// input() waits for it too, 100 ms.
type terminalProfileOffer struct {
	lookup  func(string) (string, bool)
	native  func(string) (string, bool)
	profile terminalProfileRun
	// startedByProfile is whether a profile of Terminal's runs nemosh itself; see
	// startedByWindowsTerminal.
	startedByProfile func() bool
	reply            func() string
	interrupted      func(wait bool) bool
	stderr           io.Writer
}

// terminalProfileInterruptWait is how long a read Ctrl+C ended waits for its interrupt.
const terminalProfileInterruptWait = 250 * time.Millisecond

// offerTerminalProfile is the offer a session at a prompt makes, read from the console it is in.
func (c command) offerTerminalProfile(rt runtime.Runtime, terminal *os.File, controller *interruptController) {
	if _, inTerminal := rt.LookupVariable("WT_SESSION"); !inTerminal || !c.stderrIsTerminal {
		return
	}
	offer := terminalProfileOffer{
		lookup: rt.LookupVariable,
		native: func(path string) (string, bool) { return nativePath(rt, path) },
		profile: terminalProfileRun{stdout: c.stderr, stderr: c.stderr, folder: knownFragmentsBase,
			executable: os.Executable, release: releaseBuild(), terminals: runningTerminals},
		startedByProfile: func() bool {
			processes, err := proc.List()
			return err == nil && startedByWindowsTerminal(processes, os.Getppid(), time.Now())
		},
		reply: func() string { return readConsoleReply(terminal) },
		interrupted: func(wait bool) bool {
			if controller.consumeIdleInterrupt() {
				return true
			}
			if !wait {
				return false
			}
			select {
			case <-controller.idleInterrupts():
			case <-time.After(terminalProfileInterruptWait):
			}
			return controller.consumeIdleInterrupt()
		},
		stderr: c.stderr,
	}
	offer.offer()
}

func (o terminalProfileOffer) offer() {
	if _, inTerminal := o.lookup("WT_SESSION"); !inTerminal {
		return
	}
	// Whether it asked comes first, a stat at every start in Terminal; the fragments' folders
	// are known folders, which load shell32 to find.
	asked, ok := o.askedPath()
	if !ok {
		return
	}
	if _, err := os.Lstat(asked); !errors.Is(err, fs.ErrNotExist) {
		return
	}
	profile := terminalProfileFor(o.profile.release)
	found, known := o.hasProfile(profile)
	if !known {
		return
	}
	if found == "own" {
		o.removeInstalled(profile)
	}
	if found != "" {
		// Kept as well, so that the next session stops at the stat, and an install adds no
		// profile beside the user's own. A profile taken away after it, with --remove, is not
		// asked about: that was its answer.
		rememberAsked(asked, found+"\n")
		return
	}
	if !rememberAsked(asked, "asked\n") {
		return
	}
	fmt.Fprintf(o.stderr, "nemosh: Windows Terminal has no profile for nemosh; add %q? (asked only once) [y/N] ", profile.name)
	reply := o.reply()
	ended := strings.HasSuffix(reply, "\n")
	if !ended {
		// Ctrl+C, which ends the read with nothing: the cursor is still on the question's line.
		fmt.Fprintln(o.stderr)
	}
	if o.interrupted != nil && o.interrupted(!ended) {
		reply = ""
	}
	switch strings.ToLower(strings.TrimSpace(reply)) {
	case "y", "yes":
		rememberAsked(asked, "yes\n")
		_ = o.profile.run(nil)
	default:
		rememberAsked(asked, "no\n")
		fmt.Fprintln(o.stderr, `nemosh: not added; "nemosh --terminal-profile" adds it`)
	}
}

// hasProfile is which profile for nemosh Terminal has: "present" when the session was started by
// nemosh's or a fragment is there, the user's or every user's; "own" when one of the user's that
// runs nemosh itself started it; and empty for none. known is false when a folder could not be
// found, which is asked again next time rather than taken for an answer.
func (o terminalProfileOffer) hasProfile(profile terminalProfile) (found string, known bool) {
	if started, _ := o.lookup("WT_PROFILE_ID"); strings.EqualFold(started, profile.guid) {
		return "present", true
	}
	if o.startedByProfile != nil && o.startedByProfile() {
		return "own", true
	}
	for _, allUsers := range [...]bool{false, true} {
		_, path, err := o.profile.fragmentPath(allUsers)
		if err != nil {
			return "", false
		}
		if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
			return "present", true
		}
	}
	return "", true
}

// removeInstalled takes away the fragment an install wrote beside the user's own profile, the
// user's: nothing has been answered yet, so no one asked for it. Every user's is left, which only
// an administrator can remove. A Terminal running reads its settings again and drops it; one
// that cannot be reached goes on listing it until it starts again.
func (o terminalProfileOffer) removeInstalled(profile terminalProfile) {
	directory, path, err := o.profile.fragmentPath(false)
	if err != nil {
		return
	}
	if _, err := os.Lstat(path); err != nil || os.Remove(path) != nil {
		return
	}
	_ = os.Remove(directory)
	when := " when Windows Terminal starts again"
	if o.profile.reloadTerminals() {
		when = ""
	}
	fmt.Fprintf(o.stderr, "nemosh: a profile of yours starts nemosh, so the %q an install added is taken away"+
		"%s; \"nemosh --terminal-profile\" adds it back\n", profile.name, when)
}

// startedByWindowsTerminal is whether Windows Terminal started this nemosh, whose parent is pid
// parent and which was born by then, as a profile's commandline: the first process above it not
// named nemosh.exe -- Scoop's shim is, and so is a nemosh it was typed in, which a profile
// started -- is WindowsTerminal.exe, the name of every distribution's. A profile the user wrote
// into settings.json has a GUID of their own, which WT_PROFILE_ID gives, so this is how one is
// known; in a tab of PowerShell's the first is pwsh.exe. A parent created after its child is a
// pid Windows used again, and not the parent. processes is proc.List's, which has no entry for
// its caller, so the walk starts at the parent, as otherShells' does.
func startedByWindowsTerminal(processes []proc.Process, parent int, born time.Time) bool {
	byPID := make(map[int]proc.Process, len(processes))
	for _, process := range processes {
		byPID[process.PID] = process
	}
	for range 8 {
		above, found := byPID[parent]
		if !found || above.Created.After(born) {
			return false
		}
		if strings.EqualFold(above.Name, "WindowsTerminal.exe") {
			return true
		}
		if !strings.EqualFold(above.Name, "nemosh.exe") {
			return false
		}
		parent, born = above.PPID, above.Created
	}
	return false
}

// askedPath is where it is kept that the session asked, natively, and false without a home.
func (o terminalProfileOffer) askedPath() (string, bool) {
	home, ok := o.lookup("HOME")
	if !ok || home == "" {
		return "", false
	}
	return o.native(xdgBase(o.lookup, "XDG_STATE_HOME", home, ".local/state") + "/nemosh/" + terminalProfileAskedName)
}

// rememberAsked writes the answer, and whether it could.
func rememberAsked(path, answer string) bool {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false
	}
	return os.WriteFile(path, []byte(answer), 0o644) == nil
}
