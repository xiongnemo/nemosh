package runtime

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// The options `read` takes.
//
// Until now it took none, and that was not a missing feature so much as a silent
// wrong answer: `read -r line` assigned the line to a variable literally named
// `-r` and left `line` empty, so `while read -r line` -- the most common way any
// shell script consumes input -- looped the right number of times and handed back
// nothing. Nothing failed, which is the worst shape a defect can have.
//
// Every behaviour below is measured against bash on the machine this was written
// on; the cases are recorded in builtin_read_test.go so the measurements are
// checkable rather than remembered.
type readOptions struct {
	// raw is -r: a backslash is data rather than an escape.
	raw bool
	// silent is -s: do not echo what is typed, for a password.
	silent bool
	// prompt is -p, written before reading and only to a terminal.
	prompt string
	// arrayName is -a: the fields go to an array instead of to names.
	arrayName string
	// delimiter is -d, `\n` unless asked otherwise. `-d ''` means NUL, which is
	// what pairs with `find -print0`.
	delimiter byte
	// limit is -n or -N, and -1 for no limit.
	limit int
	// exactly is -N rather than -n: the delimiter no longer stops the read, so
	// `-N 5` over "ab\ncd" reads all five bytes including the newline.
	exactly bool
	// descriptor is -u, 0 unless asked otherwise.
	descriptor int
	timeout    time.Duration
	hasTimeout bool
	names      []string
	// edit is -e and text -i, both bash's: a line edited as at the prompt, text in it to begin
	// with. See builtin_read_edit.go.
	edit bool
	text string
}

// optionsTakingValue are the letters that consume an argument, either attached
// (`-n3`) or as the next word (`-n 3`). bash allows both and `-rp 'x: '` is the
// common spelling of the pair, so clustering has to work.
const optionsTakingValue = "pandNuti"

// elements is whether a name may be an element, `read 'a[1]'`, which bash's may.
func parseReadOptions(args []string, elements bool) (readOptions, error) {
	options := readOptions{delimiter: '\n', limit: -1}
	index := 0
	for ; index < len(args); index++ {
		argument := args[index]
		if argument == "--" {
			index++
			break
		}
		// A lone `-` is not an option, and neither is anything that does not
		// start with one: the rest are variable names.
		if len(argument) < 2 || argument[0] != '-' {
			break
		}
		cluster := argument[1:]
		for position := 0; position < len(cluster); position++ {
			letter := cluster[position]
			value := ""
			if strings.IndexByte(optionsTakingValue, letter) >= 0 {
				if position+1 < len(cluster) {
					value = cluster[position+1:]
					position = len(cluster)
				} else {
					index++
					if index >= len(args) {
						return readOptions{}, readUsageError{option: letter, missing: true}
					}
					value = args[index]
				}
			}
			if err := options.apply(letter, value); err != nil {
				return readOptions{}, err
			}
		}
	}
	options.names = args[index:]
	if err := options.validate(elements); err != nil {
		return readOptions{}, err
	}
	return options, nil
}

func (o *readOptions) apply(letter byte, value string) error {
	switch letter {
	case 'r':
		o.raw = true
	case 's':
		o.silent = true
	case 'e':
		o.edit = true
	case 'i':
		o.text = value
	case 'p':
		o.prompt = value
	case 'a':
		o.arrayName = value
	case 'd':
		// The empty argument is NUL rather than "no delimiter": bash reads
		// `-d ''` that way, and it is how a NUL-separated list is consumed.
		if value == "" {
			o.delimiter = 0
		} else {
			o.delimiter = value[0]
		}
	case 'n', 'N':
		count, err := strconv.Atoi(value)
		if err != nil || count < 0 {
			return readValueError{option: letter, value: value}
		}
		o.limit, o.exactly = count, letter == 'N'
	case 'u':
		descriptor, err := strconv.Atoi(value)
		if err != nil || descriptor < 0 {
			return readValueError{option: letter, value: value}
		}
		o.descriptor = descriptor
	case 't':
		// Fractional seconds are allowed, because `read -t 0.1` is how a script
		// polls without spinning.
		seconds, err := strconv.ParseFloat(value, 64)
		if err != nil || seconds < 0 {
			return readValueError{option: letter, value: value}
		}
		o.timeout, o.hasTimeout = time.Duration(seconds*float64(time.Second)), true
	default:
		// busybox's nextopt words, as for every builtin it has: `illegal option -Y`.
		return readUsageError{option: letter}
	}
	return nil
}

// readValueError is a value -n, -N, -u or -t cannot use, said in bash's words, which nemosh
// says too; a usage error, 2, as nemosh and sh, and 1 in bash mode, as in bash.
type readValueError struct {
	option byte
	value  string
}

func (e readValueError) Error() string {
	switch e.option {
	case 'u':
		return e.value + ": invalid file descriptor"
	case 't':
		return e.value + ": invalid timeout specification"
	}
	return e.value + ": invalid number"
}

// readUsageError is an option read has not got, or one missing its argument.
type readUsageError struct {
	option  byte
	missing bool
}

func (e readUsageError) Error() string {
	if e.missing {
		return fmt.Sprintf("-%c: option requires an argument", e.option)
	}
	return fmt.Sprintf("illegal option -%c", e.option)
}

// validate checks the names. With -a they are checked and then ignored, as bash 5.3 ignores
// them, which the line goes to the array instead of: `read -r -a words rest` fills words. It
// was refused, as bash was said to refuse it; busybox has no -a.
func (o *readOptions) validate(elements bool) error {
	for _, name := range o.names {
		if !isValidVariableName(elementName(name, elements)) {
			return readNameError{name: name}
		}
	}
	if o.arrayName != "" && !isValidVariableName(o.arrayName) {
		return readNameError{name: o.arrayName, array: true}
	}
	return nil
}

// elementName is the name of the array in `a[1]`, where elements may be named, and otherwise name.
func elementName(name string, elements bool) string {
	if !elements {
		return name
	}
	if reference, ok := parseArrayReference(name); ok {
		return reference.name
	}
	return name
}

// readNameError is a name read cannot assign. Its status is 1 in both references, where an
// option read cannot take is a usage error, 2; it was 2 as well.
type readNameError struct {
	name  string
	array bool
}

func (e readNameError) Error() string {
	if e.array {
		return e.name + ": not a valid array name"
	}
	return e.name + ": not a valid variable name"
}
