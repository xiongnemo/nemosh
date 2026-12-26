package applets

import (
	"fmt"
	"strings"
)

// GNU's long options for ls, which busybox's has not and a Debian user types (coreutils' ls.c):
// --sort=WORD and --time=WORD, each the letter it stands for, a WORD GNU does not know refused
// as GNU refuses it, and the long names of the letters ls has. --sort=none, and -U, leave the
// entries as the directory gives them, -r with them, as GNU's sort_none returns before reversing.

// lsLetterNames are GNU's long names for letters ls has.
var lsLetterNames = [...]struct {
	name   string
	letter byte
}{
	{"all", 'a'}, {"almost-all", 'A'}, {"reverse", 'r'}, {"human-readable", 'h'}, {"recursive", 'R'},
	{"directory", 'd'}, {"classify", 'F'}, {"inode", 'i'}, {"size", 's'}, {"numeric-uid-gid", 'n'},
	{"dereference", 'L'}, {"dereference-command-line", 'H'}, {"quote-name", 'Q'}, {"hide-control-chars", 'q'},
}

// gnuLongOption reads one of GNU's long options, answering how many words it took and whether
// it was one.
func (o *lsOptions) gnuLongOption(args []string, index int, name, value string, present bool) (int, bool, error) {
	for _, alias := range lsLetterNames {
		if alias.name == name && !present {
			return 1, true, o.letter(alias.letter)
		}
	}
	if name != "sort" && name != "time" {
		return 0, false, nil
	}
	used := 1
	if !present {
		if index+1 >= len(args) {
			return 0, true, missingOptionArgument(name)
		}
		value, used = args[index+1], 2
	}
	if name == "sort" {
		return used, true, o.sortWord(value)
	}
	return used, true, o.timeWord(value)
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

// lsInvalidArgument is GNU's argmatch refusal: the word, the option, and the words it takes.
func lsInvalidArgument(word, option string, valid ...string) error {
	return fmt.Errorf("invalid argument '%s' for '--%s'\nValid arguments are:\n  - %s", word, option, strings.Join(valid, "\n  - "))
}
