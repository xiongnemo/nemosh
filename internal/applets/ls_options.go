package applets

import (
	"math"
	"strings"
	"time"
)

// lsSortKey is which column the listing is ordered by. The options are mutually
// exclusive and the **last one given wins**, which is what GNU documents and
// what busybox-w32 does -- measured 2026-08-22: `ls -S -t` orders by time and
// `ls -t -S` by size.
type lsSortKey byte

const (
	lsSortByName lsSortKey = iota
	lsSortByTime
	lsSortBySize
	// lsSortNone is GNU's -U and --sort=none: the order the directory gives.
	lsSortNone
)

// lsTimeKey is which of a file's times -l shows and -t orders by: -c the change time, which on
// Windows is when the file was made, as busybox-w32's st_ctime is, and -u when it was last
// read. Of the two the last given wins, and without -l either orders by itself.
type lsTimeKey byte

const (
	lsModifyTime lsTimeKey = iota
	lsChangeTime
	lsAccessTime
)

// lsFollow is which symbolic links are followed: those named on the command line, unless the
// listing asks about entries themselves; only those, -H; or every one, -L.
type lsFollow byte

const (
	lsFollowOperands lsFollow = iota
	lsFollowNamed
	lsFollowAll
)

type lsOptions struct {
	all bool
	// almostAll is -A: hidden entries, but not `.` and `..`. -a beats it in
	// either order, which is busybox's rule rather than GNU's -- measured, and
	// the simpler of the two to explain.
	almostAll bool
	// allTimes and almostTimes count -a and -A: the same letter twice lists a hidden file but
	// not one that is System as well, busybox-w32's -aa and -AA; see ls_hidden_windows.go.
	allTimes, almostTimes int
	long                  bool
	human                 bool
	color                 colorWhen
	colored               bool
	// palette is LS_COLORS read, when it is set, and colours in GNU's way; see ls_palette.go.
	palette *lsPalette
	// onePerLine is -1, forceColumns -C and across -x, columns filled a row at a time. None
	// decides the layout on its own: the destination does, and these override it. Of -C, -x
	// and -l the last given wins, and of -1 and -C or -x; see ls_columns.go.
	onePerLine, forceColumns, across bool
	width                            int
	sortKey                          lsSortKey
	// version and extension are -v and -X: they order what the sort key leaves tied, and the
	// name what they leave tied, as busybox's sortcmp does.
	version, extension bool
	// dirsFirst is --group-directories-first.
	dirsFirst bool
	// reverse is -r, which reverses whatever order the sort key produced,
	// including the name tie-break.
	reverse bool
	// recursive is -R, and directoryItself is -d: the two opposite answers to
	// "what does a directory operand mean".
	recursive       bool
	directoryItself bool
	// classify is -F, appending one character that says what an entry is, and slash -p,
	// which appends a directory's `/` and nothing else.
	classify, slash bool
	// fileType is GNU's --file-type, -F without its star.
	fileType bool
	// commas is -m, noGroup -o and -G, escaped -b, noBackups -B, ignored each -I's PATTERN and hidden
	// each --hide's, unit --block-size's and --si's, and zero --zero, lines that end in NUL: GNU's, in
	// ls_gnu.go.
	commas, noGroup, escaped, noBackups, zero, showControl bool
	ignored, hidden                                        []string
	unit                                                   lsUnit
	// groupOnly is -g, the long form without the owner, and numeric -n, ids for names.
	groupOnly, numeric bool
	// inode and blocks are -i and -s, each a column before the name.
	inode, blocks bool
	// quote is -Q, a name in double quotes with C escapes, and printable -q, a `?` for what
	// cannot be shown; see ls_names.go.
	quote, printable bool
	timeKey          lsTimeKey
	fullTime         bool
	// timeStyle is GNU's --time-style, "" for none; see ls_time_style.go.
	timeStyle string
	follow    lsFollow
	// umask is the shell's, which the mode column is made up through; see lsModeString.
	umask uint32
	// zone is the one times are written in, or nil for Windows'; see zoneOf.
	zone *time.Location
}

// lsShowsDotEntries reports whether `.` and `..` belong in the listing. -A asks
// for the hidden entries without them, which is the whole difference between the
// two options.
func (o lsOptions) lsShowsDotEntries() bool { return o.all }

// lsShowsHidden reports whether a name beginning with a dot is listed at all.
func (o lsOptions) lsShowsHidden() bool { return o.all || o.almostAll }

// lsArgs splits the options from the operands, which with permute they may follow, as getopt
// lets them: `ls dir -l`.
func lsArgs(args []string, permute bool) (lsOptions, []string, error) {
	var options lsOptions
	var operands []string
	index := 0
	for index < len(args) {
		arg := args[index]
		if arg == "--" {
			index++
			break
		}
		if len(arg) <= 1 || arg[0] != '-' {
			if !permute {
				break
			}
			operands = append(operands, arg)
			index++
			continue
		}
		used, err := options.word(args, index)
		if err != nil {
			return lsOptions{}, nil, err
		}
		index += used
	}
	// Without -l, -c and -u order by the time they choose, as busybox's do.
	if !options.long && options.timeKey != lsModifyTime && options.sortKey == lsSortByName {
		options.sortKey = lsSortByTime
	}
	return options, append(operands, args[index:]...), nil
}

// word reads one word of options, answering how many words it took: two when -w, -T or -I takes
// the next. `--color` used to be read as `-`, `-c`, `-o` and refused as the bare `-` it started with.
func (o *lsOptions) word(args []string, index int) (int, error) {
	arg := args[index]
	if strings.HasPrefix(arg, "--") {
		return o.longWord(args, index)
	}
	for position := 1; position < len(arg); position++ {
		letter := arg[position]
		if !containsByte("wTI", letter) {
			if err := o.letter(letter); err != nil {
				return 0, err
			}
			continue
		}
		// -w, -T and GNU's -I take the rest of the word or the next one.
		value, used := arg[position+1:], 1
		if value == "" {
			if index+1 >= len(args) {
				return 0, missingOptionArgument(string(letter))
			}
			value, used = args[index+1], 2
		}
		return used, o.valued(letter, value)
	}
	return 1, nil
}

// setWidth is -w, 0 no limit, as busybox's is.
func (o *lsOptions) setWidth(width int) {
	o.width = width
	if width == 0 {
		o.width = math.MaxInt32
	}
}

func (o *lsOptions) letter(letter byte) error {
	switch letter {
	case 'a':
		o.all, o.allTimes = true, o.allTimes+1
	case 'A':
		o.almostAll, o.almostTimes = true, o.almostTimes+1
	case 'l', 'C', 'x', '1', 'm':
		o.setLayout(letter)
	case 'g', 'n':
		// Each is the long form, as busybox's getopt makes them imply -l.
		o.groupOnly, o.numeric = o.groupOnly || letter == 'g', o.numeric || letter == 'n'
		o.setLayout('l')
	case 'o', 'G':
		// GNU's: -o is the long form, and -G what it leaves out alone.
		o.noGroup = true
		if letter == 'o' {
			o.setLayout('l')
		}
	case 'h':
		o.human, o.unit = true, lsUnit{}
	case 't':
		o.sortKey = lsSortByTime
	case 'S':
		o.sortKey = lsSortBySize
	case 'U':
		// GNU's, --sort=none, which busybox's has not.
		o.sortKey, o.version, o.extension = lsSortNone, false, false
	case 'f':
		// GNU's, for a directory too large to sort: all of it, as it comes.
		o.all, o.allTimes = true, max(o.allTimes, 1)
		o.sortKey, o.version, o.extension = lsSortNone, false, false
	case 'B':
		o.noBackups = true
	case 'b':
		o.escaped, o.quote = true, false
	case 'N':
		o.escaped, o.quote, o.printable = false, false, false
	case 'v':
		o.version = true
	case 'X':
		o.extension = true
	case 'c':
		o.timeKey = lsChangeTime
	case 'u':
		o.timeKey = lsAccessTime
	case 'r':
		o.reverse = true
	case 'R':
		o.recursive = true
	case 'd':
		o.directoryItself = true
	case 'F':
		o.classify, o.fileType = true, false
	case 'p':
		o.slash = true
	case 'i':
		o.inode = true
	case 's':
		o.blocks = true
	case 'Q':
		o.quote, o.escaped = true, false
	case 'q':
		o.printable = true
	case 'L':
		o.follow = lsFollowAll
	case 'H':
		o.follow = lsFollowNamed
	case 'k':
		// -k is the size in kilobytes, which -s already is; busybox takes it and ignores it.
	default:
		// Still refused by name: -Z is an SELinux context no Windows file has, and -D is for Emacs.
		return invalidOption(letter)
	}
	return nil
}

// setLayout is busybox's getopt pairs for the layout, with GNU's -m: -C, -x, -m and -l each undo the others,
// and -1 undoes -C and -x as they undo it, so of each pair the last given wins -- `ls -l -C`
// is columns. -l beats -1 in either order, which is what busybox does too.
func (o *lsOptions) setLayout(letter byte) {
	o.commas = letter == 'm'
	switch letter {
	case 'm':
		o.forceColumns, o.across, o.long, o.onePerLine = false, false, false, false
	case 'l':
		o.long, o.forceColumns, o.across = true, false, false
	case 'C':
		o.forceColumns, o.across, o.long, o.onePerLine = true, false, false, false
	case 'x':
		o.across, o.forceColumns, o.long, o.onePerLine = true, false, false, false
	case '1':
		o.onePerLine, o.forceColumns, o.across = true, false, false
	}
}
