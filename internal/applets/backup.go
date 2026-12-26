package applets

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// GNU's -b, --backup[=CONTROL] and -S SUFFIX of cp, mv, ln and install: what is about to be replaced
// is renamed first. CONTROL is simple or never, NAME~; numbered or t, NAME.~N~; existing or nil,
// numbered where there are numbered ones already and simple otherwise, which is what is done with
// none; and none or off, no backup. $VERSION_CONTROL is the CONTROL without one and
// $SIMPLE_BACKUP_SUFFIX the ~.
//
// busybox's ln has -b and -S, and its install takes -b and ignores it, as this one's did.
type backupPlan struct {
	// method is 0 for no backup, and otherwise the first letter of simple, numbered or existing.
	method byte
	suffix string
}

// backupFrom is the plan -b, -S and control, --backup's CONTROL, make.
func backupFrom(view ProcessView, options appletOptions, control string) (backupPlan, error) {
	if !options.has('b') && !options.has('S') {
		return backupPlan{}, nil
	}
	named := "--backup"
	if control == "" {
		control, _ = view.LookupEnv("VERSION_CONTROL")
		named = "$VERSION_CONTROL"
	}
	plan := backupPlan{suffix: options.value('S')}
	if plan.suffix == "" {
		plan.suffix, _ = view.LookupEnv("SIMPLE_BACKUP_SUFFIX")
	}
	// A suffix with a separator in it names another directory's file, and GNU takes ~ in its place.
	if plan.suffix == "" || strings.ContainsAny(plan.suffix, `/\`) {
		plan.suffix = "~"
	}
	switch control {
	case "none", "off":
	case "numbered", "t":
		plan.method = 'n'
	case "", "existing", "nil":
		plan.method = 'e'
	case "simple", "never":
		plan.method = 's'
	default:
		return plan, fmt.Errorf("invalid argument '%s' for '%s'", control, named)
	}
	return plan, nil
}

// take renames dest to its backup before source takes its place, and answers what the backup is
// called, or "" for no backup asked for or nothing there. A backup that would be source itself,
// `cp -b f~ f`, is refused, as GNU refuses it, for it would be gone before it was read.
func (b backupPlan) take(source string, dest pathOperand) (string, error) {
	if b.method == 0 {
		return "", nil
	}
	info, err := os.Lstat(dest.host)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		return "", cannotStat(dest.operand, err)
	}
	host, operand := strings.TrimRight(dest.host, `/\`), strings.TrimRight(dest.operand, `/\`)
	suffix := b.suffix
	if number := numberedBackups(host); b.method == 'n' || b.method == 'e' && number > 0 {
		suffix = ".~" + strconv.Itoa(number+1) + "~"
	}
	if sourceInfo, err := os.Lstat(source); err == nil {
		if os.SameFile(sourceInfo, info) && sameName(source, host) {
			return "", fmt.Errorf("'%s' and '%s' are the same file", operand, operand)
		}
		// Whatever this backup is to be called, unless it is asked to be numbered.
		if backup, err := os.Lstat(host + b.suffix); b.method != 'n' && err == nil && os.SameFile(sourceInfo, backup) {
			return "", fmt.Errorf("backing up '%s' might destroy source", dest.operand)
		}
	}
	if err := os.Rename(host, host+suffix); err != nil {
		return "", fmt.Errorf("cannot backup '%s': %s", dest.operand, causeText(err))
	}
	return operand + suffix, nil
}

// sameName is whether two paths are one name of a file, and not two of its names: hard links to one
// file may take each other's place.
func sameName(left, right string) bool {
	if !strings.EqualFold(filepath.Base(left), filepath.Base(right)) {
		return false
	}
	one, leftErr := os.Stat(filepath.Dir(left))
	two, rightErr := os.Stat(filepath.Dir(right))
	return leftErr == nil && rightErr == nil && os.SameFile(one, two)
}

// numberedBackups is the highest N of the NAME.~N~ there are, 0 for none.
func numberedBackups(host string) int {
	entries, err := os.ReadDir(filepath.Dir(host))
	if err != nil {
		return 0
	}
	highest, prefix := 0, filepath.Base(host)+".~"
	for _, entry := range entries {
		name := entry.Name()
		if len(name) <= len(prefix)+1 || !strings.EqualFold(name[:len(prefix)], prefix) || name[len(name)-1] != '~' {
			continue
		}
		if number, err := strconv.Atoi(name[len(prefix) : len(name)-1]); err == nil {
			highest = max(highest, number)
		}
	}
	return highest
}

// cpWhen is the letter that --update's, --reflink's and --sparse's WHEN is, or "" for what is done
// anyway: a copy is made of what a file holds, holes and all, and never by sharing its blocks, so
// --reflink=always and --sparse=always are refused.
func cpWhen(option, when string) (string, error) {
	switch option + "=" + when {
	case "update=", "update=older":
		return "-u", nil
	case "update=none":
		return "-n", nil
	case "update=all", "reflink=auto", "reflink=never", "sparse=auto", "sparse=never":
		return "", nil
	case "reflink=", "reflink=always", "sparse=always":
		return "", fmt.Errorf("--%s=always is not supported: a copy here holds its own blocks, and all of them", option)
	}
	return "", fmt.Errorf("invalid argument '%s' for '--%s'", when, option)
}

// withoutTrailingSlashes is --strip-trailing-slashes: each operand without the ones it ends in, which
// make a name that is a link to a directory the directory.
func withoutTrailingSlashes(operands []string) []string {
	stripped := make([]string, len(operands))
	for index, operand := range operands {
		if stripped[index] = strings.TrimRight(operand, `/\`); stripped[index] == "" {
			stripped[index] = operand
		}
	}
	return stripped
}

// backupNote is what -v says of a backup after the copy's own line.
func backupNote(backup string) string {
	if backup == "" {
		return ""
	}
	return " (backup: '" + backup + "')"
}
