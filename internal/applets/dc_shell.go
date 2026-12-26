package applets

import (
	"fmt"
	"strings"
)

// readLine is `?`: a line of standard input, read as what is typed at a dc is, and nothing at its end.
func (m *dcMachine) readLine() error {
	if err := m.out.Flush(); err != nil {
		return err
	}
	if !m.input.Scan() {
		return m.input.Err()
	}
	return m.execute(m.input.Text())
}

// negatedOrShell is `!<r`, `!>r` or `!=r`, or `!` and a command to the end of its line, whose output goes
// where dc's does; it answers how much past the `!` was read.
func (m *dcMachine) negatedOrShell(source string, index int) (int, error) {
	rest := source[index+1:]
	if len(rest) > 1 && strings.IndexByte("<>=", rest[0]) >= 0 {
		return 2, m.conditional(rest[0], rest[1], true)
	}
	command, _, _ := strings.Cut(rest, "\n")
	if strings.TrimSpace(command) == "" {
		return len(command), nil
	}
	if m.ctx == nil {
		return len(command), fmt.Errorf("there is no shell to run %s", strings.TrimSpace(command))
	}
	shell, found := programFor(m.ctx, "sh")
	if !found {
		return len(command), fmt.Errorf("sh: not found")
	}
	if err := m.out.Flush(); err != nil {
		return len(command), err
	}
	// Its status is its own affair, as system's is to a dc.
	_ = shell.Run(m.ctx, []string{"-c", command}, strings.NewReader(""), m.out, m.errors)
	return len(command), m.ctx.Err()
}
