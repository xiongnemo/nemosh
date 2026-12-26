package applets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// inotifyd is busybox-w32's: `inotifyd PROG DIR[:MASK]...` runs PROG EVENT DIR NAME for each change of
// what a DIR holds, waiting for it to end before the next, or with - for PROG prints the three with
// tabs between. The events are c, a file changed; n and d, one made and one removed; m and y, one
// renamed away and to; and x, DIR itself is gone, with no NAME. When every DIR is gone it ends.
//
// Windows tells the changes of a directory and not of a file, and not of the directories in it, so DIR
// is one, as busybox-w32 has it. A MASK is the events wanted. A colon after one letter is a drive's,
// so `d:n` is no MASK, as busybox has it; one that is no event is refused, where busybox passes it
// over. A PROG that is not found ends it at the first event, where busybox says nothing, ever.
func newInotifydApplet() Applet { return inotifydApplet{} }

// inotifydApplet has its body in Run, which an applet that runs others needs: the registry holds it,
// and it looks in the registry.
type inotifydApplet struct{}

func (inotifydApplet) Name() string { return "inotifyd" }

func (inotifydApplet) Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	_, operands, err := parseAppletOptionsInOrder(args, "", "")
	if err != nil {
		return err
	}
	if len(operands) < 2 {
		return errors.New("a PROG and a DIR are needed")
	}
	view := ProcessViewFromContext(ctx)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	events := make(chan directoryEvent)
	for _, operand := range operands[1:] {
		shown, mask, err := inotifydMask(operand)
		if err != nil {
			return err
		}
		native, err := resolveHostPath(view, shown)
		if err != nil {
			return err
		}
		if info, err := os.Stat(native); err != nil || !info.IsDir() {
			return fmt.Errorf("%s: not a directory", shown)
		}
		handle, err := openToWatch(native)
		if err != nil {
			return operandFailure(shown, err)
		}
		go watchDirectory(ctx, handle, shown, mask, events)
	}
	for watched := len(operands) - 1; watched > 0; {
		var event directoryEvent
		select {
		case event = <-events:
		case <-ctx.Done():
			return ctx.Err()
		}
		if event.err != nil {
			return operandFailure(event.directory, event.err)
		}
		if event.letter == 'x' {
			watched--
		}
		if !strings.Contains(event.mask, string(event.letter)) {
			continue
		}
		if err := event.tell(ctx, operands[0], stdin, stdout, stderr); err != nil {
			return err
		}
	}
	return nil
}

const inotifydEvents = "cxymnd"

// inotifydMask parts a DIR from its MASK.
func inotifydMask(operand string) (string, string, error) {
	at := strings.LastIndexByte(operand, ':')
	if at < 2 {
		return operand, inotifydEvents, nil
	}
	for _, letter := range operand[at+1:] {
		if !strings.ContainsRune(inotifydEvents, letter) {
			return "", "", fmt.Errorf("%s: '%c' is no event Windows tells, which are c, x, y, m, n and d", operand, letter)
		}
	}
	return operand[:at], operand[at+1:], nil
}

// directoryEvent is one change, of name in directory as it was given, or why no more will be told.
type directoryEvent struct {
	directory, mask, name string
	letter                byte
	err                   error
}

// tell runs PROG with the event, or prints it. PROG's own status is its own affair, as busybox has it.
func (e directoryEvent) tell(ctx context.Context, program string, stdin io.Reader, stdout, stderr io.Writer) error {
	args := []string{string(e.letter), e.directory}
	if e.letter != 'x' {
		args = append(args, e.name)
	}
	if program == "-" {
		_, err := io.WriteString(stdout, strings.Join(args, "\t")+"\n")
		return err
	}
	applet, ok := commandFor(ctx, program)
	if !ok {
		return commandNotFound(program)
	}
	if err := applet.Run(ctx, args, stdin, stdout, stderr); err != nil {
		if _, status := StatusCode(err); !status && !errors.Is(err, ErrExitFalse) {
			fmt.Fprintf(stderr, "%s: %v\n", program, err)
		}
	}
	return ctx.Err()
}

func openToWatch(native string) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(native)
	if err != nil {
		return 0, err
	}
	return windows.CreateFile(name, windows.FILE_LIST_DIRECTORY,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OVERLAPPED, 0)
}

// watchDirectory tells the changes of a directory until ctx ends or the directory is gone. What
// changes while one lot is told, Windows keeps for the next asking, up to the buffer's size; past it
// the changes are lost, and that ends the watch rather than passing for quiet.
func watchDirectory(ctx context.Context, handle windows.Handle, shown, mask string, events chan<- directoryEvent) {
	defer windows.CloseHandle(handle)
	send := func(event directoryEvent) bool {
		event.directory, event.mask = shown, mask
		select {
		case events <- event:
			return true
		case <-ctx.Done():
			return false
		}
	}
	changed, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		send(directoryEvent{err: err})
		return
	}
	defer windows.CloseHandle(changed)
	// A notification is aligned to four bytes, and so is what holds them.
	buffer := make([]uint32, 16<<10)
	const asked = windows.FILE_NOTIFY_CHANGE_FILE_NAME | windows.FILE_NOTIFY_CHANGE_DIR_NAME | windows.FILE_NOTIFY_CHANGE_ATTRIBUTES |
		windows.FILE_NOTIFY_CHANGE_SIZE | windows.FILE_NOTIFY_CHANGE_LAST_WRITE
	for {
		overlapped := windows.Overlapped{HEvent: changed}
		bytes := unsafe.Slice((*byte)(unsafe.Pointer(&buffer[0])), 4*len(buffer))
		err := windows.ReadDirectoryChanges(handle, &bytes[0], uint32(len(bytes)), false, asked, nil, &overlapped, 0)
		var count uint32
		if err == nil {
			stop := context.AfterFunc(ctx, func() { windows.CancelIoEx(handle, nil) })
			err = windows.GetOverlappedResult(handle, &overlapped, &count, true)
			stop()
		}
		switch {
		case ctx.Err() != nil:
			return
		case errors.Is(err, windows.ERROR_ACCESS_DENIED):
			// What Windows says of a directory removed under the handle.
			send(directoryEvent{letter: 'x'})
			return
		case err != nil:
			send(directoryEvent{err: err})
			return
		case count == 0:
			send(directoryEvent{err: errors.New("more changed at once than Windows keeps, and what is not known")})
			return
		}
		for at := uint32(0); ; {
			note := (*windows.FileNotifyInformation)(unsafe.Pointer(&bytes[at]))
			name := windows.UTF16ToString(unsafe.Slice(&note.FileName, note.FileNameLength/2))
			if note.Action >= windows.FILE_ACTION_ADDED && note.Action <= windows.FILE_ACTION_RENAMED_NEW_NAME &&
				!send(directoryEvent{letter: "ndcmy"[note.Action-1], name: name}) {
				return
			}
			if note.NextEntryOffset == 0 {
				break
			}
			at += note.NextEntryOffset
		}
	}
}
