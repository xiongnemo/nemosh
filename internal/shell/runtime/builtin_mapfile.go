package runtime

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// `mapfile` and `readarray`: a whole stream into an array in one go.
//
// One builtin under two names, which is what bash has -- `readarray` was added as the
// more memorable spelling and the two are the same thing. The registry lists both and the
// dispatch sends them to the same place, the way nano and micro share an editor.
//
// The alternative people write when this is missing is
//
//	while IFS= read -r line; do lines+=("$line"); done < file
//
// which is four decisions long -- the `IFS=` to keep leading blanks, the `-r` to keep
// backslashes, the quoting to keep the line whole -- and each of them is a thing to get
// wrong. That is the argument for the builtin: not that the loop is slow, but that the
// loop is a quiz.
//
// **The delimiter is kept by default and `-t` strips it**, which is the opposite of what
// people expect and is bash's rule. A line read without `-t` still ends in its newline.

// mapfileOptions is what the operands asked for.
type mapfileOptions struct {
	name string
	// strip is -t: remove the delimiter from each element.
	strip bool
	// count is -n: stop after this many lines. Zero means everything.
	count int
	// origin is -O: the index to begin assigning at, leaving earlier elements alone.
	origin int
	// skip is -s: discard this many lines before keeping any.
	skip int
	// delimiter is -d, a newline unless something else was named. An empty -d '' means
	// the NUL byte, which is how `find -print0` output is read.
	delimiter byte
	// descriptor is -u.
	descriptor int
	// callback is -C, run before every quantum-th line is assigned, -c.
	callback string
	quantum  int
}

// mapfileQuantum is -c's where it is not given.
const mapfileQuantum = 5000

func (r *Runtime) mapfile(ctx context.Context, name string, args []string) lineResult {
	options, err := parseMapfileOptions(args)
	if err != nil {
		fmt.Fprintf(r.streams.Stderr, "%s%s: %v\n", r.diagnosticPrefix(), name, err)
		return lineResult{status: 2}
	}
	if options.callback != "" {
		return r.mapfileCalling(ctx, name, options)
	}
	return lineResult{status: r.mapfileWhole(ctx, name, options)}
}

func (r *Runtime) mapfileWhole(ctx context.Context, name string, options mapfileOptions) int {
	if r.isReadonly(options.name) {
		fmt.Fprintf(r.streams.Stderr, "%s%s: %s: is read only\n", r.diagnosticPrefix(), name, options.name)
		return 1
	}
	input, err := r.fds.reader(options.descriptor)
	if err != nil {
		fmt.Fprintf(r.streams.Stderr, "%s%s: %v\n", r.diagnosticPrefix(), name, err)
		return 1
	}
	lines := make([]string, 0, 16)
	err = readMapfileLines(ctx, input, options, func(line string) bool {
		lines = append(lines, line)
		return true
	})
	if err != nil {
		if ctx.Err() != nil {
			return contextStatus(ctx)
		}
		fmt.Fprintf(r.streams.Stderr, "%s%s: %v\n", r.diagnosticPrefix(), name, err)
		return 1
	}
	// -O assigns *into* the array rather than replacing it, which is what makes it
	// useful for reading two files into one list. Without an origin the array is
	// replaced outright, so a second mapfile does not append to the first by accident.
	if options.origin > 0 {
		for offset, line := range lines {
			r.arrays.setElement(options.name, int64(options.origin+offset), line)
		}
	} else {
		r.arrays.set(options.name, lines)
	}
	r.syncArrayScalar(options.name)
	r.markVarMutation(options.name)
	return 0
}

// readMapfileLines gives take each line until the count is met, the stream ends or take is done.
func readMapfileLines(ctx context.Context, input io.Reader, options mapfileOptions, take func(string) bool) error {
	// With a count, what comes after the lines counted is left for the next command, as bash leaves it.
	if options.count > 0 {
		exact, giveBack := exactReader(input)
		defer giveBack()
		input = exact
	}
	reader := bufio.NewReader(input)
	for read := 0; options.count == 0 || read < options.skip+options.count; read++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		chunk, err := reader.ReadString(options.delimiter)
		if chunk == "" && err != nil {
			// End of stream with nothing pending. A read error that arrives *with*
			// data is not an error yet: the last line of a file with no terminator
			// comes back exactly this way, and dropping it would lose it.
			if err == io.EOF {
				break
			}
			return err
		}
		if read < options.skip {
			continue
		}
		if options.strip {
			chunk = strings.TrimSuffix(chunk, string(options.delimiter))
		}
		// A line ends at its first NUL, as bash's mapfile ends it -- `read` drops the NUL
		// instead, in bash as here -- and so does a `-d ''` element without -t.
		if before, _, cut := strings.Cut(chunk, "\x00"); cut {
			chunk = before
		}
		if !take(chunk) || err != nil {
			break
		}
	}
	return nil
}

func parseMapfileOptions(args []string) (mapfileOptions, error) {
	options := mapfileOptions{delimiter: '\n', quantum: mapfileQuantum}
	index := 0
	for ; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			index++
			break
		}
		if len(arg) < 2 || arg[0] != '-' {
			break
		}
		letter := arg[1]
		// The valued options take the rest of the word or the next one, which is how
		// `-n3` and `-n 3` both work in bash.
		value := arg[2:]
		needsValue := strings.ContainsRune("ndOsuCc", rune(letter))
		if needsValue && value == "" {
			index++
			if index >= len(args) {
				return options, fmt.Errorf("-%c: option requires an argument", letter)
			}
			value = args[index]
		}
		switch letter {
		case 't':
			options.strip = true
		case 'd':
			// An empty delimiter is the NUL byte, which is what reads `find -print0`.
			if value == "" {
				options.delimiter = 0
				break
			}
			options.delimiter = value[0]
		case 'n', 'O', 's', 'u':
			number, err := strconv.Atoi(value)
			if err != nil || number < 0 {
				return options, fmt.Errorf("%s: invalid number", value)
			}
			switch letter {
			case 'n':
				options.count = number
			case 'O':
				options.origin = number
			case 's':
				options.skip = number
			case 'u':
				options.descriptor = number
			}
		case 'C':
			options.callback = value
		case 'c':
			quantum, err := strconv.Atoi(value)
			if err != nil || quantum <= 0 {
				return options, fmt.Errorf("%s: invalid callback quantum", value)
			}
			options.quantum = quantum
		default:
			return options, fmt.Errorf("-%c: invalid option", letter)
		}
	}
	rest := args[index:]
	switch len(rest) {
	case 0:
		// bash defaults the name to MAPFILE, and so does this: `mapfile < f` then
		// `${MAPFILE[@]}` is a real idiom rather than a mistake.
		options.name = "MAPFILE"
	case 1:
		options.name = rest[0]
	default:
		return options, fmt.Errorf("too many arguments")
	}
	if options.name == "" {
		return options, fmt.Errorf("invalid array name")
	}
	return options, nil
}
