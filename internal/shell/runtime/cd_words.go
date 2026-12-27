package runtime

import (
	"os"
	"path/filepath"
	"strings"
)

// cdByAnotherName is where `cd WORD` goes when WORD is no directory: with bash's cdable_vars the
// directory a variable of that name holds, and with its cdspell, at a prompt, the one whose name is a
// slip away. Either is printed, as bash prints it, since it is not what was typed.
func (r *Runtime) cdByAnotherName(target string) (string, bool) {
	if !r.options.cdableVars && !(r.options.cdSpell && r.interactive.session) || r.isDirectoryHere(target) {
		return "", false
	}
	if value, set := r.LookupVariable(target); r.options.cdableVars && set && value != "" {
		return value, true
	}
	if r.options.cdSpell && r.interactive.session {
		return r.respelledDirectory(target)
	}
	return "", false
}

func (r *Runtime) isDirectoryHere(target string) bool {
	resolved, err := r.ResolveNemoshPath(target)
	if err != nil || resolved.Device {
		return err == nil
	}
	info, err := os.Stat(resolved.Native)
	return err == nil && info.IsDir()
}

// respelledDirectory is target with each component that is not there replaced by the directory beside it
// that a slip gives: two characters the wrong way round, one missing, one too many or one other.
func (r *Runtime) respelledDirectory(target string) (string, bool) {
	built, rest := "", strings.ReplaceAll(target, `\`, "/")
	if strings.HasPrefix(rest, "/") {
		built, rest = "/", strings.TrimLeft(rest, "/")
	} else if len(rest) > 2 && rest[1] == ':' && rest[2] == '/' {
		built, rest = rest[:3], rest[3:]
	}
	for _, component := range strings.Split(rest, "/") {
		if component == "" {
			continue
		}
		next := built + component
		if !r.isDirectoryHere(next) {
			found, ok := r.nearDirectory(built, component)
			if !ok {
				return "", false
			}
			next = built + found
		}
		built = next + "/"
	}
	return strings.TrimSuffix(built, "/"), built != ""
}

// nearDirectory is the directory in parent whose name is one slip from name.
func (r *Runtime) nearDirectory(parent, name string) (string, bool) {
	if parent == "" {
		parent = "."
	}
	resolved, err := r.ResolveNemoshPath(parent)
	if err != nil || resolved.Device {
		return "", false
	}
	entries, err := os.ReadDir(resolved.Native)
	if err != nil {
		return "", false
	}
	for _, entry := range entries {
		if !oneSlipApart(entry.Name(), name) {
			continue
		}
		if info, err := os.Stat(filepath.Join(resolved.Native, entry.Name())); err == nil && info.IsDir() {
			return entry.Name(), true
		}
	}
	return "", false
}

// oneSlipApart is bash's spdist: whether one of two names is the other with two characters exchanged,
// one left out, one put in or one changed.
func oneSlipApart(left, right string) bool {
	at := 0
	for at < len(left) && at < len(right) && left[at] == right[at] {
		at++
	}
	left, right = left[at:], right[at:]
	switch len(left) - len(right) {
	case 0:
		return left != "" && (left[1:] == right[1:] ||
			len(left) > 1 && left[0] == right[1] && left[1] == right[0] && left[2:] == right[2:])
	case 1:
		return left[1:] == right
	case -1:
		return left == right[1:]
	}
	return false
}
