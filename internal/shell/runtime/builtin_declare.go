package runtime

import (
	"context"
	"fmt"
	"strings"

	"github.com/xiongnemo/nemosh/internal/shellquote"
)

// `declare` and `typeset` -- one name for two spellings, as in bash and ksh.
//
// It was not a builtin at all, so `declare -A m` was a command lookup that failed
// with `declare: not found`, and with it went associative arrays: there is no other
// way to say a name is one.
//
// What is accepted is what this shell can honour. The options it cannot are refused
// by name rather than ignored, because an ignored `-i` leaves a variable that is not
// an integer and a script that believes it is.

// declareBuiltin is `declare [-aAfFgilnprtux] [name[=value] ...]`.
func (r *Runtime) declareBuiltin(ctx context.Context, args []string) int {
	options, names, err := parseDeclareOptions(args)
	if err != nil {
		fmt.Fprintf(r.streams.Stderr, "%sdeclare: %v\n", r.diagnosticPrefix(), err)
		return 2
	}
	if options.functionNames {
		return r.declareFunctionNames(names)
	}
	if options.functionBodies && (options.trace || strings.ContainsRune(options.removed, 't')) {
		return r.traceFunctions(names, options.trace)
	}
	// `declare -fx f` exports f as `export -f` does, and `declare -f +x f` takes it back.
	if options.functionBodies && len(names) > 0 && (options.export || strings.ContainsRune(options.removed, 'x')) {
		status := 0
		for _, name := range names {
			status = max(status, r.exportFunction(name, options.export))
		}
		return status
	}
	if options.functionBodies {
		return r.declareFunctionBodies(names)
	}
	if len(names) == 0 {
		return r.listDeclarations(options)
	}
	if options.print {
		return r.printDeclarations(names)
	}
	// Every operand is declared, an earlier one's failure answered in the status, as bash's
	// declare goes on; one that raised a shell error ends it there.
	failed := 0
	for _, name := range names {
		if status := r.declareInFunction(ctx, options, name); status != 0 {
			if r.expansion.shellError {
				return status
			}
			failed = status
		}
	}
	return failed
}

// declareInFunction is declare's scope rule, bash's: inside a function a name it declares
// is the call's own, as `local` makes it, unless -g says otherwise. Every declaration here
// was global, so `f() { declare x=1; }` left x set after f returned, and `typeset` -- the
// ksh spelling a script uses for a local -- did the same.
func (r *Runtime) declareInFunction(ctx context.Context, options declareOptions, argument string) int {
	target, _, _ := cutAssignment(argument)
	if name, _ := splitAssignmentTarget(target); options.global || r.functionDepth == 0 || r.locals == nil || !isVariableName(assignedName(name)) {
		return r.declareName(ctx, options, argument)
	}
	return r.declareLocal(ctx, "declare", options, argument)
}

type declareOptions struct {
	associative bool
	indexed     bool
	readonly    bool
	export      bool
	print       bool
	// integer, lower and upper are -i -l -u; the removed set is the `+i +l +u +x`
	// that takes an attribute away again.
	integer, lower, upper bool
	removed               string
	// functionNames is -F; see declareFunctionNames. functionBodies is -f, the
	// definitions themselves; see declareFunctionBodies.
	functionNames  bool
	functionBodies bool
	// global is -g: inside a function the names are the caller's rather than the call's.
	global bool
	// nameref is -n; see nameref.go.
	nameref bool
	// trace is -t, bash's trace attribute; see declare_trace.go.
	trace bool
}

func parseDeclareOptions(args []string) (declareOptions, []string, error) {
	var options declareOptions
	index := 0
	for ; index < len(args); index++ {
		argument := args[index]
		if argument == "--" {
			index++
			break
		}
		if len(argument) >= 2 && argument[0] == '+' {
			for _, letter := range argument[1:] {
				// The kind and readonly too, which cannot be taken from a name that has them;
				// see keepsAttribute.
				if !strings.ContainsRune("aAfFgilnrtux", letter) {
					return options, nil, fmt.Errorf("+%c: invalid option", letter)
				}
			}
			options.removed += argument[1:]
			continue
		}
		if len(argument) < 2 || argument[0] != '-' {
			break
		}
		for _, letter := range argument[1:] {
			switch letter {
			case 'F':
				options.functionNames = true
			case 'f':
				options.functionBodies = true
			case 'i':
				options.integer = true
			case 'l':
				options.lower, options.upper = true, false
			case 'u':
				options.upper, options.lower = true, false
			case 'A':
				options.associative = true
			case 'a':
				options.indexed = true
			case 'r':
				options.readonly = true
			case 'x':
				options.export = true
			case 'p':
				options.print = true
			case 'g':
				options.global = true
			case 'n':
				options.nameref = true
			case 't':
				options.trace = true
			default:
				// bash's words: declare is bash's, which busybox has not.
				return options, nil, fmt.Errorf("-%c: invalid option", letter)
			}
		}
	}
	if options.associative && options.indexed {
		return options, nil, fmt.Errorf("-A and -a cannot both be given: a name is one kind or the other")
	}
	return options, args[index:], nil
}

// declareName applies one `name` or `name=value`.
func (r *Runtime) declareName(ctx context.Context, options declareOptions, argument string) int {
	target, value, assigned := cutAssignment(argument)
	name, appended := splitAssignmentTarget(target)
	if reference, ok := parseArrayReference(name); ok {
		// `declare m[k]=v` is not something to encourage, but it is what an
		// element assignment looks like and refusing it here would be arbitrary.
		if !assigned {
			return 0
		}
		if appended {
			if reference, value, assigned = r.appendedElement(ctx, reference, value); !assigned {
				return 1
			}
		}
		return r.assignElementByKind(ctx, reference, value)
	}
	if !isValidVariableName(name) {
		return r.notIdentifier("declare", argument)
	}
	if r.keepsAttribute(name, options.removed) || !r.declareArrayKind(name, options) {
		return 1
	}
	// Before the value, so `declare -i n=2+3` stores 5.
	r.applyDeclaredAttributes(name, options)
	if !assigned {
		r.markDeclared(name)
	}
	if options.nameref {
		if status := r.declareNameref(name, value, assigned); status != 0 {
			return status
		}
	} else if assigned {
		// `declare -a x=(one two)`. The lexer keeps the parenthesised list in one
		// word -- the `(` follows `x=`, which is the test it applies -- so it
		// arrives here whole and has to be split into elements. Without this it
		// became the single string `(one two)`. Only a literal written so is a list,
		// or any text like one under -a or -A: `declare x='(a b)'` is a string in
		// bash, and was an array here (arrayLiteralOperands).
		if inner, ok := parenthesisedList(value); ok && (options.indexed || options.associative || r.arrayOperands[argument]) {
			if status := r.assignCompound(ctx, name, inner, appended, 0); status != 0 {
				return status
			}
		} else {
			if appended {
				value = r.appendedValue(name, value)
			}
			// bash says which builtin refused, `declare: x: readonly variable`.
			if r.BashMode() && r.isReadonly(name) {
				return r.refuseReadonly("declare: ", name)
			}
			if status := r.assignVar(name, value); status != 0 {
				return status
			}
		}
	}
	if options.export {
		r.markExported(name)
	}
	if strings.ContainsRune(options.removed, 'x') {
		r.unexport(name)
	}
	if options.readonly {
		// The same set `readonly` writes to, so a name made read-only either way is
		// refused by the one check in assignVar.
		r.readonly[name] = struct{}{}
	}
	return 0
}

// keepsAttribute says, in bash's words, that a `+a`, `+A` or `+r` cannot be made: an array stays
// one and a readonly name stays readonly. On a name that is neither they mean nothing.
func (r *Runtime) keepsAttribute(name, removed string) bool {
	switch {
	case strings.ContainsRune(removed, 'a') && r.hasIndexedArray(name), strings.ContainsRune(removed, 'A') && r.arrays.isAssociative(name):
		fmt.Fprintf(r.streams.Stderr, "%sdeclare: %s: cannot destroy array variables in this way\n", r.diagnosticPrefix(), name)
	case strings.ContainsRune(removed, 'r') && r.isReadonly(name):
		r.refuseReadonly("declare: ", name)
	default:
		return false
	}
	return true
}

// assignElementByKind writes `m[k]=v`, choosing between a key and an index by what
// the name was declared as. The distinction is the whole point of `declare -A`:
// without it `m[k]` is an arithmetic subscript and `k` is a variable holding a
// number.
func (r *Runtime) assignElementByKind(ctx context.Context, reference arrayReference, value string) int {
	if r.arrays.isAssociative(reference.name) {
		key := r.resolveKey(ctx, reference.subscript)
		// An empty key names nothing, and bash refuses it and ends the script, as an
		// assignment error does; here it was a key of its own.
		if key == "" {
			fmt.Fprintf(r.streams.Stderr, "%s%s[%s]: bad array subscript\n", r.diagnosticPrefix(), reference.name, reference.subscript)
			r.raiseShellError()
			return 1
		}
		r.arrays.setKey(reference.name, key, value)
		return 0
	}
	return r.assignArrayElementText(ctx, reference, value)
}

// printDeclarations is `declare -p name...`; with no names it is listDeclarations.
//
// The form is bash's, because it is meant to be read back by the shell: a `declare -p`
// whose output cannot be pasted into a script is a listing, not a declaration.
//
// A name that is not there is 1, as in bash, and the others are printed all the same.
func (r *Runtime) printDeclarations(names []string) int {
	status := 0
	for _, name := range names {
		if !r.printOneDeclaration(strings.SplitN(name, "=", 2)[0]) {
			status = 1
		}
	}
	return status
}

func (r *Runtime) printOneDeclaration(name string) bool {
	text, found := r.declarationText(name)
	if !found {
		fmt.Fprintf(r.streams.Stderr, "%sdeclare: %s: not found\n", r.diagnosticPrefix(), name)
		return false
	}
	fmt.Fprintln(r.streams.Stdout, text)
	return true
}

// declarationText is a name written as the declaration that recreates it, which is what
// `declare -p` prints and what `${a[@]@A}` expands to for an array.
//
// With the name's attributes as flags, in bash's order: `declare -irx n="5"`. It printed
// `-a`, `-A` or `--` whatever else was true of the name.
//
// Each value and key is quoted as bash quotes it, see internal/shellquote. This used Go's
// quoting, which is not the shell's: `x=$'a\nb'` came back as the two characters \n, a `$`
// was left to expand when the line was read back, and a key with a blank came out bare.
func (r *Runtime) declarationText(name string) (string, bool) {
	flags := r.declareFlags(name)
	if r.arrays.unassigned(name) {
		// Declared and never assigned, as a scalar is; see declareUnassigned.
		return fmt.Sprintf("declare -%s %s", flags, name), true
	}
	if list, ok := r.arrayLiteralText(name); ok {
		return fmt.Sprintf("declare -%s %s=%s", flags, name, list), true
	}
	value, set := r.vars[name]
	if !set {
		if flags != "-" || r.attributes[name].declared {
			// Declared and never assigned: bash prints the attributes and no value.
			return fmt.Sprintf("declare -%s %s", flags, name), true
		}
		return "", false
	}
	return fmt.Sprintf("declare -%s %s=%s", flags, name, shellquote.Double(value)), true
}

// parenthesisedList reports the inside of a `(one two)` array literal.
func parenthesisedList(value string) (string, bool) {
	if !strings.HasPrefix(value, "(") || !strings.HasSuffix(value, ")") {
		return "", false
	}
	return value[1 : len(value)-1], true
}
