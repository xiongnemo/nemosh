package applets

import (
	"sync"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"github.com/gdamore/tcell/v2"
	"golang.org/x/sys/windows"
)

// consoleTty is the console as a full-screen applet's screen reads and writes it, in place of
// the one tcell opens for itself, for the keys that one drops; see console_keys.go. It also
// reads on the goroutine that asks, where tcell's hands the text over a byte at a time through
// a channel with a timer for each.
type consoleTty struct {
	in, out windows.Handle
	// stop, set, ends a read that is waiting.
	stop windows.Handle
	// inMode and outMode are the console's as it was found, and is left.
	inMode, outMode uint32

	lock    sync.Mutex
	resized func()

	keys    consoleKeys
	records [128]consoleRecord
	// text is what the last records sent, pending the part of it not yet read, and held a
	// sequence the records stopped in the middle of.
	text, pending, held []byte
	wide                []uint16
}

var procReadConsoleInput = kernel32.NewProc("ReadConsoleInputW")

func openConsoleTty() (*consoleTty, error) {
	in, err := windows.Open("CONIN$", windows.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	tty := &consoleTty{in: in}
	if tty.out, err = windows.Open("CONOUT$", windows.O_RDWR, 0); err == nil {
		tty.stop, err = windows.CreateEvent(nil, 1, 0, nil)
	}
	if err != nil {
		_ = tty.Close()
		return nil, err
	}
	_ = windows.GetConsoleMode(tty.in, &tty.inMode)
	_ = windows.GetConsoleMode(tty.out, &tty.outMode)
	return tty, nil
}

func (c *consoleTty) Start() error {
	// Started again after another program had the console, it begins with nothing read.
	c.pending, c.held, c.keys = nil, nil, consoleKeys{}
	_ = windows.FlushConsoleInputBuffer(c.in)
	if err := windows.ResetEvent(c.stop); err != nil {
		return err
	}
	_ = windows.SetConsoleMode(c.in, windows.ENABLE_VIRTUAL_TERMINAL_INPUT|windows.ENABLE_WINDOW_INPUT|windows.ENABLE_EXTENDED_FLAGS)
	_ = windows.SetConsoleMode(c.out, windows.ENABLE_PROCESSED_OUTPUT|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING|
		windows.DISABLE_NEWLINE_AUTO_RETURN|windows.ENABLE_LVB_GRID_WORLDWIDE)
	return nil
}

func (c *consoleTty) Stop() error {
	_ = windows.SetConsoleMode(c.in, c.inMode)
	_ = windows.SetConsoleMode(c.out, c.outMode)
	_ = windows.FlushConsoleInputBuffer(c.in)
	return nil
}

// Drain ends the read in progress, which answers no bytes, and any after it until Start.
func (c *consoleTty) Drain() error { return windows.SetEvent(c.stop) }

func (c *consoleTty) Close() error {
	for _, handle := range []windows.Handle{c.in, c.out, c.stop} {
		if handle != 0 && handle != windows.InvalidHandle {
			_ = windows.CloseHandle(handle)
		}
	}
	return nil
}

func (c *consoleTty) NotifyResize(resized func()) {
	c.lock.Lock()
	defer c.lock.Unlock()
	c.resized = resized
}

func (c *consoleTty) WindowSize() (tcell.WindowSize, error) {
	var info windows.ConsoleScreenBufferInfo
	if err := windows.GetConsoleScreenBufferInfo(c.out, &info); err != nil {
		return tcell.WindowSize{}, err
	}
	window := info.Window
	return tcell.WindowSize{Width: int(window.Right-window.Left) + 1, Height: int(window.Bottom-window.Top) + 1}, nil
}

func (c *consoleTty) Read(buffer []byte) (int, error) {
	for len(c.pending) == 0 {
		event, err := windows.WaitForMultipleObjects([]windows.Handle{c.stop, c.in}, false, windows.INFINITE)
		if err != nil {
			return 0, err
		}
		if event == windows.WAIT_OBJECT_0 {
			return 0, nil
		}
		if err := c.readRecords(); err != nil {
			return 0, err
		}
	}
	read := copy(buffer, c.pending)
	c.pending = c.pending[read:]
	return read, nil
}

// readRecords takes the records that are there, as many as fit, and sets pending to what they
// sent, which may be nothing.
func (c *consoleTty) readRecords() error {
	var count, waiting uint32
	ok, _, err := procReadConsoleInput.Call(uintptr(c.in), uintptr(unsafe.Pointer(&c.records[0])),
		uintptr(len(c.records)), uintptr(unsafe.Pointer(&count)))
	if ok == 0 {
		return err
	}
	text := append(c.text[:0], c.held...)
	for _, record := range c.records[:count] {
		switch record.eventType {
		case windows.KEY_EVENT:
			text = c.keys.appendKey(text, record)
		case windows.WINDOW_BUFFER_SIZE_EVENT:
			c.lock.Lock()
			resized := c.resized
			c.lock.Unlock()
			if resized != nil {
				resized()
			}
		}
	}
	// The rest of a sequence cut short is among the records still waiting, and with none
	// waiting an Escape at the end is the key.
	cut := len(text)
	if windows.GetNumberOfConsoleInputEvents(c.in, &waiting) == nil && waiting > 0 {
		cut = unfinished(text)
	}
	c.held = append(c.held[:0], text[cut:]...)
	c.text, c.pending = text, c.keys.takeReleases(text[:cut])
	return nil
}

func (c *consoleTty) Write(text []byte) (int, error) {
	c.wide = c.wide[:0]
	for rest := text; len(rest) > 0; {
		character, size := utf8.DecodeRune(rest)
		c.wide = utf16.AppendRune(c.wide, character)
		rest = rest[size:]
	}
	for wide := c.wide; len(wide) > 0; {
		var written uint32
		if err := windows.WriteConsole(c.out, &wide[0], uint32(len(wide)), &written, nil); err != nil {
			return 0, err
		}
		wide = wide[written:]
	}
	return len(text), nil
}
