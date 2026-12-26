package applets

import (
	"errors"
	"io"
	"strings"
)

// GNU sed's e: `e COMMAND` runs a command and writes what it writes before anything else of the cycle's,
// `e` alone and s///e run the pattern space as one and put its output in its place. Through sh -c, as
// awk's system is.

func (c *sedCycle) commandOutput(command string) (string, error) {
	shell, found := programFor(c.program.ctx, "sh")
	if !found {
		return "", errors.New("e: sh: not found")
	}
	// What was written before is out first, as the command may write to the same place itself.
	if err := c.output.flush(); err != nil {
		return "", err
	}
	var output strings.Builder
	stderr := io.Writer(io.Discard)
	if c.program.stderr != nil {
		stderr = c.program.stderr
	}
	// A command that fails is GNU's to say nothing of: what it wrote is taken all the same.
	_ = shell.Run(c.program.ctx, []string{"-c", command}, strings.NewReader(""), &output, stderr)
	return output.String(), c.program.ctx.Err()
}

func (c *sedCycle) executePattern() error {
	output, err := c.commandOutput(c.line)
	if err == nil {
		c.line = strings.TrimSuffix(output, "\n")
	}
	return err
}

// writeRaw writes a command's output as it is, after an ending the text before it is owed.
func (o *sedOutput) writeRaw(text string) error {
	if o.owes {
		text, o.owes = string([]byte{o.owed})+text, false
	}
	_, err := io.WriteString(o.out, text)
	return err
}
