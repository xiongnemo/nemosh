package applets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

// The script: a list of addressed commands, parsed whole before any line is
// read.
//
// That ordering is the same rule find follows, and for the same reason: a caller
// piping sed's output into something else must not receive half an answer before
// the script turns out to be unusable.

// sedProgram is a parsed script together with the options that shape its output.
type sedProgram struct {
	// ctx is the run's, which e's command is run in; see sed_execute.go.
	ctx      context.Context
	stderr   io.Writer
	commands []*sedCommand
	// instructions is commands flattened, which is what branching needs: a label
	// can sit inside a block a jump comes from outside, and a tree has nowhere
	// for such a jump to land. See sed_flow.go.
	instructions []*sedCommand
	labels       map[string]int
	// quiet is -n: the pattern space is not printed at the end of the script, so
	// only an explicit p writes anything.
	quiet bool
	// binary is -b, busybox-w32's: a carriage return is kept as part of its line.
	binary bool
	// nullData is -z, GNU's: a line ends with a NUL, read and written; see sed_output.go.
	nullData bool
	// unbuffered is -u: no more is read than is used, and each line is written as it is done.
	unbuffered bool
	// lineLength is where l breaks a line, -l's, 0 for nowhere.
	lineLength int
	// view is the process the run is in, which resolves a file command's FILE.
	view ProcessView
	// last is the last pattern used, and readers R's files, each read a line at a time through the
	// run. quit is set by q and Q, and exit is the status they gave.
	last    sedLastPattern
	readers map[string]*sedStream
	quit    bool
	exit    int
	// spaceLimit, when set, is how large the pattern or hold space may grow before the run
	// stops with an error. sed has none, busybox's included; FuzzSed sets one, since `G;H`
	// doubles both spaces a line and runs the process out of memory in every sed.
	spaceLimit int
}

type sedCommand struct {
	address sedAddress
	// action is the command's letter, or '{' for a block.
	action     byte
	substitute sedSubstitute
	translate  sedTranslate
	// text is the argument of a, i and c, and bare is that there was none, only the backslash.
	text string
	bare bool
	// number is q's and Q's status, and l's line length, -1 for none.
	number int
	// label is the name on `:`, `b`, `t` and `T`; jump is where a branch lands,
	// or the instruction past a block's body.
	label string
	jump  int
	// block is the command list of a `{...}` group, run under this command's
	// address.
	block []*sedCommand
	// file is the FILE of r, R, w and W, and writeTo is a w's, opened when the run starts; see
	// sed_files.go.
	file    string
	writeTo *sedWriteFile
}

// sedSupportedCommands are the actions this build implements, GNU's all.
const sedSupportedCommands = "pdqQsy={aichHgGxnNPDbtT:rRwWlzFve"

// parseSedProgram reads the script the options hold.
//
// Several -e and -f are one script, each beginning a line, so a block may open in one and close in
// another and `-e 'a\' -e text` is a command and its text, as POSIX has it. Each was read alone,
// and both were errors. A script that begins with `#n` is as though -n had been given, whatever the
// rest of that line is, as both references read it.
func parseSedProgram(options sedOptions) (*sedProgram, error) {
	script := strings.Join(options.scripts, "\n")
	program := &sedProgram{
		quiet: options.quiet, binary: options.binary, nullData: options.nullData,
		unbuffered: options.unbuffered, lineLength: options.lineLength,
	}
	if strings.HasPrefix(script, "#n") {
		program.quiet = true
	}
	parser := &sedParser{extended: options.extended, sandbox: options.sandbox}
	commands, rest, err := parser.commands(script, false)
	if err != nil {
		return nil, err
	}
	if rest != "" {
		return nil, errors.New("unexpected `}'")
	}
	// An empty script is a valid no-op, not an error: `sed '' file` copies the
	// file and `sed -n '' file` prints nothing, which is what busybox does.
	// Refusing it made `sed "$expr" file` fail when the variable was empty,
	// where every reference passes the input through.
	program.commands = commands
	if err := flattenSedProgram(program); err != nil {
		return nil, err
	}
	return program, nil
}

// commands reads commands until the script runs out, or until the `}`
// that closes a block. They are separated by `;` or a newline, and a `#` where one could begin is a
// comment to the end of its line, which was an unsupported command.
//
// The separator is found by walking rather than by strings.Split, because a `;`
// inside `s/a;b/x/` is part of the pattern -- splitting first would cut the
// substitution in half and report a malformed one.
//
// inBlock says which of those two endings is expected, so an unclosed `{` and a
// stray `}` are told apart and each named.
func (p *sedParser) commands(script string, inBlock bool) ([]*sedCommand, string, error) {
	var commands []*sedCommand
	rest := script
	for {
		rest = strings.TrimLeft(rest, " \t\r\n;")
		if strings.HasPrefix(rest, "#") {
			_, rest, _ = strings.Cut(rest, "\n")
			continue
		}
		if rest == "" {
			break
		}
		if rest[0] == '}' {
			if !inBlock {
				return nil, rest, nil
			}
			return commands, rest[1:], nil
		}
		command, remainder, err := p.command(rest)
		if err != nil {
			return nil, "", err
		}
		commands = append(commands, command)
		rest = remainder
	}
	if inBlock {
		return nil, "", errors.New("unmatched `{'")
	}
	return commands, "", nil
}

func (p *sedParser) command(script string) (*sedCommand, string, error) {
	address, rest, err := p.address(script)
	if err != nil {
		return nil, "", err
	}
	if rest = strings.TrimLeft(rest, " \t"); rest == "" {
		return nil, "", errors.New("missing command")
	}
	action := rest[0]
	if strings.IndexByte(sedSupportedCommands, action) < 0 {
		return nil, "", fmt.Errorf("unsupported command %s", string(action))
	}
	command := &sedCommand{address: address, action: action, number: -1}
	switch action {
	case '{':
		// A group under one address, which is what makes `/x/{p;q}` apply both
		// commands to the matching line and neither to any other.
		command.block, rest, err = p.commands(rest[1:], true)
	case 's':
		command.substitute, rest, err = p.substitute(rest)
	case 'y':
		command.translate, rest, err = parseSedTranslateCommand(rest)
	case 'a', 'i', 'c':
		command.text, command.bare, rest = parseSedTextCommand(rest)
	case ':', 'b', 't', 'T':
		// A label runs to the end of the command, and `;` does end it -- unlike
		// the text commands, where a `;` is text. That is what lets `:a;N;$!ba`
		// be written on one line.
		command.label, rest = parseSedLabel(rest[1:])
	case 'r', 'R', 'w', 'W':
		if action == 'r' && address.ranged {
			return nil, "", errors.New("command 'r' uses only one address")
		}
		command.file, rest, err = p.fileName(rest[1:])
	case 'e':
		if p.sandbox {
			return nil, "", errors.New("e/r/w commands disabled in sandbox mode")
		}
		// The command runs to the end of the line, as r's FILE does.
		command.text, rest, _ = strings.Cut(rest[1:], "\n")
		command.text = strings.TrimSpace(command.text)
	case 'q', 'Q', 'l':
		// GNU's argument: the status to end with, and where to break the line.
		rest = rest[1:]
		if after := strings.TrimLeft(rest, " \t"); after != "" && isDecimalDigit(after[0]) {
			command.number, rest, err = sedNumber(after)
		}
	default:
		// p, d, = and the rest take no argument, so whatever follows is the next command.
		rest = rest[1:]
	}
	return command, rest, err
}

// parseSedLabel reads the name after `:`, `b`, `t` or `T`.
//
// Leading blanks are separators and a `;` or newline ends it, which is what makes
// `:a;N;$!ba` a one-liner. A label may be absent on a branch, where it means the
// end of the script.
func parseSedLabel(rest string) (string, string) {
	rest = strings.TrimLeft(rest, " \t")
	end := 0
	for end < len(rest) && rest[end] != ';' && rest[end] != '\n' && rest[end] != '}' {
		end++
	}
	return strings.TrimRight(rest[:end], " \t\r"), rest[end:]
}

// fileName reads a file command's FILE, which --sandbox refuses.
func (p *sedParser) fileName(script string) (string, string, error) {
	if p.sandbox {
		return "", "", errors.New("e/r/w commands disabled in sandbox mode")
	}
	return parseSedFileName(script)
}
