package applets

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// chmod is busybox's (coreutils/chmod.c): `chmod [-Rcvf] MODE[,MODE]... FILE...`. MODE is octal
// or symbolic, `u+x,go-w`, and is read against each FILE's own mode; see applyChmodMode. -R
// goes down through a directory after changing it, past the symbolic links it meets there,
// though a FILE named as one is followed. -v reports each FILE, -c only a FILE whose mode
// changes, and -f keeps a failed change quiet.
//
// Only octal was read, so `chmod +x build.sh`, `chmod a-w f` and `chmod -R 755 dir` all ended
// in `invalid mode`.
//
// A MODE may start with a dash, `-w`: the first word that begins with a dash and a letter
// chmod has no option for is the MODE, as busybox reads it. Options may follow the operands,
// as getopt lets them unless POSIXLY_CORRECT is set. A FILE that is not there is named and the
// rest are changed; a MODE that cannot be read ends chmod at the first FILE it is read against.
type chmodRequest struct {
	mode                             string
	umask                            uint32
	recurse, verbose, changes, quiet bool
	stdout, stderr                   io.Writer
	failed                           bool
	// referenced is that mode is --reference's file rather than a MODE.
	referenced bool
}

func newChmodApplet() Applet {
	return simpleApplet{name: "chmod", runContext: func(ctx context.Context, args []string, _ io.Reader, stdout, stderr io.Writer) error {
		view := ProcessViewFromContext(ctx)
		_, strict := view.LookupEnv("POSIXLY_CORRECT")
		request, files, err := parseChmodArguments(args, !strict)
		if err != nil {
			return err
		}
		request.umask, request.stdout, request.stderr = processFileModeMask(view), stdout, stderr
		if request.referenced {
			native, err := resolveHostPath(view, request.mode)
			if err != nil {
				return err
			}
			info, err := os.Stat(native)
			if err != nil {
				return cannotStat(request.mode, err)
			}
			request.mode = fmt.Sprintf("%o", info.Mode().Perm())
		}
		for _, file := range files {
			native, err := resolveHostPath(view, file)
			if err != nil {
				request.report(file, err)
				continue
			}
			if err := request.change(ctx, native, file, 0, nil); err != nil {
				return err
			}
		}
		if request.failed {
			return ExitStatus(1)
		}
		return nil
	}}
}

// set is one letter, and whether chmod has it.
func (r *chmodRequest) set(letter byte) bool {
	switch letter {
	case 'R':
		r.recurse = true
	case 'c':
		r.changes = true
	case 'v':
		r.verbose = true
	case 'f':
		r.quiet = true
	default:
		return false
	}
	return true
}

// readLong is GNU's long names for the letters, and --reference=FILE, whose mode is the MODE; it
// reports how many of the words after it were used.
func (r *chmodRequest) readLong(long string, after []string) (int, error) {
	name, value, attached := strings.Cut(long, "=")
	letter, err := longOptionLetter(longNames("chmod")+" reference=\x01", name)
	switch {
	case err != nil:
		return 0, err
	case letter == 1:
		used := 0
		if !attached {
			if len(after) == 0 {
				return 0, missingOptionArgument(name)
			}
			value, used = after[0], 1
		}
		r.mode, r.referenced = value, true
		return used, nil
	case attached && letter != 0:
		return 0, optionTakesNoArgument(name)
	case !r.set(letter):
		return 0, unknownLongOption("--" + long)
	}
	return 0, nil
}

// parseChmodArguments splits the options from the MODE and the FILEs.
func parseChmodArguments(args []string, permute bool) (chmodRequest, []string, error) {
	var request chmodRequest
	mode := -1
	for index, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			break
		}
		if len(arg) > 1 && strings.IndexByte("-Rcvf", arg[1]) < 0 {
			mode = index
			break
		}
	}
	var operands []string
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			operands = append(operands, args[index+1:]...)
			break
		}
		if index == mode || len(arg) < 2 || arg[0] != '-' {
			if operands = append(operands, arg); !permute {
				operands = append(operands, args[index+1:]...)
				break
			}
			continue
		}
		if long, found := strings.CutPrefix(arg, "--"); found {
			used, err := request.readLong(long, args[index+1:])
			if err != nil {
				return request, nil, err
			}
			index += used
			continue
		}
		for _, letter := range []byte(arg[1:]) {
			if !request.set(letter) {
				return request, nil, invalidOption(letter)
			}
		}
	}
	// With --reference there is no MODE to read.
	if request.referenced && len(operands) > 0 {
		return request, operands, nil
	}
	if len(operands) < 2 {
		return request, nil, missingOperand()
	}
	request.mode = operands[0]
	return request, operands[1:], nil
}

// change applies the MODE to one file, shown by the name it goes by in messages, and with -R
// to what a directory holds. Only a MODE that cannot be read is an error that ends chmod. info is
// what the directory that holds the file said of it, under -R, so it is not asked again.
func (r *chmodRequest) change(ctx context.Context, native, shown string, depth int, info os.FileInfo) error {
	if info == nil {
		var err error
		if info, err = os.Stat(native); err != nil {
			r.report(shown, err)
			return nil
		}
	}
	if depth > 0 && info.Mode()&os.ModeSymlink != 0 {
		return nil
	}
	current := chmodReckoned(native, info, r.umask, r.verbose || r.changes)
	mode, ok := applyChmodMode(r.mode, current, r.umask, info.IsDir())
	if !ok {
		return fmt.Errorf("invalid mode '%s'", r.mode)
	}
	if err := chmodApply(native, info, mode); err != nil {
		if r.failed = true; !r.quiet {
			r.report(shown, err)
		}
		return nil
	}
	if r.verbose || r.changes && current&0o7777 != mode&0o7777 {
		fmt.Fprintf(r.stdout, "mode of '%s' changed to %04o (%s)\n", shown, mode&0o7777, chmodModeLetters(mode))
	}
	if !r.recurse || !info.IsDir() {
		return nil
	}
	entries, err := os.ReadDir(native)
	if err != nil {
		r.report(shown, err)
		return nil
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		inner := shown + "/" + entry.Name()
		if os.IsPathSeparator(shown[len(shown)-1]) {
			inner = shown + entry.Name()
		}
		// What the listing read of an entry is its Lstat, so a link is not followed.
		entryInfo, err := entry.Info()
		if err != nil {
			r.report(inner, err)
			continue
		}
		if err := r.change(ctx, filepath.Join(native, entry.Name()), inner, depth+1, asLink(filepath.Join(native, entry.Name()), entryInfo)); err != nil {
			return err
		}
	}
	return nil
}

// report names a file chmod could not change, and makes its status 1.
func (r *chmodRequest) report(shown string, err error) {
	r.failed = true
	fmt.Fprintf(r.stderr, "chmod: %v\n", operandFailure(shown, err))
}
