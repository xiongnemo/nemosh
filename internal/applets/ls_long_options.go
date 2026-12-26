package applets

import (
	"fmt"
	"strings"
)

// GNU's long options for ls, which busybox's has not and a Debian user types (coreutils' ls.c):
// --sort=WORD, --time=WORD, --format=WORD and --indicator-style=WORD, each the letter it stands for,
// a WORD GNU does not know refused as GNU refuses it, and the long names of the letters. --sort=none,
// and -U, leave the entries as the directory gives them, -r with them, as GNU's sort_none returns
// before reversing.

// What no letter spells, those that take a value first.
const (
	lsSort        = '\x01'
	lsTime        = '\x02'
	lsHide        = '\x03'
	lsFormat      = '\x04'
	lsIndicator   = '\x05'
	lsBlockSize   = '\x06'
	lsTimeStyleID = '\x07'
	lsColor       = '\x08'
	lsFullTime    = '\x0e'
	lsDirsFirst   = '\x0f'
	lsFileType    = '\x10'
	lsSI          = '\x11'
	lsZero        = '\x12'
	lsShowControl = '\x13'

	lsValued    = "wTI\x01\x02\x03\x04\x05\x06\x07"
	lsLongNames = " sort=\x01 time=\x02 hide=\x03 format=\x04 indicator-style=\x05 block-size=\x06 time-style=\x07 color=\x08? full-time=\x0e " +
		"group-directories-first=\x0f file-type=\x10 si=\x11 zero=\x12 show-control-chars=\x13"
)

// longWord reads args[index], a long option, answering how many words it took: by its whole name or
// any beginning no other shares, as GNU's getopt_long reads it.
func (o *lsOptions) longWord(args []string, index int) (int, error) {
	arg := args[index]
	name, value, present := strings.Cut(arg[2:], "=")
	letter, err := longOptionLetter(longNames("ls")+lsLongNames, name)
	if err != nil {
		return 0, err
	}
	used := 1
	switch {
	case letter == 0:
		return 0, unknownLongOption(arg)
	case letter == lsColor:
		o.color, err = parseColorWhen(value, present)
		return 1, err
	case !containsByte(lsValued, letter):
		if present {
			return 0, optionTakesNoArgument(name)
		}
	case !present:
		if index+1 >= len(args) {
			return 0, missingOptionArgument(name)
		}
		value, used = args[index+1], 2
	}
	switch letter {
	case lsSort:
		return used, o.sortWord(value)
	case lsTime:
		return used, o.timeWord(value)
	case lsHide:
		o.hidden = append(o.hidden, value)
	case lsFormat:
		return used, o.formatWord(value)
	case lsIndicator:
		return used, o.indicatorWord(value)
	case lsBlockSize:
		return used, o.setBlockSize(value)
	case lsTimeStyleID:
		o.timeStyle, err = lsTimeStyle(value)
		return used, err
	case lsFullTime:
		o.fullTime = true
		o.setLayout('l')
	case lsDirsFirst:
		o.dirsFirst = true
	case lsFileType:
		return used, o.indicatorWord("file-type")
	case lsSI:
		return used, o.setBlockSize("si")
	case lsZero:
		o.zero = true
		o.setLayout('1')
	case lsShowControl:
		o.printable, o.showControl = false, true
	case 'w', 'T', 'I':
		return used, o.valued(letter, value)
	default:
		return used, o.letter(letter)
	}
	return used, nil
}

// sortWord is --sort's WORD: the order -S, -t, -X or -v gives, or none, -U's.
func (o *lsOptions) sortWord(word string) error {
	switch word {
	case "none":
		o.sortKey, o.version, o.extension = lsSortNone, false, false
	case "time":
		o.sortKey = lsSortByTime
	case "size":
		o.sortKey = lsSortBySize
	case "extension":
		o.sortKey, o.version, o.extension = lsSortByName, false, true
	case "version":
		o.sortKey, o.version, o.extension = lsSortByName, true, false
	case "name":
		o.sortKey, o.version, o.extension = lsSortByName, false, false
	default:
		return lsInvalidArgument(word, "sort", "'none'", "'time'", "'size'", "'extension'", "'version'")
	}
	return nil
}

// timeWord is --time's WORD: -u's time, -c's, which is the birth time too, or the modification
// time, as GNU's newer ls names it.
func (o *lsOptions) timeWord(word string) error {
	switch word {
	case "atime", "access", "use":
		o.timeKey = lsAccessTime
	case "ctime", "status", "birth", "creation":
		o.timeKey = lsChangeTime
	case "mtime", "modification":
		o.timeKey = lsModifyTime
	default:
		return lsInvalidArgument(word, "time", "'atime', 'access', 'use'", "'ctime', 'status'", "'birth', 'creation'",
			"'mtime', 'modification'")
	}
	return nil
}

// formatWord is --format's WORD, the layout's letter spelled out.
func (o *lsOptions) formatWord(word string) error {
	switch word {
	case "across", "horizontal":
		o.setLayout('x')
	case "commas":
		o.setLayout('m')
	case "long", "verbose":
		o.setLayout('l')
	case "single-column":
		o.setLayout('1')
	case "vertical":
		o.setLayout('C')
	default:
		return lsInvalidArgument(word, "format", "'verbose', 'long'", "'commas'", "'horizontal', 'across'", "'vertical'", "'single-column'")
	}
	return nil
}

// indicatorWord is --indicator-style's WORD: -p's slash, -F's marks, those without the star, or none.
func (o *lsOptions) indicatorWord(word string) error {
	o.classify, o.slash, o.fileType = false, false, false
	switch word {
	case "none":
	case "slash":
		o.slash = true
	case "file-type":
		o.classify, o.fileType = true, true
	case "classify":
		o.classify = true
	default:
		return lsInvalidArgument(word, "indicator-style", "'none'", "'slash'", "'file-type'", "'classify'")
	}
	return nil
}

// lsInvalidArgument is GNU's argmatch refusal: the word, the option, and the words it takes.
func lsInvalidArgument(word, option string, valid ...string) error {
	return fmt.Errorf("invalid argument '%s' for '--%s'\nValid arguments are:\n  - %s", word, option, strings.Join(valid, "\n  - "))
}
