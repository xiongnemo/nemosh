package applets

import (
	"fmt"
	"path/filepath"
)

// rmLongOnly is GNU's rm options that no letter spells. --one-file-system is what is done anyway: a
// volume mounted in a directory is a reparse point here, and rm removes those without going in.
const rmLongOnly = " one-file-system=\x01 preserve-root=\x02? no-preserve-root=\x03"

// rmPrompting is which of -f, -i and -I rm goes by: the last given, GNU's --interactive[=WHEN] being
// one of them, once as -I, always as -i, and never as 'n', which asks nothing as -f does and still says
// what is not there.
func rmPrompting(options appletOptions) (byte, error) {
	last := options.last("fiI")
	if last != 'i' {
		return last, nil
	}
	switch when := options.value('i'); when {
	case "", "always", "yes":
		return 'i', nil
	case "once":
		return 'I', nil
	case "never", "no", "none":
		return 'n', nil
	default:
		return 0, fmt.Errorf("invalid argument '%s' for '--interactive'", when)
	}
}

// isVolumeRoot is whether native is all of a drive or a share, `C:\`, which GNU's rm -r refuses of /
// as this does of each: there is no / of the host's here, and /c/ is what `rm -rf "$unset/"` over a
// path in C: comes to. busybox's removes it.
func isVolumeRoot(native string) bool {
	volume := filepath.VolumeName(native)
	return volume != "" && len(filepath.Clean(native)) <= len(volume)+1
}

// removeEmpty is -d: a directory with nothing in it is removed, and any other is refused.
func (r *rmRun) removeEmpty(native, display string) bool {
	if r.interactive && !r.ask("remove directory '%s'? ", display) {
		return true
	}
	if err := removeDirectory(native); err != nil {
		return r.fail(cannotRemove(display, err))
	}
	if r.verbose {
		fmt.Fprintf(r.stdout, "removed directory: '%s'\n", display)
	}
	return true
}
