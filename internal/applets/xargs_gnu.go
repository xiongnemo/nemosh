package applets

import (
	"fmt"
	"strconv"
	"strings"
)

// GNU's xargs options, which busybox's has not and a Debian user types (findutils' xargs.c):
// -d DELIM ends an item at DELIM alone, as -0 does at a NUL, an empty one too, quotes and a
// backslash being ordinary; -L N is no more than N lines that are not blank to a command line, a
// line ending in a blank going on into the next, and -l[N] is -L with 1 for no N. Of -L and -n,
// the later counts, as GNU's warns and has it. Their long spellings are --delimiter and
// --max-lines, and GNU's other long names come to the letters busybox's has.

// xargsLongOptions are GNU's long names that are a letter here, and whether each takes a value.
var xargsLongOptions = [...]struct {
	name, letter string
	valued       bool
}{
	{"delimiter", "d", true}, {"max-lines", "L", true}, {"max-args", "n", true}, {"max-chars", "s", true},
	{"max-procs", "P", true}, {"arg-file", "a", true}, {"null", "0", false}, {"verbose", "t", false},
	{"interactive", "p", false}, {"exit", "x", false},
}

// xargsLongOption is the letters a GNU long option is, and how many words of args it took: none
// when it is not one. --max-lines alone is -L 1, as GNU's optional argument has it.
func xargsLongOption(args []string) ([]string, int) {
	name, value, attached := strings.Cut(strings.TrimPrefix(args[0], "--"), "=")
	for _, option := range xargsLongOptions {
		switch {
		case option.name != name:
			continue
		case !option.valued:
			return []string{"-" + option.letter}, 1
		case name == "max-lines" && !attached:
			return []string{"-L", "1"}, 1
		case attached:
			return []string{"-" + option.letter, value}, 1
		case len(args) > 1:
			return []string{"-" + option.letter, args[1]}, 2
		}
	}
	return nil, 0
}

// xargsDelimiter is -d's DELIM, GNU's: one character, or an escape -- \a \b \f \n \r \t \v \\,
// \NNN in octal, \0 among them, or \xHH in hex.
func xargsDelimiter(text string) (byte, error) {
	if len(text) == 1 {
		return text[0], nil
	}
	if len(text) == 2 && text[0] == '\\' {
		if index := strings.IndexByte(`abfnrtv\`, text[1]); index >= 0 {
			return "\a\b\f\n\r\t\v\\"[index], nil
		}
	}
	base, digits := 8, strings.TrimPrefix(text, `\`)
	if strings.HasPrefix(digits, "x") {
		base, digits = 16, digits[1:]
	}
	value, err := strconv.ParseUint(digits, base, 8)
	if !strings.HasPrefix(text, `\`) || digits == "" || err != nil {
		return 0, fmt.Errorf("invalid input delimiter specification %s: the delimiter must be either a single character or an escape sequence starting with \\", text)
	}
	return byte(value), nil
}

// xargsLines is -L's N, at least 1, as GNU's has it.
func xargsLines(text string) (int, error) {
	if value, err := strconv.ParseUint(text, 10, 32); err == nil && value == 0 {
		return 0, fmt.Errorf("value 0 for -L option should be >= 1")
	}
	return xargsCount(text)
}

// laterOption is whether -L came after -n among words, the options alone, which makes it the one
// that counts.
func laterOption(words []string) bool {
	later := false
	for index := 0; index < len(words); index++ {
		word := words[index]
		switch {
		case strings.HasPrefix(word, "-L"):
			later = true
		case strings.HasPrefix(word, "-n"):
			later = false
		}
		if len(word) == 2 && strings.IndexByte(xargsValued, word[1]) >= 0 {
			index++
		}
	}
	return later
}
