package runtime

import (
	"fmt"
	"slices"
	"strings"

	"github.com/xiongnemo/nemosh/internal/capability"
)

// helpForm is how much of a topic help prints: all of it, or bash's -s, the synopsis, or -d, the
// one-line description. bash's -m lays the whole of it out as a man page, and prints the whole here.
type helpForm int

const (
	helpWhole helpForm = iota
	helpSynopsis
	helpDescription
)

// keywordHelp is what the shell's grammar takes, which is no command and so has no usage of its own:
// the synopsis and a sentence, as bash's help has for each.
var keywordHelp = [...][3]string{
	{"!", "! PIPELINE", "Turn a pipeline's status round: 0 becomes 1, and anything else 0."},
	{"(( ))", "(( EXPRESSION ))", "Evaluate arithmetic. The status is 1 when it comes to 0, and 0 otherwise."},
	{"[[", "[[ EXPRESSION ]]", "Test a condition. Words in it are neither split nor globbed; == takes a pattern and =~ a regular expression."},
	{"case", "case WORD in [PATTERN [| PATTERN]...) COMMANDS ;;]... esac", "Run the commands of the first pattern that matches."},
	{"for", "for NAME [in WORDS ...]; do COMMANDS; done, or for (( E1; E2; E3 )); do COMMANDS; done", "Run commands once for each word, or while E2 holds."},
	{"function", "function NAME { COMMANDS; }, or NAME() { COMMANDS; }", "Define a function."},
	{"if", "if COMMANDS; then COMMANDS; [elif COMMANDS; then COMMANDS;]... [else COMMANDS;] fi", "Run commands by the status of others."},
	{"select", "select NAME [in WORDS ...]; do COMMANDS; done", "Show a numbered menu of the words and run commands for each one chosen."},
	{"until", "until COMMANDS; do COMMANDS; done", "Run commands until the first ones succeed."},
	{"while", "while COMMANDS; do COMMANDS; done", "Run commands as long as the first ones succeed."},
	{"{", "{ COMMANDS; }", "Run commands as one, in this shell."},
}

func (r *Runtime) parseHelpOptions(args []string) (helpForm, []string, bool) {
	form := helpWhole
	for index, arg := range args {
		if arg == "--" {
			return form, args[index+1:], true
		}
		if len(arg) < 2 || arg[0] != '-' {
			return form, args[index:], true
		}
		for _, letter := range arg[1:] {
			switch letter {
			case 's':
				form = helpSynopsis
			case 'd':
				form = helpDescription
			case 'm':
				form = helpWhole
			default:
				fmt.Fprintf(r.streams.Stderr, "%shelp: -%c: invalid option\nhelp: usage: help [-dms] [pattern ...]\n", r.diagnosticPrefix(), letter)
				return form, nil, false
			}
		}
	}
	return form, nil, true
}

// helpTopics prints each name's topic, a pattern's as every name it matches, from the text the
// capability table keeps for the builtins and the applets; and says of a builtin with none where it
// is described.
func (r *Runtime) helpTopics(form helpForm, patterns []string) int {
	status := 0
	for _, pattern := range patterns {
		names := []string{pattern}
		if strings.ContainsAny(pattern, "*?[") && pattern != "[" && pattern != "[[" {
			names = r.helpNames(pattern)
			if len(names) != 0 {
				fmt.Fprintf(r.streams.Stdout, "Shell commands matching keyword `%s'\n\n", pattern)
			}
		}
		found := false
		for _, name := range names {
			found = r.helpTopic(form, name) || found
		}
		if !found {
			fmt.Fprintf(r.streams.Stderr, "%shelp: no help topics match `%s'\n", r.diagnosticPrefix(), pattern)
			status = 1
		}
	}
	return status
}

// helpNames is every name with a topic that pattern matches, sorted.
func (r *Runtime) helpNames(pattern string) []string {
	names := r.builtinAndAppletNames()
	for _, topic := range keywordHelp {
		names = append(names, topic[0])
	}
	slices.Sort(names)
	return slices.DeleteFunc(slices.Compact(names), func(name string) bool { return !matchShellPattern(pattern, name) })
}

func (r *Runtime) helpTopic(form helpForm, name string) bool {
	text, ok := capability.UsageFor(name)
	for _, topic := range keywordHelp {
		if topic[0] == name || name == "((" && topic[0] == "(( ))" {
			text, ok = "Usage: "+topic[1]+"\n\n"+topic[2], true
		}
	}
	if !ok && isRuntimeBuiltin(name) {
		form, ok = helpWhole, true
		text = name + " is a shell builtin; docs/support-matrix.md records what it takes"
	}
	if !ok {
		return false
	}
	usage, rest, _ := strings.Cut(strings.TrimRight(text, "\n"), "\n\n")
	description, _, _ := strings.Cut(rest, "\n")
	switch form {
	case helpSynopsis:
		fmt.Fprintf(r.streams.Stdout, "%s: %s\n", name, strings.TrimPrefix(usage, "Usage: "))
	case helpDescription:
		fmt.Fprintf(r.streams.Stdout, "%s - %s\n", name, description)
	default:
		fmt.Fprintln(r.streams.Stdout, strings.TrimRight(text, "\n"))
	}
	return true
}
