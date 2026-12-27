package applets

import (
	"os"
	"path/filepath"
	"strings"
)

// literalPath is native as the filesystem holds it, `\\?\` before it, where Win32 reads its last name
// as another: nul.sh is the null device in every directory, and `dot.` and `dot ` are dot. Git's bash
// and WSL make files of such names, which nothing then removed, and `rm dot.` removed dot.
func literalPath(native string) string {
	name := native[strings.LastIndexAny(native, `\/`)+1:]
	if name == "" || filepath.IsLocal(name) && !endsInDotOrSpace(name) || !filepath.IsAbs(native) {
		return native
	}
	return extendedPath(filepath.Clean(native))
}

// heldPath is literalPath for a name typed, rather than one a directory listed: `> dot.` here makes
// dot, so where nothing is held under the name itself, `rm dot.` is still of that.
func heldPath(native string) string {
	literal := literalPath(native)
	if literal != native && endsInDotOrSpace(native) {
		if _, err := os.Lstat(literal); err != nil {
			return native
		}
	}
	return literal
}

func endsInDotOrSpace(name string) bool {
	return strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ")
}

// extendedPath is whole, a full path, as Win32 takes one without reading it: `\\?\C:\x`.
func extendedPath(whole string) string {
	switch {
	case strings.HasPrefix(whole, `\\?\`), strings.HasPrefix(whole, `\\.\`):
		return whole
	case strings.HasPrefix(whole, `\\`):
		return `\\?\UNC\` + whole[2:]
	}
	return `\\?\` + whole
}
