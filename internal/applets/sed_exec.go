package applets

import (
	"fmt"
	"strings"
)

// Running the script over one line.
//
// Split out when `{}` blocks arrived, because a block turns a flat walk over the
// commands into a recursive one -- and `d` and `q` inside a block have to end the
// whole cycle rather than just the block. A boolean return could not say which of
// three things happened, so the walk reports a control signal.

// sedControl is what a command did to the flow of the cycle.
type sedControl byte

const (
	// sedNext carries on with the following command.
	sedNext sedControl = iota
	// sedDeleted is `d`: the pattern space is discarded, the rest of the script
	// is skipped, and there is no automatic print. This is what makes
	// `sed '2d;s/a/b/'` leave line two alone rather than substituting into a
	// line it dropped.
	sedDeleted
	// sedQuit is `q`: as above, and no further line is read.
	sedQuit
	// sedRestart is `D` with a newline left in the pattern space: begin the
	// script again *without* reading a line, which is the loop `N;P;D` is.
	sedRestart
)

// sedCycle is the state one line is processed with, kept from line to line: made anew for each, it
// was an allocation a line.
type sedCycle struct {
	program *sedProgram
	line    string
	number  int
	// ended is whether this cycle's input line was terminated. It rides along so
	// every write can say which line it came from; see sed_output.go.
	ended  bool
	output *sedOutput
	// appended holds what `a` queued, written at the end of the cycle.
	appended []sedAppended
	// hold is the hold space, which survives between lines. It is what makes
	// `1!G;h;$p` reverse a file.
	hold string
	// substituted records whether an s/// has matched since the last line was
	// read or the last t/T ran, which is the condition those two test.
	substituted bool
	// stream is where `n` and `N` get another line from.
	stream *sedStream
}

// at is the line as an address asks of it.
func (c *sedCycle) at() sedLine {
	return sedLine{text: c.line, number: c.number, stream: c.stream, last: &c.program.last}
}

// readNext takes another input line, for `n` and `N`.
//
// The line number advances with it, so `$` and a numeric address still mean what
// they did -- `N` consuming a line without counting it would make `$` name the
// wrong one.
func (c *sedCycle) readNext() (string, bool, error) {
	line, ended, ok, err := c.stream.Next()
	if err != nil || !ok {
		return "", false, err
	}
	// n and N replace the pattern space with a later line, so the cycle's answer
	// to "was my source terminated" has to move with it.
	c.ended = ended
	c.number++
	return line, true, nil
}

func runSedCommand(command *sedCommand, cycle *sedCycle) (sedControl, error) {
	switch command.action {
	case 's':
		replaced, made := command.substitute.replace(cycle.line, &cycle.program.last)
		cycle.line = replaced
		if made {
			cycle.substituted = true
			if command.substitute.execute {
				if err := cycle.executePattern(); err != nil {
					return sedNext, err
				}
			}
			if command.substitute.print {
				if err := cycle.writePattern(); err != nil {
					return sedNext, err
				}
			}
			return sedNext, cycle.writeFile(command.writeTo)
		}
	case 'r', 'R', 'w', 'W', 'l':
		return sedNext, runSedFileCommand(command, cycle)
	case 'e':
		if command.text == "" {
			return sedNext, cycle.executePattern()
		}
		output, err := cycle.commandOutput(command.text)
		if err == nil && output != "" {
			err = cycle.output.writeRaw(output)
		}
		return sedNext, err
	case 'y':
		cycle.line = command.translate.apply(cycle.line)
	case 'p':
		return sedNext, cycle.writeRecord(cycle.line)
	case '=':
		// The line number, on a line of its own, before the line itself.
		return sedNext, cycle.write(fmt.Sprintf("%d", cycle.number))
	case 'a', 'i', 'c':
		return runSedTextCommand(command, cycle)
	case 'h', 'H', 'g', 'G', 'x':
		return runSedHoldCommand(command, cycle), nil
	case 'n', 'N':
		return runSedNextCommand(command, cycle)
	case 'P', 'D':
		return runSedFirstLineCommand(command, cycle)
	case 'd':
		return sedDeleted, nil
	case 'z':
		cycle.line = ""
	case 'F':
		return sedNext, cycle.write(cycle.stream.name)
	case 'q', 'Q':
		cycle.program.quit, cycle.program.exit = true, max(command.number, 0)&0xff
		// The pattern space is still printed unless -n, then the run ends. Q is q without that,
		// and without what `a` queued.
		if command.action == 'Q' {
			cycle.appended = nil
			return sedQuit, nil
		}
		if cycle.program.quiet {
			return sedQuit, nil
		}
		return sedQuit, cycle.writePattern()
	}
	return sedNext, nil
}

// write writes text as a line of its own, ended with a newline whatever the input line was: =,
// i, c, a and r's lines, and l's.
func (c *sedCycle) write(text string) error { return c.output.writeText(text) }

// writeRecord writes some of the pattern space as a line of its own, ended with the separator
// whatever the input line was: p's and P's.
func (c *sedCycle) writeRecord(text string) error { return c.output.writeLine(text, true) }

// writePattern writes the pattern space with its input line's ending, as n, q and s///p do
// and the print at the end of the cycle.
func (c *sedCycle) writePattern() error { return c.output.writeLine(c.line, c.ended) }

// separator is what joins and parts lines in the pattern space, a newline or -z's NUL.
func (c *sedCycle) separator() string { return string(c.output.separator) }

// sedTranslate is the `y/from/to/` table.
//
// A map rather than a 256-byte array because the operands are text: `y/áé/ae/`
// should transliterate runes, and indexing bytes would corrupt the input by
// replacing half of one.
type sedTranslate struct{ pairs map[rune]rune }

func (t sedTranslate) apply(line string) string {
	var out strings.Builder
	out.Grow(len(line))
	for _, character := range line {
		if replacement, ok := t.pairs[character]; ok {
			out.WriteRune(replacement)
			continue
		}
		out.WriteRune(character)
	}
	return out.String()
}

// parseSedTranslateCommand reads one `y/from/to/`.
//
// Unequal lengths are refused. busybox instead transliterates the pairs it has
// and silently ignores the rest -- `y/abc/xy/` leaves every c alone, measured --
// which is a wrong answer with no diagnostic, the shape this project hunts. GNU
// refuses it, saying the strings are different lengths, and so does this.
func parseSedTranslateCommand(script string) (sedTranslate, string, error) {
	if len(script) < 3 {
		return sedTranslate{}, "", fmt.Errorf("unterminated `y' command")
	}
	delimiter := script[1]
	from, rest, err := readSedDelimited(script[2:], delimiter)
	if err != nil {
		return sedTranslate{}, "", err
	}
	to, rest, err := readSedDelimited(rest, delimiter)
	if err != nil {
		return sedTranslate{}, "", err
	}
	// A `\\` is one backslash, as GNU reads it, so `y/\\/\//` makes every backslash a slash.
	// busybox keeps the pair, which its y gets away with only by ignoring what one string has
	// past the end of the other, and the lengths here have to agree.
	from, to = strings.ReplaceAll(from, `\\`, `\`), strings.ReplaceAll(to, `\\`, `\`)
	sources, targets := []rune(from), []rune(to)
	if len(sources) != len(targets) {
		return sedTranslate{}, "", fmt.Errorf("strings for `y' command are different lengths")
	}
	pairs := make(map[rune]rune, len(sources))
	for index, source := range sources {
		pairs[source] = targets[index]
	}
	return sedTranslate{pairs: pairs}, rest, nil
}
