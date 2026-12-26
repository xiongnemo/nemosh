package applets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// sed's command line: its options, and the script files -f names.

// sedOptions is what sed's flags parsed to.
type sedOptions struct {
	scripts  []string
	operands []string
	quiet    bool
	extended bool
	// inPlace is -i, and suffix is the backup suffix attached to it. inPlace has
	// to be separate from a non-empty suffix, because `-i` with no suffix is the
	// common form and keeps no backup.
	inPlace bool
	suffix  string
	binary  bool
	// nullData is -z, GNU's --null-data: a line ends with a NUL.
	nullData bool
	// separate is -s, each file a stream of its own; unbuffered -u; lineLength -l's N; sandbox
	// --sandbox, no command that touches a file; and version --version. See sedProgram.
	separate, unbuffered, sandbox, version bool
	lineLength                             int
}

// sedArgs reads sed's options, leaving the operands.
//
// -n, -e, -E, -r, -f, -i and -b. -f collects a script from a file, so it is resolved
// here rather than at parse time: a missing script file is an error about that
// file, not about a script.
func sedArgs(ctx context.Context, args []string, stdin io.Reader) (sedOptions, error) {
	options := sedOptions{lineLength: 70}
	// Options may follow the script and the files, `sed s/a/b/ f -n`, as getopt lets them.
	permute := optionsPermute(ProcessViewFromContext(ctx))
	var operands []string
	index := 0
	for ; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			index++
			break
		}
		if len(arg) < 2 || arg[0] != '-' {
			if !permute {
				break
			}
			operands = append(operands, arg)
			continue
		}
		if strings.HasPrefix(arg, "--") {
			consumed, err := readSedLongOption(ctx, arg, args, index, &options, stdin)
			if err != nil {
				return sedOptions{}, err
			}
			index += consumed - 1
			continue
		}
		consumed, err := readSedFlags(ctx, arg, args, index, &options, stdin)
		if err != nil {
			return sedOptions{}, err
		}
		index += consumed - 1
	}
	operands = append(operands, args[index:]...)
	if options.version {
		return options, nil
	}
	if len(options.scripts) == 0 {
		if len(operands) == 0 {
			return sedOptions{}, missingOperand()
		}
		options.scripts = append(options.scripts, operands[0])
		operands = operands[1:]
	}
	options.operands = operands
	return options, nil
}

// readSedFlags reads one argument's worth of clustered letters, reporting how
// many arguments it used.
func readSedFlags(ctx context.Context, arg string, args []string, index int, options *sedOptions, stdin io.Reader) (int, error) {
	for position := 1; position < len(arg); position++ {
		switch letter := arg[position]; letter {
		case 'n':
			options.quiet = true
		case 'E', 'r':
			options.extended = true
		case 'b':
			options.binary = true
		case 'z':
			options.nullData = true
		case 's':
			options.separate = true
		case 'u':
			options.unbuffered = true
		case 'l':
			value, consumed, err := sedFlagValue(arg, args, index, position, 'l')
			if err != nil {
				return 0, err
			}
			return consumed, options.setLineLength(value)
		case 'i':
			// The suffix is attached and never a separate word, which is what
			// keeps `sed -i script file` from taking the script as a suffix.
			// That is GNU's rule and the reason -i is spelled `-i.bak`.
			options.inPlace = true
			options.suffix = arg[position+1:]
			return 1, nil
		case 'e':
			script, consumed, err := sedFlagValue(arg, args, index, position, 'e')
			if err != nil {
				return 0, err
			}
			options.scripts = append(options.scripts, script)
			return consumed, nil
		case 'f':
			path, consumed, err := sedFlagValue(arg, args, index, position, 'f')
			if err != nil {
				return 0, err
			}
			script, err := readSedScriptFile(ctx, path, stdin)
			if err != nil {
				return 0, err
			}
			options.scripts = append(options.scripts, script)
			return consumed, nil
		default:
			return 0, invalidOption(letter)
		}
	}
	return 1, nil
}

// setLineLength is -l N, where l breaks a line.
func (o *sedOptions) setLineLength(value string) error {
	length, err := strconv.Atoi(value)
	if err != nil || length < 0 {
		return fmt.Errorf("invalid line length: %s", value)
	}
	o.lineLength = length
	return nil
}

// sedLongOptions are busybox's long options for sed and GNU's, each taken as getopt_long takes one:
// by any prefix that names it alone, so `--expr` is --expression. --posix and --follow-symlinks ask
// for what this sed does anyway: its extensions take nothing from a POSIX script, and -i writes
// through a link. --version is busybox's, which says it is not GNU sed: a script that greps it for
// those words chooses how to spell -i by the answer.
var sedLongOptions = [...]string{
	"expression", "file", "follow-symlinks", "in-place", "line-length", "null-data", "posix", "quiet",
	"regexp-extended", "sandbox", "separate", "silent", "unbuffered", "version", "zero-terminated",
}

// readSedLongOption reads one of them, reporting how many arguments it used. --expression and
// --file take their value after `=` or as the next argument, and --in-place its suffix after
// `=` alone, as -i's is attached. Only --quiet, --silent, --regexp-extended and a bare
// --in-place were taken, so `sed --expression=s/a/b/` was refused.
func readSedLongOption(ctx context.Context, arg string, args []string, index int, options *sedOptions, stdin io.Reader) (int, error) {
	given, value, valued := strings.Cut(arg[2:], "=")
	name := ""
	for _, candidate := range sedLongOptions {
		if given == "" || !strings.HasPrefix(candidate, given) {
			continue
		}
		if name != "" {
			return 0, ambiguousOption(given)
		}
		name = candidate
	}
	consumed := 1
	switch {
	case name == "":
		return 0, unknownLongOption(arg)
	case name == "expression" || name == "file" || name == "line-length":
		if !valued {
			if index+1 >= len(args) {
				return 0, missingOptionArgument(given)
			}
			value, consumed = args[index+1], 2
		}
	case valued && name != "in-place":
		return 0, optionTakesNoArgument(given)
	}
	switch name {
	case "quiet", "silent":
		options.quiet = true
	case "regexp-extended":
		options.extended = true
	case "null-data", "zero-terminated":
		options.nullData = true
	case "separate":
		options.separate = true
	case "unbuffered":
		options.unbuffered = true
	case "sandbox":
		options.sandbox = true
	case "version":
		options.version = true
	case "line-length":
		return consumed, options.setLineLength(value)
	case "in-place":
		options.inPlace, options.suffix = true, value
	case "expression":
		options.scripts = append(options.scripts, value)
	case "file":
		script, err := readSedScriptFile(ctx, value, stdin)
		if err != nil {
			return 0, err
		}
		options.scripts = append(options.scripts, script)
	}
	return consumed, nil
}

// sedFlagValue is the rest of the word, or the next argument when the word ends
// at the letter.
func sedFlagValue(arg string, args []string, index, position int, letter byte) (string, int, error) {
	if position+1 < len(arg) {
		return arg[position+1:], 1, nil
	}
	if index+1 >= len(args) {
		return "", 0, missingOptionArgument(string(letter))
	}
	return args[index+1], 2, nil
}

// readSedScriptFile is -f: the script comes from a file, whose lines are commands
// exactly as a `;`-separated script's are. `-f -` is standard input, as busybox's
// xfopen_stdin reads it; it was a file named -.
func readSedScriptFile(ctx context.Context, path string, stdin io.Reader) (string, error) {
	file := io.NopCloser(stdin)
	if path != "-" {
		opened, err := OpenProcessInput(ctx, ProcessViewFromContext(ctx), path)
		if err != nil {
			return "", operandFailure(path, err)
		}
		file = opened
	}
	data, readErr := io.ReadAll(file)
	closeErr := file.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return "", operandFailure(path, err)
	}
	return string(data), nil
}
