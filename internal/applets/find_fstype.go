package applets

import (
	"strings"

	"golang.org/x/sys/windows"
)

// -fstype TYPE and -printf's %F, GNU's: the filesystem an entry is on, by Windows' name for it in
// small letters, ntfs, fat32, exfat or refs. vfat, Linux's name for FAT32, is that too.

type findFilesystem struct {
	name  string
	umask uint32
}

func (p *findParser) filesystemPredicate(operand string) (findNode, error) {
	name, err := p.argument(operand)
	if err != nil {
		return nil, err
	}
	if name = strings.ToLower(name); name == "vfat" {
		name = "fat32"
	}
	return findFilesystem{name: name, umask: processFileModeMask(p.view)}, nil
}

func (n findFilesystem) eval(c findCandidate, run *findRun) bool {
	record, ok := c.statRecord(n.umask)
	return ok && run.filesystem(c.host, record.device) == n.name
}

// filesystem is the name of the filesystem host is on, asked once for each volume.
func (run *findRun) filesystem(host string, volume uint64) string {
	if name, known := run.filesystems[volume]; known {
		return name
	}
	name := "unknown"
	if path, err := windows.UTF16PtrFromString(host); err == nil {
		root := make([]uint16, windows.MAX_PATH+1)
		if windows.GetVolumePathName(path, &root[0], uint32(len(root))) == nil {
			if found := volumeFilesystem(&root[0]); found != "-" {
				name = strings.ToLower(found)
			}
		}
	}
	if run.filesystems == nil {
		run.filesystems = map[uint64]string{}
	}
	run.filesystems[volume] = name
	return name
}
