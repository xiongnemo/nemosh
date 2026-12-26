package applets

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// jn is busybox-w32's: `jn DIR JUNC` makes a junction, a directory that leads to another. Unlike a
// symbolic link it needs neither an administrator nor Developer Mode, and leads to a directory of this
// machine alone. DIR is followed to where it leads, and kept whole, so the junction leads there from
// wherever it is read; `readlink` says where, and `rm` takes the junction alone.
func newJnApplet() Applet {
	return simpleApplet{name: "jn", runContext: func(ctx context.Context, args []string, _ io.Reader, _, _ io.Writer) error {
		_, operands, err := parseAppletOptions(ctx, args, "", "")
		if err != nil {
			return err
		}
		if len(operands) != 2 {
			return fmt.Errorf("a DIR and a JUNC are needed")
		}
		view := ProcessViewFromContext(ctx)
		if err := makeJunction(view, operands[0], operands[1]); err != nil {
			return fmt.Errorf("cannot create junction '%s' to '%s': %s", operands[1], operands[0], causeText(err))
		}
		return nil
	}}
}

func makeJunction(view ProcessView, directory, junction string) error {
	target, err := resolveHostPath(view, directory)
	if err != nil {
		return err
	}
	link, err := resolveHostPath(view, junction)
	if err != nil {
		return err
	}
	info, err := os.Stat(target)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errNotADirectory
	}
	if target, err = FollowLinks(target); err != nil {
		return err
	}
	if strings.HasPrefix(target, `\\`) {
		return errJunctionToShare
	}
	return copyLinkTo(junctionInfo{info}, target, link)
}

var errJunctionToShare = fmt.Errorf("a junction leads to a directory of this machine, not of a share")

// setJunction makes an empty directory a junction to target, an absolute path: a REPARSE_DATA_BUFFER
// for a mount point, whose two names are the path as the kernel has it and as people read it.
func setJunction(link, target string) error {
	name, err := windows.UTF16PtrFromString(link)
	if err != nil {
		return err
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(handle)
	substitute, print := utf16.Encode([]rune(`\??\`+target)), utf16.Encode([]rune(target))
	var names []byte
	for _, unit := range append(append(append(substitute, 0), print...), 0) {
		names = binary.LittleEndian.AppendUint16(names, unit)
	}
	var buffer []byte
	word := func(value int) { buffer = binary.LittleEndian.AppendUint16(buffer, uint16(value)) }
	buffer = binary.LittleEndian.AppendUint32(buffer, windows.IO_REPARSE_TAG_MOUNT_POINT)
	word(8 + len(names))
	word(0)
	word(0)
	word(2 * len(substitute))
	word(2 * (len(substitute) + 1))
	word(2 * len(print))
	buffer = append(buffer, names...)
	var returned uint32
	return windows.DeviceIoControl(handle, windows.FSCTL_SET_REPARSE_POINT, &buffer[0], uint32(len(buffer)), nil, 0, &returned, nil)
}
