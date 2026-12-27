// Package capability says what each command of this shell can be given: which
// options it accepts, and what kind of operand.
//
// It exists because two features want the same knowledge and would otherwise
// each invent it. Tab completion needs it to offer `-a` after `ls -` and to
// offer only directories after `cd `. The suggestion renderer needs it to colour
// a command by whether it exists and an option by whether it is accepted. A
// second copy of that knowledge would drift from the first within a release.
//
// What is claimed here is only what is checked, and every row is a command this
// shell ships. The applet table is bound to behaviour by a test that runs each
// applet and fails if a declared option is refused or an undeclared one is
// accepted, so it cannot quietly fall behind the code. Builtins carry an operand
// kind and no option claims, because nothing here measures their options yet --
// saying nothing is the honest form of not knowing.
//
// Commands this shell does *not* ship are described in completions/ instead, as
// data with its provenance attached. That separation is the point: for a while
// `ssh` had a row here marked External, meaning "transcribed, nobody can check
// it", and one unverified row in a table whose whole value is that it is
// verified was a hole that would only ever widen.
package capability

import (
	"slices"
	"sort"
	"strings"
)

// OperandKind is what a command's operands can be.
//
// Only two, deliberately. Narrowing what completion offers is safe only when the
// omitted candidates could never have been meant, so a command that merely
// prefers directories is not a separate kind; it is AnyPath like everything else.
type OperandKind int

const (
	AnyPath OperandKind = iota
	Directory
	// HostName is a remote machine: `ssh HOST`. Unlike the other two this
	// narrows to a source that is not the filesystem at all, so completing the
	// wrong kind here is not "too many candidates" but "candidates from the
	// wrong universe" -- `ssh notes.txt` is never what was meant.
	HostName
)

// Command is one command's surface.
type Command struct {
	Name string
	// Short is the accepted option letters, unordered, as one string. `ls -al`
	// clusters them, so a letter rather than a word is the unit.
	Short string
	// Long is the accepted long option names without their leading dashes, but for those in Names.
	Long []string
	// Names is the long names that are only a letter of Short spelled out, as `name=L` words,
	// "force=f recursive=r". The applet reads its options by this same string, so what is typed,
	// what --help says and what Tab offers are one table.
	Names string
	// Operand is what a non-option word can be.
	Operand OperandKind
	// Builtin marks a command the shell runs itself rather than an applet. The
	// distinction matters for the drift test, which can run an applet in
	// isolation and cannot run a builtin without a whole runtime.
	Builtin bool
	// ValueShort is the subset of Short whose option takes the next word as its
	// argument. Completion needs it to know that the word after `ssh -p` is a
	// port and not a host: offering a host there is the wrong universe, which is
	// worse than offering nothing.
	ValueShort string
	// FileShort is the subset of ValueShort whose argument is a path, so
	// `ssh -i ` completes a file. zsh knows this because its completion grammar
	// declares an argument type per option; bash-completion hand-writes a
	// `case $prev in` per command. This is the same knowledge as data.
	FileShort string
	// AttachedShort is the options that may have a value and take it only from their own word,
	// `sed -i.bak` and `date -Iseconds`, so the next word is never theirs.
	AttachedShort string
	// ValueLong is the subset of Long that takes the next word as its argument.
	// `wget --header` is the first here: every long option before it either took
	// nothing or carried its value after an `=`, which needs no declaring
	// because the word boundary already says where the value ends.
	ValueLong []string
}

// TakesValue reports whether the option letter consumes the following word.
func (c Command) TakesValue(flag rune) bool {
	return strings.ContainsRune(c.ValueShort, flag)
}

// EndsWord reports whether what follows the option letter in its word is its value: for one that
// takes the next word when there is nothing there, and for one that then has none.
func (c Command) EndsWord(flag rune) bool {
	return c.TakesValue(flag) || strings.ContainsRune(c.AttachedShort, flag)
}

// TakesFile reports whether that consumed word is a path.
func (c Command) TakesFile(flag rune) bool {
	return strings.ContainsRune(c.FileShort, flag)
}

// AcceptsShort reports whether the command takes a one-letter option.
func (c Command) AcceptsShort(flag rune) bool {
	return strings.ContainsRune(c.Short, flag)
}

// AcceptsLong reports whether the command takes a long option, given the name
// with its dashes and any `=value` already removed.
func (c Command) AcceptsLong(name string) bool {
	return slices.Contains(c.Long, name) || c.letterNamed(name) != 0
}

// letterNamed is the letter Names has a long option stand for, or 0 for none.
func (c Command) letterNamed(name string) byte {
	for word := range strings.FieldsSeq(c.Names) {
		if known, letter, _ := strings.Cut(word, "="); known == name {
			return letter[0]
		}
	}
	return 0
}

// LongNames is every long option the command takes, Long's and then Names'.
func (c Command) LongNames() []string {
	if c.Names == "" {
		return c.Long
	}
	names := slices.Clone(c.Long)
	for word := range strings.FieldsSeq(c.Names) {
		name, _, _ := strings.Cut(word, "=")
		names = append(names, name)
	}
	return names
}

// LongTakesValue reports whether the long option consumes the following word, as its letter does.
func (c Command) LongTakesValue(name string) bool {
	letter := c.letterNamed(name)
	return letter != 0 && c.TakesValue(rune(letter)) || slices.Contains(c.ValueLong, name)
}

// LongValued is the long options that take the next word as their argument.
func (c Command) LongValued() []string {
	return slices.DeleteFunc(slices.Clone(c.LongNames()), func(name string) bool { return !c.LongTakesValue(name) })
}

// Lookup finds a command by name.
func Lookup(name string) (Command, bool) {
	row, ok := rowOf(name)
	if !ok {
		return Command{}, false
	}
	return *row, true
}

// Known reports whether this shell has a command of that name at all, which is
// what decides the colour it is drawn in.
//
// A name absent here is not necessarily unrunnable: an external program on PATH
// is not in this table, and neither is a function or an alias the session has
// defined. Callers that can see those must consult them first; this answers only
// for what the shell itself carries.
func Known(name string) bool {
	_, ok := rowOf(name)
	return ok
}

// OperandKindOf answers for a name that may not be a known command, because the
// half-typed line completion runs against usually contains one.
func OperandKindOf(name string) OperandKind {
	if command, ok := rowOf(name); ok {
		return command.Operand
	}
	return AnyPath
}

// Options lists what could follow a `-` for a command, long forms first written
// with their dashes, sorted so the offer is stable.
func Options(name string) []string {
	command, ok := rowOf(name)
	if !ok {
		return nil
	}
	long := command.LongNames()
	offers := make([]string, 0, len(command.Short)+len(long))
	for _, flag := range command.Short {
		offers = append(offers, "-"+string(flag))
	}
	for _, name := range long {
		offers = append(offers, "--"+name)
	}
	return offers
}

// rowOf is the row of a command: the builtin's, where the shell has both, and otherwise the
// applet's. The tables are in the order of their names, so it is found by halves and there is no
// index to build: a map of them was built before main on every start, and once a row passed 128
// bytes, which is where a map keeps an element by itself, at an allocation for each of 255 rows.
func rowOf(name string) (*Command, bool) {
	for _, table := range [...][]Command{builtinCommands, commands} {
		at, found := sort.Find(len(table), func(at int) int { return strings.Compare(name, table[at].Name) })
		if found {
			return &table[at], true
		}
	}
	return nil, false
}

// allCommands is every row, the applets' and then the builtins'.
func allCommands() []Command { return slices.Concat(commands, builtinCommands) }

// Names lists every command with a row, sorted. Tests walk it to hold the whole
// table to a rule rather than to one row at a time.
func Names() []string {
	names := make([]string, 0, len(commands)+len(builtinCommands))
	for _, command := range allCommands() {
		names = append(names, command.Name)
	}
	sort.Strings(names)
	return names
}
