package runtime

import (
	"context"
	"strconv"
	"strings"
)

// Arithmetic sees the text after expansion, not before.
//
// `for ((i=0; i<${#a[@]}; i++))` -- the standard way to walk an array -- reported
// `arithmetic syntax error: unexpected "$"`, because the evaluator was handed the
// expression exactly as written and its lexer has no `$`. So did `$(( ${#a[@]} ))`
// and anything else naming a parameter with a dollar.
//
// The evaluator itself already reads a bare name (`$((i+1))` works), which is why
// this was easy to miss: the spelling without the dollar worked and the spelling
// with it did not, and both are common.
//
// bash expands the expression first, then evaluates the result. This does the same:
// `$name`, `${...}`, the positional and special parameters, a command substitution --
// `$(( $(echo 2) * 3 ))` -- and a nested `$((...))`. A `$` that begins none of those is
// left for the evaluator to refuse by name rather than silently becoming zero.

// expandArithmeticText replaces each parameter reference in an arithmetic expression
// with its value.
//
// Everything else is copied through untouched, including the operators and the
// blanks: the result goes to the arithmetic lexer, which has its own idea of what a
// token is, and rewriting anything but the references would be this function
// guessing at that.
func (r *Runtime) expandArithmeticText(ctx context.Context, text string, savedStatus int) string {
	return r.expandEmbeddedParameters(ctx, text, savedStatus)
}

// arithmeticExpansionText is a $((...))'s expression ready to evaluate. In bash mode its own
// double quotes are removed first, as bash removes them -- $(("1+2"*3)) is 7 -- where busybox
// calls any quote there a syntax error, which nemosh and sh keep. (( )), for (( )) and a
// subscript are bash's alone and remove them under every name (withoutArithmeticQuotes).
func (r *Runtime) arithmeticExpansionText(ctx context.Context, text string, savedStatus int) string {
	if r.BashMode() {
		text = withoutArithmeticQuotes(text)
	}
	return r.expandArithmeticText(ctx, text, savedStatus)
}

// expandEmbeddedParameters replaces each parameter reference in a piece of text with
// its value, leaving everything else alone.
//
// Shared by arithmetic and by the word of a parameter operator, because they need the
// same thing: `$(( $i + 1 ))` and `${x:-${y}}` are both text with references in it,
// and the operand path used to look the whole word up as a variable name -- so
// `${x:-${y}}` asked for a variable called `{y}` and found nothing.
func (r *Runtime) expandEmbeddedParameters(ctx context.Context, text string, savedStatus int) string {
	return r.expandEmbeddedParametersIn(ctx, text, savedStatus, quoteUnquoted)
}

// expandEmbeddedParametersIn is expandEmbeddedParameters in the quoting given. In double
// quotes a reference's word takes a single quote as an ordinary character, as it does where
// the reference is itself written in double quotes: with x set, the pattern of
// `"${y#"${x+'q'}"}"` and the replacement of `"${x/a/"${x+'q'}"}"` are the three characters
// 'q', quotes and all, in both references. The embedded one was read as unquoted and its
// quotes removed.
func (r *Runtime) expandEmbeddedParametersIn(ctx context.Context, text string, savedStatus int, quote quoteContext) string {
	if !strings.ContainsRune(text, '$') {
		return text
	}
	var out strings.Builder
	for index := 0; index < len(text); index++ {
		if text[index] != '$' {
			out.WriteByte(text[index])
			continue
		}
		// `$((...))` before `$(...)`, which took it for a command in a subshell: the inner
		// half of `$((1+$((2))))` ran a command named 2, and `${x:-$((1+1))}` one named
		// 1+1. Evaluated here and written as its number, which is what both references do.
		if strings.HasPrefix(text[index:], "$((") {
			if end, ok := arithmeticExpansionEnd(text, index+3); ok {
				value, err := r.evaluateArithmetic(r.arithmeticExpansionText(ctx, text[index+3:end-1], savedStatus))
				if err != nil {
					r.arithmeticExpansionFailed(err)
				} else {
					out.WriteString(strconv.FormatInt(value, 10))
				}
				index = end
				continue
			}
		}
		// `$(...)` -- a command substitution. `$(( $(cmd) * 3 ))` reported
		// `unexpected "$"` and `${x:-$(cmd)}` printed the text at the reader, because
		// this walk had nothing for it and left the dollar standing.
		if index+1 < len(text) && text[index+1] == '(' {
			if end, ok := commandSubstitutionEnd(text, index+2); ok {
				out.WriteString(r.runEmbeddedSubstitution(ctx, text[index+2:end], savedStatus))
				index = end
				continue
			}
		}
		end := parameterEnd(text, index+1)
		if end <= index+1 {
			// A `$` that begins nothing this can read. Left as it was, so whatever
			// consumes the result names it rather than this silently dropping it.
			out.WriteByte(text[index])
			continue
		}
		reference := text[index:end]
		values := r.expandParameterPart(ctx, wordPart{kind: wordPartParameter, text: reference, quote: quote}, savedStatus)
		// Joined with a blank, which is what an unquoted `${a[@]}` would produce
		// anyway. An expression using it as a number wants `${#a[@]}`, and one that
		// really does hold several numbers was never going to evaluate.
		out.WriteString(strings.Join(values, " "))
		index = end - 1
	}
	return out.String()
}

// runEmbeddedSubstitution runs a `$(...)` found inside a piece of text and answers
// with its output, trailing newlines removed.
//
// It parses and runs through the same path a command substitution in an ordinary word
// takes, so the two cannot disagree about what `$(echo a; echo b)` produces. A script
// that will not parse yields the empty string rather than a diagnostic, because this
// runs while a word is being built and there is nowhere here to report to -- the same
// arrangement expandBracedParameter's callers already live with.
func (r *Runtime) runEmbeddedSubstitution(ctx context.Context, script string, savedStatus int) string {
	parsed, err := r.parseHere(script)
	if err != nil {
		return ""
	}
	return r.commandSubstitutionScript(ctx, parsed, savedStatus)
}
