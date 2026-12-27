package applets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

// sed reads its operands as files and falls back to stdin when there are none,
// which is what every other filter here does. It used to read stdin and nothing
// else, so `sed 's/a/b/' notes.txt` exited 1 with no diagnostic at all -- the
// operand was neither used nor refused.
//
// An unreadable operand is warned about and skipped, leaving status 1 behind,
// which is what busybox does with fopen_or_warn and G.exitcode
// (editors/sed.c:1061-1063).
func newSedApplet() Applet {
	return simpleApplet{name: "sed", runContext: func(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
		if len(args) == 0 {
			return missingOperand()
		}
		options, err := sedArgs(ctx, args, stdin)
		if err != nil {
			return err
		}
		if options.version {
			// busybox's line, which a script that greps it for GNU sed is meant to find.
			_, err := fmt.Fprintln(stdout, "This is not GNU sed version 4.0")
			return err
		}
		// Parsed whole before a line is read, so a caller piping sed into
		// something else never receives half an answer.
		program, err := parseSedProgram(options)
		if err != nil {
			return err
		}
		program.stderr = stderr
		if options.inPlace {
			err = runSedInPlace(ctx, program, options, stdout, stderr)
		} else {
			err = program.run(ctx, options.operands, options.separate, stdin, stdout, stderr)
		}
		// q's status is the script's own answer, and wins over a file that could not be read.
		if program.exit != 0 {
			return ExitStatus(program.exit)
		}
		return err
	}}
}

// run applies the program to the operands as one stream, or under -s to each by itself: its lines
// numbered from 1, its last line $, no range or hold space carried into the next.
func (p *sedProgram) run(ctx context.Context, operands []string, separate bool, stdin io.Reader, stdout, stderr io.Writer) error {
	p.view = ProcessViewFromContext(ctx)
	closeFiles, err := p.openWriteFiles(ctx)
	if err != nil {
		return err
	}
	// Buffered, and flushed when the input runs dry or something is said; see
	// filter_output.go. It wrote each line as it was made.
	output := newFilterOutput(stdout)
	failed := false
	stream := p.newStream(func(err error) {
		_ = output.Flush()
		fmt.Fprintf(stderr, "sed: %v\n", err)
		failed = true
	})
	if len(operands) == 0 {
		stream.add("-", func() (io.ReadCloser, error) { return io.NopCloser(output.input(stdin)), nil })
	}
	for _, name := range operands {
		stream.add(name, func() (io.ReadCloser, error) {
			file, err := OpenProcessOperand(ctx, p.view, name, stdin)
			if err != nil {
				// busybox's fopen_or_warn: the name bare, and on to the next.
				return nil, operandFailure(name, err)
			}
			// Decoded, because a regular expression cannot match across UTF-16
			// code units: `sed s/hello/x/` over a file Notepad wrote used to match
			// nothing and copy it through. Printed output is UTF-8, the same rule
			// grep follows; `-i` is the case that has to put the encoding back, and
			// it does -- see sed_inplace.go.
			return decodedCloser{Reader: output.input(decodeTextInput(file)), closer: file}, nil
		})
	}
	// One output for every stream, which owes the last file's missing newline to the next.
	lines := p.newOutput(output)
	var runErr error
	for _, part := range stream.parts(separate) {
		p.reset()
		runErr = p.execute(part, lines)
		if err := part.Close(); runErr == nil {
			runErr = err
		}
		if runErr != nil || p.quit {
			break
		}
	}
	if flushErr := output.Flush(); runErr == nil {
		runErr = flushErr
	}
	closeErr := closeFiles()
	if runErr != nil {
		return runErr
	}
	if closeErr != nil {
		return closeErr
	}
	// An unreadable operand is warned about and skipped, leaving status 1 behind,
	// which is what busybox does with fopen_or_warn and G.exitcode
	// (editors/sed.c:1061-1063).
	if failed {
		return ExitStatus(1)
	}
	return nil
}

// execute runs the script over every line of one stream.
func (p *sedProgram) execute(stream *sedStream, output *sedOutput) error {
	number := 0
	hold := ""
	for {
		line, ended, ok, err := stream.Next()
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		number++
		cycle := &sedCycle{program: p, line: line, ended: ended, number: number, output: output, hold: hold, stream: stream}
		control, err := runSedProgram(p, cycle)
		if err != nil {
			return err
		}
		// The hold space survives the cycle; the pattern space does not. `n` and
		// `N` may also have advanced the line counter past this cycle's start.
		hold, number = cycle.hold, cycle.number
		// Without -n the pattern space is printed at the end of the script, which
		// is why `p` without -n duplicates a line rather than printing it once.
		// `d` and `q` both skip it: `d` discarded the line, and `q` already wrote
		// it on the way out.
		if control == sedNext && !p.quiet {
			if err := output.writeLine(cycle.line, cycle.ended); err != nil {
				return err
			}
		}
		// What `a` queued goes out after the pattern space, and regardless of how
		// the cycle ended: the text belongs after the line whether or not the line
		// itself was printed.
		if err := cycle.flushAppended(); err != nil {
			return err
		}
		if p.unbuffered {
			if err := output.flush(); err != nil {
				return err
			}
		}
		if control == sedQuit {
			return nil
		}
	}
}

type sedSubstitute struct {
	// pattern is compiled, not searched for. It used to be a literal needle handed to
	// strings.Index; see sed_regex.go for what that cost. nil is the empty one, the last used.
	pattern     *posixRegex
	replacement sedReplacement
	global      bool
	occurrence  int
	// print is the p flag: the pattern space is written when a replacement was made, and execute the e
	// flag, GNU's: it is run as a command and its output takes its place.
	print, execute bool
	// writeName is the w flag's FILE, where the pattern space goes too; the command's
	// writeTo is the file, opened when the run starts.
	writeName string
}

// replace does what the s/// flags say: the Nth match when a number is given, every match
// from there on when g is, and the first match otherwise.
//
// Written over the match positions rather than with ReplaceAll, because "the second match
// onwards" is not something ReplaceAll can express. An empty match counts as a match, which
// is what makes `s/[0-9]*//` replace the empty string at the start of the line and leave the
// digits alone -- measured against busybox, which does the same.
//
// It answers whether a replacement was made, which is what p and t ask: `s/a/a/` makes one,
// though the line is as it was, as busybox's do_subst_command answers.
func (s sedSubstitute) replace(line string, last *sedLastPattern) (string, bool) {
	pattern := last.use(s.pattern)
	if pattern == nil {
		return line, false
	}
	// No more is looked for than is replaced: every number in a line was found for the first alone.
	first := max(s.occurrence, 1)
	limit := first
	if s.global {
		limit = -1
	}
	var matches [][]int
	if s.replacement.wantsGroups() {
		matches = pattern.FindAllStringSubmatchIndex(line, limit)
	} else {
		matches = pattern.FindAllStringIndex(line, limit)
	}
	if len(matches) < first {
		return line, false
	}
	var out strings.Builder
	out.Grow(len(line) + 16)
	written, made := 0, false
	for number, match := range matches {
		if number+1 < first {
			continue
		}
		out.WriteString(line[written:match[0]])
		s.replacement.expand(&out, line, match)
		written, made = match[1], true
		if !s.global {
			break
		}
	}
	out.WriteString(line[written:])
	return out.String(), made
}

// substitute reads one `s///` starting at the `s`, and returns
// what is left of the script so a `;` can bring another command after it.
func (p *sedParser) substitute(script string) (sedSubstitute, string, error) {
	if len(script) < 3 {
		return sedSubstitute{}, "", fmt.Errorf("unsupported sed script: %s", script)
	}
	delimiter := script[1]
	// An s with a delimiter missing is `unmatched '/'`, busybox's words for it.
	pattern, rest, err := readSedRegex(script[2:], delimiter)
	if err != nil {
		return sedSubstitute{}, "", err
	}
	replacement, rest, err := readSedDelimited(rest, delimiter)
	if err != nil {
		return sedSubstitute{}, "", err
	}
	substitute := sedSubstitute{replacement: parseSedReplacement(replacement, true)}
	options, rest, err := substitute.flags(rest)
	if err == nil && substitute.execute && p.sandbox {
		err = errors.New("e/r/w commands disabled in sandbox mode")
	}
	if err != nil {
		return sedSubstitute{}, "", err
	}
	// w FILE ends the flags, and the command: FILE runs to the end of the line.
	if strings.HasPrefix(rest, "w") {
		if substitute.writeName, rest, err = p.fileName(rest[1:]); err != nil {
			return sedSubstitute{}, "", err
		}
	}
	substitute.pattern, err = p.pattern(pattern, options)
	return substitute, rest, err
}

// flags reads the letters after the closing delimiter, up to the w or whatever ends the command,
// and answers with what they ask of the pattern. Blanks may stand among them, as both references
// have it: `s/a/b/ p` printed every line, its p taken for the next command.
//
// `i` and `I` are case-insensitive matching, busybox's, and `m` and `M` GNU's, with ^ and $ at
// each line of the pattern space. Anything else is refused where a command cannot end.
func (s *sedSubstitute) flags(rest string) (rxOptions, string, error) {
	var options rxOptions
	for {
		rest = strings.TrimLeft(rest, " \t\r")
		if rest == "" || strings.IndexByte("w;\n}#", rest[0]) >= 0 {
			return options, rest, nil
		}
		switch flag := rest[0]; {
		case flag == 'g':
			s.global = true
		case flag == 'p':
			s.print = true
		case flag == 'e':
			s.execute = true
		case flag == 'i' || flag == 'I':
			options.fold = true
		case flag == 'm' || flag == 'M':
			options.multiline = true
		case isDecimalDigit(flag):
			value, remainder, err := sedNumber(rest)
			if err != nil || value == 0 {
				return options, "", errors.New("number option to `s' command may not be zero")
			}
			s.occurrence, rest = value, remainder
			continue
		default:
			return options, "", fmt.Errorf("unknown option to `s': %c", flag)
		}
		rest = rest[1:]
	}
}

// newOutput is a writer for the program's lines, ending the pattern space with -z's NUL when it
// was given.
func (p *sedProgram) newOutput(out io.Writer) *sedOutput {
	output := newSedOutput(out)
	if p.nullData {
		output.separator = 0
	}
	return output
}
