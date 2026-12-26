package applets

import (
	"strconv"
	"strings"

	"github.com/xiongnemo/nemosh/internal/proc"
)

// The columns, as data rather than as code.
//
// A table declared this way can be reordered by a configuration file, sorted by any of its
// entries and rendered by something that knows nothing about processes, none of which is true of
// a hand-written row formatter. It is also the only way the sort stays honest: the comparator
// lives beside the formatter, so a column cannot end up sorting by one thing and displaying
// another.

// topRow is one process as the view sees it: the sample, plus what was derived, plus what could
// only be learned by asking.
type topRow struct {
	Process proc.Process
	Rate    proc.ProcessRate
	Details proc.Details
	// FullPath asks for the executable's path rather than its bare name -- htop's `p`, and
	// on this platform the toggle between what a handle answered and what the table always
	// knows.
	FullPath bool
	// Tagged marks a row `space` has picked out.
	Tagged bool
	// Thread is set when this row is one thread beneath its process, which is what -H asks
	// for. Process stays the owning process, so every column that describes the process --
	// its name, its user -- keeps working without knowing about threads.
	Thread *proc.Thread
	// ThreadRate is that thread's own CPU.
	ThreadRate proc.ThreadRate
	// Depth is the indent in tree mode, and zero in every other.
	Depth int
	// MemoryShare is the working set over the machine's physical memory.
	MemoryShare float64
}

// topColumn is one column: what it is called, how wide, how to render a row, and how to order
// two rows by it.
//
// Width is exact, not a hint, and both forms honour it. That is the whole of what makes the table
// readable: tview sizes a column to the widest cell it can *see*, so scrolling past a process with
// a long name used to shift every column to its right, and scrolling back shifted them back. A
// table that reflows while being read cannot be read. So each width is chosen to hold the widest
// value its formatter can produce -- TestTopColumns_widthsHoldEveryValue checks that claim rather
// than trusting it -- and anything wider is cut and marked with a `+`, which is top's convention.
type topColumn struct {
	Key    string
	Header string
	Width  int
	// Right says the cell is right-aligned, which every number is and no name is.
	Right bool
	// Description is one line explaining what the figure means, shown in the help panel.
	//
	// Every column has one, and the reason is a report from someone using it: the headers are
	// four letters each and several of them name Windows concepts that have no POSIX
	// counterpart. A monitor whose columns can only be understood by reading its source is a
	// monitor with a legend missing, and RSS against PRIV against COMMIT is the clearest case
	// -- three memory numbers, all different, none of them self-explanatory.
	Description string
	// ProcessOnly says the figure exists per process and not per thread, so a thread row
	// leaves it blank. Repeating the process's memory on each of its thirty threads would
	// read as thirty processes using that much.
	ProcessOnly bool
	// Ascending says a first press sorts this column upwards.
	//
	// The rule is the difference between a magnitude and a name. Sorting by CPU or memory is
	// asking "what is using the most", so the largest comes first; sorting by pid or by command
	// is asking to read the list in order, so it goes in reading order. Without this, pressing
	// N put pid 65000 at the top and looked as though nothing useful had happened.
	Ascending bool
	Cell      func(row topRow) string
	// Less orders two rows ascending. Sorting descending is the view's business, not the
	// column's, so there is one comparator per column rather than two.
	Less func(a, b topRow) bool
}

// topColumns is every column this can show, in the order a default layout uses.
//
// Windows-only extras are in here on purpose. HANDLES has no POSIX counterpart and is one of the
// most useful numbers on this platform -- a handle leak is the commonest way a Windows process
// misbehaves, and nothing else in the shell can show it.
var topColumns = []topColumn{
	{
		Key: "pid", Header: "PID",
		Description: "Process id. Windows reuses these, so a row is really identified by id *and* start time", Width: 7, Right: true, Ascending: true,
		// The thread id on a thread row, which is what htop puts here too. Windows draws
		// process and thread ids from one pool, so the two can never collide.
		Cell: func(r topRow) string { return strconv.Itoa(r.id()) },
		Less: func(a, b topRow) bool { return a.id() < b.id() },
	},
	{
		Key: "ppid", Header: "PPID",
		Description: "Id of the process that started this one. Windows never reparents, so a dead parent leaves a stale number", Width: 7, Right: true, Ascending: true,
		Cell: func(r topRow) string { return strconv.Itoa(r.Process.PPID) },
		Less: func(a, b topRow) bool { return a.Process.PPID < b.Process.PPID },
	},
	{
		Key: "user", Header: "USER",
		Description: "Account that owns the process. Blank where the handle was refused, which is most rows that are not yours", Width: 10, Ascending: true,
		// Empty rather than a guess where the handle was refused; the header stays so the
		// reader can see the column exists and that this row would not answer.
		Cell: func(r topRow) string { return r.Details.User },
		Less: func(a, b topRow) bool { return a.Details.User < b.Details.User },
	},
	{
		Key: "pri", Header: "PRI",
		Description: "Windows priority class, not a nice value: idle, below, norm, above, high, real. F7 and F8 step it", Width: 5,
		Cell: func(r topRow) string { return topPriority(r.priority()) },
		Less: func(a, b topRow) bool { return a.priority() < b.priority() },
	},
	{
		Key: "state", Header: "S",
		Description: "State, derived from the threads because Windows has none for a process. R running, S sleeping, D in an uninterruptible wait, T suspended, ? unknown", Width: 1, Ascending: true,
		Cell: func(r topRow) string {
			if r.Thread != nil {
				return string(rune(r.state()))
			}
			if r.Process.State == 0 {
				// Never from a real sample -- stateFromThreads answers StateUnknown
				// when it cannot tell -- but a zero here writes a NUL byte to the
				// terminal, which draws as nothing and takes the column with it.
				return string(rune(proc.StateUnknown))
			}
			return string(rune(r.Process.State))
		},
		Less: func(a, b topRow) bool { return a.Process.State < b.Process.State },
	},
	{
		Key: "cpu", Header: "CPU%",
		Description: "Share of the *whole machine* since the last sample, so 100% means every processor at once", Width: 5, Right: true,
		Cell: func(r topRow) string { return topPercent(r.cpu()) },
		Less: func(a, b topRow) bool { return a.cpu() < b.cpu() },
	},
	{
		Key: "mem", Header: "MEM%",
		Description: "Working set as a share of physical memory", Width: 5, ProcessOnly: true, Right: true,
		Cell: func(r topRow) string { return topPercent(r.MemoryShare) },
		Less: func(a, b topRow) bool { return a.MemoryShare < b.MemoryShare },
	},
	{
		Key: "rss", Header: "RSS",
		Description: "Working set: physical memory mapped now, shared pages included. Sums to more than the machine has", Width: 5, ProcessOnly: true, Right: true,
		Cell: func(r topRow) string { return topBytes(r.Process.WorkingSet) },
		Less: func(a, b topRow) bool { return a.Process.WorkingSet < b.Process.WorkingSet },
	},
	{
		Key: "virt", Header: "VIRT",
		Description: "Address space the process has reserved, used or not: a 64-bit program may reserve terabytes and use none", Width: 5, ProcessOnly: true, Right: true,
		Cell: func(r topRow) string { return topBytes(r.Process.Virtual) },
		Less: func(a, b topRow) bool { return a.Process.Virtual < b.Process.Virtual },
	},
	{
		Key: "private", Header: "PRIV",
		Description: "Private working set: physical memory not shared with anything. This is what Task Manager calls Memory", Width: 5, ProcessOnly: true, Right: true,
		Cell: func(r topRow) string { return topBytes(r.Process.PrivateWorkingSet) },
		Less: func(a, b topRow) bool { return a.Process.PrivateWorkingSet < b.Process.PrivateWorkingSet },
	},
	{
		Key: "commit", Header: "COMMIT",
		Description: "Private committed memory: what the system has promised this process, resident or paged out", Width: 6, ProcessOnly: true, Right: true,
		Cell: func(r topRow) string { return topBytes(r.Process.Commit) },
		Less: func(a, b topRow) bool { return a.Process.Commit < b.Process.Commit },
	},
	{
		Key: "thr", Header: "THR",
		Description: "Threads. -H puts each one on a row of its own", Width: 5, ProcessOnly: true, Right: true,
		Cell: func(r topRow) string { return strconv.Itoa(r.Process.Threads) },
		Less: func(a, b topRow) bool { return a.Process.Threads < b.Process.Threads },
	},
	{
		Key: "handles", Header: "HND",
		Description: "Open handles. A number that only ever climbs is the commonest Windows leak, and nothing else here shows it", Width: 6, ProcessOnly: true, Right: true,
		Cell: func(r topRow) string { return strconv.Itoa(r.Process.Handles) },
		Less: func(a, b topRow) bool { return a.Process.Handles < b.Process.Handles },
	},
	// The IO columns are named IO and not DISK, and the difference is not pedantry.
	//
	// ntop calls its equivalent "Disk R/W" and htop calls its own DISKREAD, but on Linux htop
	// reads /proc/pid/io's read_bytes, which really is block IO that reached a device. The
	// Windows process table has no such split: ReadTransferCount is every byte the process read
	// through any handle -- a file, a pipe, a socket, the console -- and calling that "disk"
	// would make a chatty network client look like it was thrashing the drive. Per-process
	// disk-only figures come from ETW's Kernel-Disk provider, which needs a privilege this
	// deliberately does not ask for. See docs/design/process-view.md.
	{
		Key: "read", Header: "IORD/s",
		Description: "Bytes read per second through *any* handle: file, pipe, socket, console. Not disk-only -- Windows does not separate them", Width: 6, ProcessOnly: true, Right: true,
		Cell: func(r topRow) string { return topRate(r.Rate.ReadBytesPerSecond) },
		Less: func(a, b topRow) bool { return a.Rate.ReadBytesPerSecond < b.Rate.ReadBytesPerSecond },
	},
	{
		Key: "write", Header: "IOWR/s",
		Description: "Bytes written per second, through any handle. See IORD/s", Width: 6, ProcessOnly: true, Right: true,
		Cell: func(r topRow) string { return topRate(r.Rate.WriteBytesPerSecond) },
		Less: func(a, b topRow) bool { return a.Rate.WriteBytesPerSecond < b.Rate.WriteBytesPerSecond },
	},
	{
		// Other is ioctls and device control -- everything that is neither a read nor a
		// write. Small for most processes and the whole story for a few, which is why the
		// table reports it separately rather than folding it into the other two.
		Key: "other", Header: "IOOT/s",
		Description: "Bytes moved per second by anything that is neither a read nor a write, such as device control", Width: 6, ProcessOnly: true, Right: true,
		Cell: func(r topRow) string { return topRate(r.Rate.OtherBytesPerSecond) },
		Less: func(a, b topRow) bool { return a.Rate.OtherBytesPerSecond < b.Rate.OtherBytesPerSecond },
	},
	{
		// Operations rather than bytes: the count that explains a machine which is busy
		// without moving much data.
		Key: "iops", Header: "IOPS",
		Description: "IO operations per second, all three kinds together. High with low byte rates means many small calls", Width: 6, ProcessOnly: true, Right: true,
		Cell: func(r topRow) string { return topCount(topRowIOPS(r)) },
		Less: func(a, b topRow) bool { return topRowIOPS(a) < topRowIOPS(b) },
	},
	{
		Key: "readops", Header: "RDOP/s",
		Description: "Read calls per second, however small each one was", Width: 6, ProcessOnly: true, Right: true,
		Cell: func(r topRow) string { return topCount(r.Rate.ReadOpsPerSecond) },
		Less: func(a, b topRow) bool { return a.Rate.ReadOpsPerSecond < b.Rate.ReadOpsPerSecond },
	},
	{
		Key: "writeops", Header: "WROP/s",
		Description: "Write calls per second", Width: 6, ProcessOnly: true, Right: true,
		Cell: func(r topRow) string { return topCount(r.Rate.WriteOpsPerSecond) },
		Less: func(a, b topRow) bool { return a.Rate.WriteOpsPerSecond < b.Rate.WriteOpsPerSecond },
	},
	{
		Key: "time", Header: "TIME+",
		Description: "CPU used since it started, as minutes:seconds.hundredths. Switches to hours and then days rather than overflow", Width: 10, Right: true,
		Cell: func(r topRow) string { return topCPUTime(r.cpuTime()) },
		Less: func(a, b topRow) bool { return a.cpuTime() < b.cpuTime() },
	},
	{
		Key: "command", Header: "COMMAND",
		Description: "Executable name. `p` swaps it for the full path, which needs a handle and is blank where that was refused", Width: 0, Ascending: true,
		// Width zero means the rest of the line. The command is last for that reason, and
		// because it is the only column whose length nobody can predict.
		Cell: func(r topRow) string {
			indent := strings.Repeat(" ", r.Depth*2)
			tag := ""
			if r.Tagged {
				tag = "* "
			}
			if r.FullPath {
				return indent + tag + r.Details.Command(r.Process.Name)
			}
			// The bare name by default, because a full Chrome command line is two
			// thousand characters and buries every other row's name.
			return indent + tag + r.Process.Name
		},
		Less: func(a, b topRow) bool { return a.Process.Name < b.Process.Name },
	},
}

// topRowIOPS is every IO operation a second, which is the one number a person means by "is this
// process hammering the disk".
func topRowIOPS(r topRow) float64 {
	return r.Rate.ReadOpsPerSecond + r.Rate.WriteOpsPerSecond + r.Rate.OtherOpsPerSecond
}

// topDefaultColumns is the layout for a narrow terminal, and the base of the wider ones.
//
// Not every column: nineteen of them do not fit on an eighty-column terminal, and a default that
// needs a wide window is a default that looks broken.
var topDefaultColumns = []string{"pid", "user", "pri", "state", "cpu", "mem", "rss", "thr", "time", "command"}

// topLayoutForWidth is what to show in a terminal this wide.
//
// The columns follow the window, which is what `ls` here already does with its grid and is the only
// way the IO figures are ever seen: there is no configuration file yet, so a fixed default means the
// six IO columns exist and nobody can look at them. Widen the window and they appear.
//
// The thresholds are the widths at which the added columns still leave the command room to be read
// -- TestTopLayout_everyTierLeavesRoomForTheCommand pins that rather than trusting the arithmetic.
func topLayoutForWidth(width int) []string {
	layout := topDefaultColumns
	if width >= topIOLayoutWidth {
		layout = append(append([]string{}, layout[:len(layout)-1]...), "read", "write", "command")
	}
	if width >= topFullLayoutWidth {
		layout = append(append([]string{}, layout[:len(layout)-1]...), "iops", "handles", "command")
	}
	return layout
}

const (
	// topIOLayoutWidth is where the two IO byte columns fit, and topFullLayoutWidth where the
	// operation count and the handle count do as well.
	topIOLayoutWidth   = 104
	topFullLayoutWidth = 124
)

// columnByKey finds a column by name, which is how a configuration file names one.
func columnByKey(key string) (topColumn, bool) {
	for _, column := range topColumns {
		if column.Key == key {
			return column, true
		}
	}
	return topColumn{}, false
}

// resolveColumns turns a list of keys into columns, ignoring names this build does not have.
//
// Ignoring rather than refusing, because a configuration file written against a later version
// should degrade to a working table rather than to an error at startup. Anything unknown is
// reported to the caller so it can be said once rather than guessed at.
func resolveColumns(keys []string) ([]topColumn, []string) {
	var columns []topColumn
	var unknown []string
	for _, key := range keys {
		if column, ok := columnByKey(key); ok {
			columns = append(columns, column)
			continue
		}
		unknown = append(unknown, key)
	}
	if len(columns) == 0 {
		columns, _ = resolveColumns(topDefaultColumns)
	}
	return columns, unknown
}
