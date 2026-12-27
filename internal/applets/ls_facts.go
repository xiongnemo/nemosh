package applets

import (
	"fmt"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
)

// What the long form, -i, -s and the -c and -u times show of an entry beyond its FileInfo comes
// from the stat busybox-w32 makes of it, stat's hostStatRecord: a directory's links are two and
// one for each directory in it, as count_subdirs counts them, where Windows says 1; the inode is
// the file's index on its volume; the blocks are 512-byte ones, whole 4096-byte blocks of what
// the file holds; the change time is when the file was made. `total` added up each entry's size
// in kilobytes, so three one-byte files were `total 3` where busybox's st_blocks make them
// `total 12`, and every directory had one link. An entry the shell provides, or one that cannot
// be asked, keeps what its FileInfo says.

// lsNeedsFacts says whether the listing asks an entry for more than its FileInfo holds.
func lsNeedsFacts(options lsOptions) bool {
	return options.long || options.inode || options.blocks || options.timeKey != lsModifyTime
}

// recordLsFacts makes the stat of each entry the listing needs one of.
func recordLsFacts(items []lsEntry, options lsOptions) {
	if !lsNeedsFacts(options) {
		return
	}
	askInParts(len(items), func(index int) {
		item := &items[index]
		if item.recorded || item.device {
			return
		}
		// What the listing, or the operand's stat, already said of a file not followed is not
		// asked again: GetFileAttributesEx of every entry was a third of the time over System32.
		// A device the shell provides is described by no Windows file, and is asked as before.
		var record statRecord
		var err error
		if _, onDisk := item.info.Sys().(*syscall.Win32FileAttributeData); onDisk && !item.followed {
			record, err = hostStatRecordListed(item.path, options.umask, item.info)
		} else {
			record, err = hostStatRecord(item.path, item.followed, options.umask)
		}
		item.record, item.recorded = record, err == nil
	})
}

// askInParts does ask for each of count things, a few at a time where there are many: what a file
// is asked is a wait on the disk's driver and whatever watches it, a virus scanner say, which take
// several at once.
func askInParts(count int, ask func(index int)) {
	askers := min(count/lsAskedEach, lsAskers, runtime.GOMAXPROCS(0))
	if askers < 2 {
		for index := range count {
			ask(index)
		}
		return
	}
	var next atomic.Int64
	var group sync.WaitGroup
	for range askers {
		group.Go(func() {
			for index := int(next.Add(1)) - 1; index < count; index = int(next.Add(1)) - 1 {
				ask(index)
			}
		})
	}
	group.Wait()
}

const (
	// lsAskers is how many ask at once at most, and lsAskedEach how many files make one worth having.
	lsAskers    = 8
	lsAskedEach = 2
)

// longFacts are the mode, size and link target -l prints, from the entry's stat where it has
// one, which has asked all of them: the first bytes of a file for its execute bits, its handle
// for whether others may open it, a link for what it holds. Asked again here, a file's first
// bytes were read twice and a link read twice. The size is the stat's too: a directory's, which
// a listing reports as 0, where GetFileAttributesEx says what busybox-w32's stat says, 4096 or
// 16384; and a file's, which a listing may report as it was before a write still under way.
func (e lsEntry) longFacts(options lsOptions) (mode, size, target string, link bool) {
	kind := e.record.mode & statTypeMask
	if e.recorded && (kind == statRegular || kind == statDirectory || kind == statLink) {
		size = lsSizeText(e.record.size, options)
		if kind == statLink {
			// `lrwxrwxrwx` whatever the target's bits: a link's are consulted for nothing, and
			// every ls prints them wide open.
			return "lrwxrwxrwx", size, filepath.ToSlash(e.record.target), true
		}
		return statModeString(e.record.mode), size, "", false
	}
	mode, size = lsModeString(e.path, e.info, options.umask), lsSizeText(e.info.Size(), options)
	if target, ok := linkTarget(e.path, e.info); ok {
		return "lrwxrwxrwx", lsSizeText(int64(len(target)), options), target, true
	}
	return mode, size, "", false
}

// owner is the -l owner column: the account the entry's stat read through its handle, or the one
// longEntryOwner asks for, which opened the file again for it.
func (e lsEntry) owner() string {
	if e.recorded && e.record.account != "" {
		return e.record.account
	}
	return longEntryOwner(e.path, e.info)
}

func (e lsEntry) links() uint64 {
	if e.recorded {
		return e.record.links
	}
	if count, ok := fileLinkCount(e.path); ok {
		return uint64(count)
	}
	return 1
}

// ids are the owner's and the group's numbers, which -n shows: the current user's for an entry
// the shell provides, as busybox's synthetic stat gives a device the caller's.
func (e lsEntry) ids() (uint32, uint32) {
	if e.recorded {
		return e.record.uid, e.record.gid
	}
	id := uint32(currentUserID())
	return id, id
}

// blocks is the entry's 512-byte blocks.
func (e lsEntry) blocks() int64 {
	if e.recorded {
		return e.record.blocks
	}
	return (e.info.Size() + 511) / 512
}

// lsEntryPrefix is the columns -i and -s put before an entry, as display_single prints them: the
// inode in nineteen, and the blocks in kilobytes in six, or -h's size of them in seven.
func lsEntryPrefix(entry lsEntry, options lsOptions) string {
	prefix := ""
	if options.inode {
		prefix += fmt.Sprintf("%19d ", entry.record.inode)
	}
	if options.blocks {
		if options.unit.given() {
			prefix += fmt.Sprintf("%6s ", options.unit.text(entry.blocks()*512))
		} else if options.human {
			prefix += fmt.Sprintf("%7s ", lsHumanSize(entry.blocks()*512, true))
		} else {
			prefix += fmt.Sprintf("%6d ", entry.blocks()/2)
		}
	}
	return prefix
}

// lsTotal is the `total` line that heads a directory's listing under -l or -s: its entries'
// blocks in kilobytes, rounded up once over the whole of them, as calculate_blocks adds them,
// and under -h that many kilobytes with no fraction, left in seven.
func lsTotal(items []lsEntry, options lsOptions) string {
	blocks := int64(1)
	for _, item := range items {
		blocks += item.blocks()
	}
	kilobytes := blocks / 2
	if options.unit.given() {
		return "total " + options.unit.text((blocks-1)*512)
	}
	if options.human {
		return fmt.Sprintf("total %-7s", lsHumanSize(kilobytes*1024, false))
	}
	return fmt.Sprintf("total %d", kilobytes)
}

// lsSizeText is the size column's text: the bytes, or -h's size of them.
func lsSizeText(size int64, options lsOptions) string {
	if options.unit.given() {
		return options.unit.text(size)
	}
	if options.human {
		return lsHumanSize(size, true)
	}
	return fmt.Sprintf("%d", size)
}

// lsHumanSize is busybox's make_human_readable_str: under 1024 the number alone, and otherwise
// the number of the largest unit it reaches with one digit of fraction, rounded, `4.0K` and
// `1.5K` -- or with none, rounded up from half, where fraction is false. `4K` was printed for
// 4096, as GNU's -h prints it.
func lsHumanSize(size int64, fraction bool) string {
	if size == 0 {
		return "0"
	}
	value, tenth, unit := uint64(size), uint64(0), ""
	for _, next := range []string{"K", "M", "G", "T", "P", "E"} {
		if value < 1024 {
			break
		}
		tenth = (value%1024*10 + 512) / 1024
		value, unit = value/1024, next
	}
	if tenth >= 10 {
		value, tenth = value+1, 0
	}
	switch {
	case unit == "":
		return fmt.Sprintf("%d", value)
	case !fraction:
		if tenth >= 5 {
			value++
		}
		return fmt.Sprintf("%d%s", value, unit)
	}
	return fmt.Sprintf("%d.%d%s", value, tenth, unit)
}
