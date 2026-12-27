package runtime

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// expandBracedParameter answers a `${...}` expansion. The operators are the ones
// POSIX 2.6.2 lists, plus the `${#name}` length form of 2.6.3.
//
// Only `-` and `:-` were implemented, and an unrecognised body fell through to
// the caller, which handed back the literal text: `${x%.txt}` expanded to the
// six characters `${x%.txt}` and exited 0. An operator that is not implemented
// has to say so rather than quietly become data, which is why the default case
// is an error now instead of a fallthrough.
func (r *Runtime) expandBracedParameter(ctx context.Context, body string, savedStatus int) (string, error) {
	if body == "" {
		return "", fmt.Errorf("bad substitution: ${}")
	}
	if length, ok := lengthOperand(body); ok {
		return r.expandParameterLength(ctx, length, savedStatus)
	}
	// A body that is a parameter reference and nothing else: a name, a
	// positional number, or one of the special symbols. `${2}` and `${?}` are
	// the commonest, and reaching the operator split with them would find the
	// `?` and call it an operator with no name in front of it.
	// `${!name}` is indirection. Before the operator split, because the `!` is a
	// prefix rather than an operator between a name and a word. The array forms
	// `${!a[@]}` never reach here; see array.go.
	if indirect, ok := strings.CutPrefix(body, "!"); ok && indirect != "" {
		return r.expandIndirectParameter(ctx, indirect, savedStatus)
	}
	if isBareParameterReference(body) {
		value, set := r.lookupParameter(ctx, body, savedStatus)
		if !set {
			r.reportUnsetParameter(body)
		}
		return value, nil
	}
	if name, transform, ok := splitTransform(body); ok {
		value, set := r.operandParameter(ctx, name, savedStatus)
		if !set {
			r.reportUnsetParameter(name)
		}
		return r.transformParameter(ctx, name, transform, value, set, savedStatus)
	}
	name, operator, word, ok := splitParameterOperator(body)
	if !ok {
		return "", fmt.Errorf("bad substitution: ${%s}", body)
	}
	value, set := r.operandParameter(ctx, name, savedStatus)
	switch operator {
	case "-", ":-", "=", ":=", "+", ":+", "?", ":?":
		return r.applyDefaultOperator(ctx, name, operator, word, value, set, savedStatus)
	}
	// Every other operator works on the value, so under `set -u` an unset one is the error it
	// is bare. `${v#x}`, `${v/x/y}`, `${v:0}` and the rest went on with the empty string, and
	// the script with them, where both references stop it; see reportUnsetParameter.
	if !set {
		r.reportUnsetParameter(name)
	}
	switch operator {
	case ":":
		// No offset at all is no substring, and both references refuse it: `${v:}` was the whole
		// value. One written empty is 0, `${v::2}` and `${v:$e}`.
		if word == "" {
			return "", fmt.Errorf("bad substitution: ${%s}", body)
		}
		return r.parameterSubstring(ctx, value, word, savedStatus)
	case "/", "//", "/#", "/%":
		// An unset parameter has nothing to replace in, as both references read it: `${v/#/:}`
		// is a colon before v only when v is set. The empty string it was matched `*` and the
		// anchored empty patterns, and gave the replacement.
		if !set {
			return "", nil
		}
		return parameterReplace(value, operator, r.expandReplaceSpec(ctx, word, operator, savedStatus), r.noCaseMatch(), r.options.patsubReplacement), nil
	case "^", "^^", ",", ",,", "~", "~~":
		return parameterCase(value, operator, r.expandOperand(ctx, word, operandPattern, savedStatus)), nil
	default:
		return trimParameter(operator, value, r.expandOperand(ctx, word, operandPattern, savedStatus)), nil
	}
}

// The colon forms treat an empty value as absent; the bare forms only care
// whether the parameter is set at all.
func (r *Runtime) applyDefaultOperator(ctx context.Context, name, operator, word, value string, set bool, savedStatus int) (string, error) {
	missing := !set
	if strings.HasPrefix(operator, ":") {
		missing = !set || value == ""
	}
	switch strings.TrimPrefix(operator, ":") {
	case "+":
		if missing {
			return "", nil
		}
		return r.expandOperand(ctx, word, operandValue, savedStatus), nil
	case "?":
		if !missing {
			return value, nil
		}
		// With no word the message is busybox's varunset's, and `:?` adds `or null` to it:
		// `${x:?}` is `x: parameter not set or null`. A word written is the message as it
		// expands, empty included -- `${x?$e}` with e empty is `x: ` in both references. The
		// default was said for both, and `:?` said `?`'s.
		if word == "" {
			message := "parameter not set"
			if strings.HasPrefix(operator, ":") {
				message += " or null"
			}
			return "", parameterAbsent(name + ": " + message)
		}
		return "", parameterAbsent(name + ": " + r.expandOperand(ctx, word, operandValue, savedStatus))
	case "=":
		if !missing {
			return value, nil
		}
		// `=` assigns as well as substitutes, which is the only expansion that
		// changes the shell's state.
		assigned := r.expandOperand(ctx, word, operandValue, savedStatus)
		if reference, element := parseArrayReference(name); element {
			if r.assignElementByKind(ctx, reference, assigned) != 0 {
				return "", errReadonlyTarget
			}
			return assigned, nil
		}
		// busybox's words, from setvar; bash says `$1: cannot assign in this way`, as bash
		// mode does.
		if !isVariableName(name) && r.BashMode() {
			return "", fmt.Errorf("$%s: cannot assign in this way", name)
		}
		if !isVariableName(name) {
			return "", fmt.Errorf("%s: bad variable name", name)
		}
		// Through assignVar, so a readonly name refuses and an exported one reaches
		// the environment; this wrote the map directly and did neither.
		if r.assignVar(name, assigned) != 0 {
			return "", errReadonlyTarget
		}
		return assigned, nil
	default:
		if missing {
			return r.expandOperand(ctx, word, operandValue, savedStatus), nil
		}
		return value, nil
	}
}

func (r *Runtime) expandParameterLength(ctx context.Context, name string, savedStatus int) (string, error) {
	// A positional or special parameter has a length too: `${#1}` is how a script
	// checks the size of its first argument, and it reported `bad substitution`.
	if !isVariableName(name) && name != "@" && name != "*" {
		if !isBareParameterReference(name) {
			return "", fmt.Errorf("bad substitution: ${#%s}", name)
		}
		value, set := r.lookupParameter(ctx, name, savedStatus)
		if !set {
			r.reportUnsetParameter(name)
		}
		return strconv.Itoa(len([]rune(value))), nil
	}
	if name == "@" || name == "*" {
		return strconv.Itoa(len(r.params.values)), nil
	}
	// The length of an unset name is an error under `set -u`, as the name alone is.
	value, set := r.lookupParameter(ctx, name, savedStatus)
	if !set {
		r.reportUnsetParameter(name)
	}
	return strconv.Itoa(len([]rune(value))), nil
}

// operandParameter is the value an operator works on, and whether it is set: an array
// element's own, for `${a[1]:-d}` and every other operator on one, which lookupParameter
// does not reach -- each of them read the element as unset.
func (r *Runtime) operandParameter(ctx context.Context, name string, savedStatus int) (string, bool) {
	if reference, element := parseArrayReference(name); element {
		elements, exists := r.elementsFor(ctx, reference)
		return strings.Join(elements, " "), exists && len(elements) > 0
	}
	return r.lookupParameter(ctx, name, savedStatus)
}

// lookupParameter reads a name the way an expansion sees it: a positional
// parameter by number, a special parameter by symbol, and anything else from
// the shell variables.
func (r *Runtime) lookupParameter(ctx context.Context, name string, savedStatus int) (string, bool) {
	if number, ok := positionalNumber(name); ok {
		if number <= len(r.params.values) {
			return r.params.values[number-1], true
		}
		return "", false
	}
	switch name {
	case "*":
		// A value, so joined as `"$*"` is: by IFS's first character.
		return strings.Join(r.params.values, r.starSeparator()), true
	case "0", "?", "#", "@", "-", "$":
		return r.expandScalarParameterText(ctx, "$"+name, savedStatus), true
	}
	if target, looped := r.namerefTarget(name); looped {
		return "", false
	} else if target != name {
		return r.operandParameter(ctx, target, savedStatus)
	}
	if value, set := r.scalarVariable(name); set {
		return value, true
	}
	// After the stored variables, so a script that set one of these names sees what
	// it set. See special_vars.go.
	if value, ok := r.dynamicParameter(name); ok {
		return value, true
	}
	return "", false
}

// positionalNumber is the positional parameter name names, when it is a number above zero as
// Atoi reads one. Atoi is asked only where a number could begin -- a digit, or a sign before one
// -- since the error it returns for a name was an allocation, for every variable read.
func positionalNumber(name string) (int, bool) {
	if !mayBeNumber(name) {
		return 0, false
	}
	number, err := strconv.Atoi(name)
	return number, err == nil && number > 0
}

// mayBeNumber is whether Atoi could read name: it begins with a digit, or a sign before one.
func mayBeNumber(name string) bool {
	digit := func(at int) bool { return at < len(name) && name[at] >= '0' && name[at] <= '9' }
	return digit(0) || len(name) > 0 && (name[0] == '+' || name[0] == '-') && digit(1)
}

func (r *Runtime) expandScalarParameterText(ctx context.Context, text string, savedStatus int) string {
	if !strings.ContainsRune(text, '$') {
		return text
	}
	if !strings.HasPrefix(text, "$") || len(text) == 1 {
		// A reference somewhere other than the start: `${x:-pre${y}post}`. Returning
		// the text unchanged here is what left the inner reference sitting in the
		// output as its own characters.
		return r.expandEmbeddedParameters(ctx, text, savedStatus)
	}
	switch text {
	case "$0":
		return r.params.name
	case "$?":
		return strconv.Itoa(savedStatus)
	case "$#":
		return strconv.Itoa(len(r.params.values))
	case "$@", "$*":
		return strings.Join(r.params.values, " ")
	case "$-":
		return r.options.letters()
	case "$$":
		// The shell's own process id, which is what a script builds a temporary name
		// out of. It was empty, so `/tmp/work.$$` was `/tmp/work.` for every run and
		// two scripts collided.
		if r.special != nil {
			return strconv.Itoa(r.special.pid)
		}
		return strconv.Itoa(os.Getpid())
	}
	if len(text) == 2 && text[1] >= '1' && text[1] <= '9' {
		index := int(text[1] - '1')
		if index < len(r.params.values) {
			return r.params.values[index]
		}
		return ""
	}
	if isVariableName(strings.TrimPrefix(text, "$")) {
		return r.vars[strings.TrimPrefix(text, "$")]
	}
	// Anything else is text with references in it -- `${y}`, `pre$y post`, a nested
	// default. Looking the whole thing up as a variable name is what made
	// `${x:-${y}}` produce a stray brace. See expandEmbeddedParameters.
	return r.expandEmbeddedParameters(ctx, text, savedStatus)
}

func isBareParameterReference(body string) bool {
	if isVariableName(body) {
		return true
	}
	// Atoi only where a number could begin: its error for `x#*/` was an allocation a trim.
	if mayBeNumber(body) {
		if number, err := strconv.Atoi(body); err == nil && number >= 0 {
			return true
		}
	}
	switch body {
	case "?", "#", "@", "*", "-", "$", "!":
		return true
	}
	return false
}

func isVariableName(name string) bool {
	if name == "" || ('0' <= name[0] && name[0] <= '9') {
		return false
	}
	for i := 0; i < len(name); i++ {
		if !isNameByte(name[i]) {
			return false
		}
	}
	return true
}
