package applets

import (
	"bytes"
	"fmt"
	"strings"
)

// The boundary between awk and everything it might want to run.
//
// **internal/applets never spawns an OS process.** That rule is written down in
// docs/design/windows-execution-model.md and enforced by a test, and awk does not get an
// exception: a command in `print | cmd`, `cmd | getline` or `system(cmd)` is what commandFor
// finds, an applet of that name or else a program the shell launches for it. xargs asks the
// same question, so a program that names something unavailable hears the same answer from
// both.
//
// So `"sort" | getline` runs the applet and `"git log -1" | getline` runs git. Until
// 2026-10-08 the second was refused by name, whatever PATH held.
//
// **A command is shell text, as busybox's popen and system make it, and gawk's.** Each hands
// the string to `sh -c`, and so does this, through the runner: sh is this binary, run as a
// process, as busybox-w32 runs itself, so it sees only what the shell exported, as a new process
// does. A command a shell would read as plain words -- nothing in it a shell expands, quotes
// aside, and an applet or a program its first word -- runs as those words without it, as sh
// would run them, a process the fewer. Until 2026-12-27 anything else was refused: a `;`, a `|`,
// a `$`, a redirect, and `system("exit 3")` looked for a program named exit.
//
// Where no shell answers -- an applet run outside one, as a test runs it -- shell syntax is
// refused rather than approximated. `"echo a; echo b"` needs a shell to mean what it says, and
// treating it as `echo` with the three arguments `a;`, `echo` and `b` would be a wrong answer
// wearing the costume of a right one. An unquoted metacharacter is therefore an error; a quoted
// one is an ordinary character, so `grep '$'` still works.

// awkShellMetacharacters are the ones that would need a shell to mean anything.
const awkShellMetacharacters = ";|&<>$`(){}\n"

// awkCommandWords splits a command string the way a shell splits a simple command.
func awkCommandWords(text string) ([]string, error) {
	var words []string
	var current strings.Builder
	started := false
	for index := 0; index < len(text); index++ {
		character := text[index]
		switch character {
		case ' ', '\t':
			if started {
				words = append(words, current.String())
				current.Reset()
				started = false
			}
			continue
		case '\'', '"':
			closing := strings.IndexByte(text[index+1:], character)
			if closing < 0 {
				return nil, fmt.Errorf("unbalanced %c in the command %q", character, text)
			}
			current.WriteString(text[index+1 : index+1+closing])
			index += closing + 1
			started = true
			continue
		}
		if strings.IndexByte(awkShellMetacharacters, character) >= 0 {
			return nil, fmt.Errorf("%q needs a shell for the %q in it, and awk runs a command without one", text, string(character))
		}
		current.WriteByte(character)
		started = true
	}
	if started {
		words = append(words, current.String())
	}
	if len(words) == 0 {
		return nil, fmt.Errorf("the command %q is empty", text)
	}
	return words, nil
}

// awkShellExpands is what a shell would do something with inside a word, quoted or not, or at
// its start: a command holding one is the shell's to read.
const awkShellExpands = "$`\\*?[~#!"

// awkCommand is what runs command, and its arguments: its words, when a shell would read it as
// plain words and the first names an applet or a program, and otherwise sh with -c and the text.
func (in *awkInterp) awkCommand(command string) (Applet, []string, error) {
	words, err := awkCommandWords(command)
	shell, shellFound := programFor(in.ctx, "sh")
	plain := err == nil && !strings.ContainsAny(command, awkShellExpands) && !strings.Contains(words[0], "=")
	if err == nil && (plain || !shellFound) {
		if applet, found := commandFor(in.ctx, words[0]); found {
			return applet, words[1:], nil
		}
	}
	if shellFound {
		return shell, []string{"-c", command}, nil
	}
	if err != nil {
		return nil, nil, err
	}
	return nil, nil, commandNotFound(words[0])
}

// runOutputPipe hands a pipe's command everything the program wrote to it.
func (in *awkInterp) runOutputPipe(stream *awkOutput) error {
	// Flushed first so the command's output lands after whatever the program has already
	// printed, rather than ahead of it in the buffer.
	if err := in.settle(); err != nil {
		return err
	}
	return stream.command.Run(in.ctx, stream.args, bytes.NewReader(stream.buffer.Bytes()), in.under, in.errors)
}

// runCommandOutput runs a command with no input and answers what it wrote, which is what
// `cmd | getline` reads from.
func (in *awkInterp) runCommandOutput(command string) (*bytes.Buffer, error) {
	applet, args, err := in.awkCommand(command)
	if err != nil {
		return nil, err
	}
	if err := in.settle(); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	// A command read by `getline` gets no input of its own: awk's own stdin belongs to
	// the record loop, and handing it over would make `"cat" | getline` eat the records
	// the program was about to read.
	if err := applet.Run(in.ctx, args, bytes.NewReader(nil), &out, in.errors); err != nil {
		if _, carried := StatusCode(err); !carried {
			return nil, err
		}
		// A command that failed still has whatever it managed to write, and awk reports
		// the failure through the status rather than by refusing to read.
	}
	return &out, nil
}

// builtinSystem runs a command and answers its exit status.
func (in *awkInterp) builtinSystem(node awkBuiltinExpr) (awkValue, error) {
	command, err := in.argText(node, 0)
	if err != nil {
		return awkValue{}, err
	}
	applet, args, err := in.awkCommand(command)
	if err != nil {
		return awkValue{}, err
	}
	// Everything buffered goes out first: a program that prints and then calls `system`
	// expects the two outputs in the order it wrote them.
	if err := in.settle(); err != nil {
		return awkValue{}, err
	}
	// The command writes to what awk writes to rather than through awk's buffer, so what it says
	// is seen as it says it, and it finds a terminal there where there is one.
	runErr := applet.Run(in.ctx, args, bytes.NewReader(nil), in.under, in.errors)
	return awkNum(float64(awkCommandStatus(runErr))), nil
}

// awkCommandStatus is an applet's error as the number `system` answers.
func awkCommandStatus(err error) int {
	if err == nil {
		return 0
	}
	if code, carried := StatusCode(err); carried {
		return code
	}
	return 1
}
