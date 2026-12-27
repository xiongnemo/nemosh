package runtime

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/xiongnemo/nemosh/internal/shellquote"
)

// export's and readonly's options.
//
// `export -n name` takes name out of the environment and keeps its value, as busybox's does.
// It was "export: -n: bad variable name", a shell error, so a script that meant to stop
// passing something on ended instead. `-f`, bash's exported function, is busybox's "illegal
// option", which ends a script there too, as nemosh and sh; bash mode exports the function
// (export_function.go). `readonly` with no names, or -p, lists the read-only names in
// busybox's form, `readonly NAME='value'`, and printed nothing; `readonly -a` and `-A` declare
// a read-only array, as bash's do.

// exportFlags are export's options: -n to take names out of the environment, -a or -A for
// arrays of that kind, and -f for functions.
type exportFlags struct {
	unexport, functions bool
	arrays              rune
}

// exportOptions reads export's leading options: -n to take names out of the environment, -p
// to list. done reports that export has answered, with status. In bash mode -a and -A are
// bash's: a name is exported as any is, and with none the exported arrays of that kind are
// listed (listExportedArrays); -f is bash's too. busybox's illegal option stays the answer for
// all three as nemosh or sh.
func (r *Runtime) exportOptions(args []string) (flags exportFlags, operands []string, status int, done bool) {
	for len(args) > 0 && len(args[0]) > 1 && args[0][0] == '-' {
		if args[0] == "--" {
			return flags, args[1:], 0, false
		}
		for _, letter := range args[0][1:] {
			switch {
			case letter == 'n':
				flags.unexport = true
			case letter == 'p':
			case (letter == 'a' || letter == 'A') && r.BashMode():
				flags.arrays = letter
			case letter == 'f' && r.BashMode():
				flags.functions = true
			default:
				fmt.Fprintf(r.streams.Stderr, "%sexport: illegal option -%c\n", r.diagnosticPrefix(), letter)
				r.raiseShellError()
				return exportFlags{}, nil, 2, true
			}
		}
		args = args[1:]
	}
	return flags, args, 0, false
}

// readonlyOptions reads readonly's leading options: -p to list, -a and -A for an array, as
// `declare -ar` and `declare -Ar` have it.
func (r *Runtime) readonlyOptions(args []string) (declareOptions, []string, bool) {
	options := declareOptions{readonly: true}
	for len(args) > 0 && len(args[0]) > 1 && args[0][0] == '-' {
		if args[0] == "--" {
			return options, args[1:], true
		}
		for _, letter := range args[0][1:] {
			switch letter {
			case 'a':
				options.indexed = true
			case 'A':
				options.associative = true
			case 'p':
			default:
				fmt.Fprintf(r.streams.Stderr, "%sreadonly: illegal option -%c\n", r.diagnosticPrefix(), letter)
				r.raiseShellError()
				return options, nil, false
			}
		}
		args = args[1:]
	}
	return options, args, true
}

// listReadonly writes every read-only name as busybox does: `readonly NAME='value'`, or
// `readonly NAME` for one with no value; an array in declare's form.
func (r *Runtime) listReadonly() int {
	// Bash mode's is bash's; see attribute_listing_bash.go.
	if r.BashMode() {
		return r.bashAttributeListing("readonly", slices.Sorted(maps.Keys(r.readonly)))
	}
	for _, name := range slices.Sorted(maps.Keys(r.readonly)) {
		if r.arrays.isAssociative(name) || r.hasIndexedArray(name) {
			if text, ok := r.declarationText(name); ok {
				fmt.Fprintln(r.streams.Stdout, text)
			}
			continue
		}
		value, set := r.vars[name]
		if !set {
			// SHELLOPTS and BASHOPTS are computed; see shellopts.go.
			value, set = r.dynamicParameter(name)
		}
		if set {
			fmt.Fprintf(r.streams.Stdout, "readonly %s=%s\n", name, shellquote.Ash(value))
			continue
		}
		fmt.Fprintf(r.streams.Stdout, "readonly %s\n", name)
	}
	return 0
}

// readonlyArrays is `readonly -a name=(...)` and `-A`: each operand declared as declare -ar
// or -Ar declares it.
func (r *Runtime) readonlyArrays(ctx context.Context, options declareOptions, operands []string) int {
	for _, operand := range operands {
		target, _, _ := cutAssignment(operand)
		if name, _ := splitAssignmentTarget(target); !isValidVariableName(name) {
			return r.refuseName("readonly: ", name)
		}
		if status := r.declareName(ctx, options, operand); status != 0 {
			return status
		}
	}
	return 0
}
