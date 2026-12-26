package applets

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// A junction is a symbolic link to every applet that asks, as busybox-w32's lstat has it. Go calls one
// an irregular file, neither a link nor a directory, and what walks a tree and meets it met something it
// had no name for: tar and cpio ended the archive there, cp -a passed it over, find -type l did not
// find it. pnpm's node_modules is junctions all through.

// lstat is os.Lstat, a junction being a symbolic link.
func lstat(native string) (os.FileInfo, error) {
	info, err := os.Lstat(native)
	if err != nil {
		return nil, err
	}
	return asLink(native, info), nil
}

// asLink is info, or for a junction info that says it is a symbolic link. A volume mounted on a
// directory is a junction to Windows too, and is not one here; an app execution alias, which leads to
// no path, is left as it is.
func asLink(native string, info os.FileInfo) os.FileInfo {
	if info.Mode()&(os.ModeIrregular|os.ModeDir) != os.ModeIrregular {
		return info
	}
	if target, err := os.Readlink(native); err != nil || strings.HasPrefix(target, `\\?\Volume{`) {
		return info
	}
	return junctionInfo{info}
}

type junctionInfo struct{ os.FileInfo }

func (j junctionInfo) Mode() os.FileMode {
	return j.FileInfo.Mode()&^os.ModeIrregular | os.ModeSymlink
}

// entryAsLink is asLink for an entry of a directory's listing.
func entryAsLink(directory string, entry fs.DirEntry) fs.DirEntry {
	if entry.Type()&os.ModeIrregular == 0 {
		return entry
	}
	info, err := entry.Info()
	if err != nil {
		return entry
	}
	return fs.FileInfoToDirEntry(asLink(filepath.Join(directory, entry.Name()), info))
}

// readLinkTarget is where a link leads, with forward slashes, as busybox-w32's readlink answers.
func readLinkTarget(native string) (string, error) {
	target, err := os.Readlink(native)
	return filepath.ToSlash(target), err
}

// copyLinkTo makes the link that info describes, leading to target, at dest: a junction for a junction,
// which needs no privilege, where busybox-w32 tries a symbolic link and is refused one.
func copyLinkTo(info os.FileInfo, target, dest string) error {
	if _, junction := info.(junctionInfo); !junction {
		return os.Symlink(target, dest)
	}
	if err := os.Mkdir(dest, 0o777); err != nil {
		return err
	}
	if err := setJunction(dest, target); err != nil {
		os.Remove(dest)
		return err
	}
	return nil
}
