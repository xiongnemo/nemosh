package applets

import (
	"fmt"
	"io"
	"strings"
)

// getopt canonicalises a command line so a shell script can read it with a simple loop.
//
// It exists because parsing options in shell is otherwise miserable: `-abc` has to become
// `-a -b -c`, `--file=x` has to become `--file x`, and the operands have to end up after a
// `--` however they were written. This does that once and prints the result for `eval set
// -- "$(getopt ...)"` to consume.
//
// **The output is quoted**, which is the whole reason `eval` is safe here: an operand with
// a space in it comes back as one word. `-u` turns the quoting off, and a script using it
// is asking for the old behaviour where a file called `My Documents` becomes two arguments.
//
// An unrecognised option is a **diagnostic and a non-zero status, but the canonical line is
// still printed** -- with what was understood. That is what the references do, and a script
// that checks the status before calling `eval` sees the failure either way.
func newGetoptApplet() Applet {
	return simpleApplet{name: "getopt", run: func(args []string, _ io.Reader, stdout, stderr io.Writer) error {
		request, err := parseGetoptRequest(args)
		if err != nil {
			return err
		}
		if request.versionTest {
			// -T is how a script asks whether this is the enhanced getopt. Answering 4
			// says yes, and prints nothing.
			return ExitStatus(4)
		}
		canonical, failure := request.canonicalise(stderr)
		if !request.silentOutput {
			if _, err := fmt.Fprintln(stdout, canonical); err != nil {
				return err
			}
		}
		if failure {
			return ExitStatus(1)
		}
		return nil
	}}
}

type getoptRequest struct {
	shortOptions string
	longOptions  []string
	name         string
	quiet        bool
	silentOutput bool
	unquoted     bool
	// csh is -s csh, whose quotes do not keep a ! or a blank as they are.
	csh         bool
	allowSingle bool
	versionTest bool
	parameters  []string
}

func parseGetoptRequest(args []string) (getoptRequest, error) {
	options, rest, err := parseAppletLongOptionsInOrder(args, longNames("getopt"), "qQuaT", "olns")
	if err != nil {
		return getoptRequest{}, err
	}
	request := getoptRequest{name: "getopt", shortOptions: options.value('o'), quiet: options.has('q'), silentOutput: options.has('Q'),
		unquoted: options.has('u'), allowSingle: options.has('a'), versionTest: options.has('T')}
	if options.has('n') {
		request.name = options.value('n')
	}
	for _, list := range options.all('l') {
		request.longOptions = append(request.longOptions, strings.FieldsFunc(list, func(char rune) bool {
			return char == ',' || char == ' ' || char == '\t' || char == '\n'
		})...)
	}
	switch shell := options.value('s'); shell {
	case "", "sh", "bash":
	case "csh", "tcsh":
		request.csh = true
	default:
		return request, fmt.Errorf("unknown shell after -s: %s", shell)
	}
	if !options.has('o') {
		// The first operand is the option string. This is why `getopt ab: -a` works without a -o.
		if len(rest) == 0 {
			if request.versionTest {
				return request, nil
			}
			return request, missingOperand()
		}
		request.shortOptions, rest = rest[0], rest[1:]
		// The old form, an option string before anything else, does not quote. That is not an
		// oversight in the references: a script written for the original getopt splits the output
		// on blanks itself, and quoting would hand it a word with quotes still in it.
		request.unquoted = request.unquoted || args[0] == request.shortOptions
	}
	// A leading `+` or `-` in the option string is POSIXLY_CORRECT / in-order scanning,
	// neither of which changes what this prints.
	request.shortOptions = strings.TrimLeft(request.shortOptions, "+-")
	request.parameters = rest
	return request, nil
}

// canonicalise is the work: rewrite the parameters into one option per word, then `--`,
// then the operands.
func (r getoptRequest) canonicalise(stderr io.Writer) (string, bool) {
	var options, operands []string
	failed := false
	index := 0
	for ; index < len(r.parameters); index++ {
		word := r.parameters[index]
		switch {
		case word == "--":
			index++
			operands = append(operands, r.parameters[index:]...)
			index = len(r.parameters)
		case strings.HasPrefix(word, "--") || (r.allowSingle && r.looksLong(word)):
			used, bad := r.canonicaliseLong(word, r.parameters, index, &options, stderr)
			index += used
			failed = failed || bad
		case len(word) > 1 && word[0] == '-':
			used, bad := r.canonicaliseShort(word, r.parameters, index, &options, stderr)
			index += used
			failed = failed || bad
		default:
			// An operand. Everything after it is still scanned for options, which is
			// GNU's permuting behaviour and what the references do.
			operands = append(operands, word)
		}
	}
	words := append(options, "--")
	for _, operand := range operands {
		words = append(words, r.quote(operand))
	}
	return " " + strings.Join(words, " "), failed
}

// looksLong decides whether `-name` is a long option written with one dash, which is what
// -a allows.
func (r getoptRequest) looksLong(word string) bool {
	name := strings.TrimPrefix(word, "-")
	name, _, _ = strings.Cut(name, "=")
	for _, long := range r.longOptions {
		if strings.TrimRight(long, ":") == name {
			return true
		}
	}
	return false
}

func (r getoptRequest) canonicaliseLong(word string, all []string, index int, options *[]string, stderr io.Writer) (int, bool) {
	name, value, joined := strings.Cut(strings.TrimLeft(word, "-"), "=")
	long, err := r.findLong(name, strings.TrimLeft(word, "-"))
	if err != nil {
		r.report(stderr, "%v", err)
		return 0, true
	}
	bare := "--" + strings.TrimRight(long, ":")
	switch {
	case strings.HasSuffix(long, "::"):
		// An optional argument is only taken when it was joined with `=`, which is
		// the rule that stops `--colour ls` eating the operand.
		*options = append(*options, bare, r.quote(value))
	case strings.HasSuffix(long, ":") && joined:
		*options = append(*options, bare, r.quote(value))
	case strings.HasSuffix(long, ":"):
		if index+1 >= len(all) {
			r.report(stderr, "option requires an argument -- %s", name)
			return 0, true
		}
		*options = append(*options, bare, r.quote(all[index+1]))
		return 1, false
	case joined:
		r.report(stderr, "option does not take an argument -- %s", name)
		return 0, true
	default:
		*options = append(*options, bare)
	}
	return 0, false
}

func (r getoptRequest) canonicaliseShort(word string, all []string, index int, options *[]string, stderr io.Writer) (int, bool) {
	failed := false
	for position := 1; position < len(word); position++ {
		letter := word[position]
		takes := strings.Index(r.shortOptions, string(letter))
		if takes < 0 {
			r.report(stderr, "unknown option -- %c", letter)
			failed = true
			continue
		}
		option := "-" + string(letter)
		wants := takes+1 < len(r.shortOptions) && r.shortOptions[takes+1] == ':'
		if !wants {
			*options = append(*options, option)
			continue
		}
		// The value is the rest of this word if there is any, otherwise the next one:
		// `-bval` and `-b val` mean the same thing.
		if position+1 < len(word) {
			*options = append(*options, option, r.quote(word[position+1:]))
			return 0, failed
		}
		optional := takes+2 < len(r.shortOptions) && r.shortOptions[takes+2] == ':'
		if optional {
			*options = append(*options, option, r.quote(""))
			continue
		}
		// One whose argument is missing is said and left out, as both references leave it.
		if index+1 >= len(all) {
			r.report(stderr, "option requires an argument -- %c", letter)
			return 0, true
		}
		*options = append(*options, option, r.quote(all[index+1]))
		return 1, failed
	}
	return 0, failed
}

func (r getoptRequest) report(stderr io.Writer, format string, args ...any) {
	if r.quiet {
		return
	}
	fmt.Fprintf(stderr, "%s: %s\n", r.name, fmt.Sprintf(format, args...))
}

// quote wraps a word so the shell reads it back as one, unless -u asked otherwise.
func (r getoptRequest) quote(word string) string {
	if r.unquoted {
		return word
	}
	var quoted strings.Builder
	quoted.WriteByte('\'')
	for index := range len(word) {
		switch c := word[index]; {
		case r.csh && c == '\n':
			quoted.WriteString(`\n`)
		case c == '\'' || r.csh && (c == '!' || isCSpace(c)):
			quoted.WriteString(`'\` + string([]byte{c}) + `'`)
		default:
			quoted.WriteByte(c)
		}
	}
	quoted.WriteByte('\'')
	return quoted.String()
}
