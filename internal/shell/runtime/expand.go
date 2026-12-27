package runtime

import (
	"context"
	"strconv"
	"strings"
)

// expandCommandWord is expandWord followed by the pathname expansion of POSIX
// 2.6.6. It is separate because that step applies to a command's words, its
// redirect operands, and a for-loop's word list, but never to a case pattern --
// there the pattern is the whole point, and globbing `*)` against the
// filesystem would take the default arm away.
func (r Runtime) expandCommandWord(ctx context.Context, item word, savedStatus int) []string {
	// bash's tildes in an argument like an assignment; see argument_tilde_bash.go.
	item = r.bashArgumentTilde(item)
	if text, ok := plainWord(item); ok {
		return []string{text}
	}
	// Brace expansion first, and it is the only expansion that turns one word
	// into several *before* anything is looked up. See brace.go: with `x=1`,
	// `echo {$x,2}` prints `1 2`, so the split has to happen while the parameter
	// is still unexpanded.
	//
	// Only where a brace could be: in an unquoted literal, the one place brace.go looks. Every
	// word went through it, split into an atom per character to find none.
	if !r.options.braceExpand || !mayHoldBrace(item) {
		return r.expandOneCommandWord(ctx, item, savedStatus)
	}
	var expanded []string
	for _, braced := range r.braceWords(item) {
		expanded = append(expanded, r.expandOneCommandWord(ctx, braced, savedStatus)...)
	}
	return expanded
}

// plainWord is the text of a word that expands to exactly itself: one unquoted literal, with no
// tilde to expand, no brace, and no pattern character, so that no step of the expansion would
// change it. Most of the words a script runs are such words -- `[`, `-lt`, `true`, a path --
// and each was copied through a field builder twice to arrive back where it started.
func plainWord(item word) (string, bool) {
	if len(item.parts) != 1 || item.expandTilde || item.assignmentTilde || item.valueTilde {
		return "", false
	}
	part := item.parts[0]
	if part.kind != wordPartLiteral || part.quote != quoteUnquoted || part.text == "" ||
		strings.IndexByte(part.text, '{') >= 0 || containsGlobMeta(part.text) && isPathnamePattern(part.text) {
		return "", false
	}
	return part.text, true
}

// mayHoldBrace reports whether brace expansion could find a group in the word: a brace in one of
// its unquoted literals, which is the only text brace.go reads.
func mayHoldBrace(item word) bool {
	for _, part := range item.parts {
		if part.kind == wordPartLiteral && part.quote == quoteUnquoted && strings.IndexByte(part.text, '{') >= 0 {
			return true
		}
	}
	return false
}

func (r *Runtime) expandOneCommandWord(ctx context.Context, item word, savedStatus int) []string {
	fields, patterns := r.expandWordFields(ctx, item, savedStatus)
	return r.globFields(fields, patterns)
}

// globFields is a word's fields with each that is a pattern replaced by the paths it matches.
func (r *Runtime) globFields(fields, patterns []string) []string {
	// Fields none of which is a pattern, as $i is and "${a[@]}", are the list the builder made.
	if patterns == nil || len(fields) == 1 && !isPathnamePattern(patterns[0]) {
		return fields
	}
	var expanded []string
	for index, field := range fields {
		if patterns[index] == "" || !isPathnamePattern(patterns[index]) {
			expanded = append(expanded, field)
			continue
		}
		matches := r.expandPathnames(patterns[index])
		if len(matches) == 0 {
			// A pattern matching nothing stays exactly as written, which is POSIX.
			// `shopt -s nullglob` asks for the other answer -- the field disappears --
			// which is what makes `for f in *.none` iterate zero times instead of once
			// over the pattern itself. `shopt -s failglob` makes it an error, and comes
			// first, as in bash; see failglob.go.
			if r.options.failGlob {
				r.reportGlobFailure(field)
				continue
			}
			if !r.options.nullGlob {
				expanded = append(expanded, field)
			}
			continue
		}
		expanded = append(expanded, matches...)
	}
	return expanded
}

func (r Runtime) expandWord(ctx context.Context, item word, savedStatus int) []string {
	build := r.newFieldBuilder()
	build.textOnly = true
	fields, _ := r.buildWordFields(ctx, item, savedStatus, &build)
	return fields
}

// expandWordFields returns the fields and, for each of them, the pathname pattern it is when
// an unquoted part contributed a pathname metacharacter to it, or the empty string. Quoting
// is what decides: `echo "*"` prints a star and `echo *` lists the directory, and the only
// thing that tells them apart is where the star came from.
//
// The parts are expanded in order into a fieldBuilder, which splits what an unquoted
// expansion produced across the whole word; see field_builder.go. A word that comes to no
// field at all disappears rather than becoming one empty field -- which is what makes
// `set -- $empty` leave no positional parameters.
func (r *Runtime) expandWordFields(ctx context.Context, item word, savedStatus int) ([]string, []string) {
	build := r.newFieldBuilder()
	return r.buildWordFields(ctx, item, savedStatus, &build)
}

// buildWordFields is expandWordFields into a builder of the caller's, which may split otherwise.
func (r *Runtime) buildWordFields(ctx context.Context, item word, savedStatus int, build *fieldBuilder) ([]string, []string) {
	for _, part := range r.tildeParts(item) {
		switch part.kind {
		case wordPartLiteral:
			build.text(part.text, part.quote == quoteUnquoted)
		case wordPartEscaped:
			// Its backslash was removed by the lexer, so its metacharacter is data no
			// matter where it sits.
			build.text(part.text, false)
		case wordPartParameter:
			r.buildParameter(ctx, build, part, savedStatus)
		case wordPartArithmetic:
			// Expanded before evaluated: the evaluator's lexer has no `$`. See
			// arithmetic_expand.go.
			value, err := r.evaluateArithmetic(r.arithmeticExpansionText(ctx, part.text, savedStatus))
			if err != nil {
				r.arithmeticExpansionFailed(err)
				return nil, nil
			}
			// Split and globbed when unquoted, as a parameter's value is (POSIX 2.6.5, 2.6.6),
			// in both references: with IFS=0, $((1001)) is 1, "" and 1, and the - of
			// $((-9)) in [0$((-9))] makes the range 0-9. It went in as quoted text.
			build.expansion(strconv.FormatInt(value, 10), part.quote)
		case wordPartProcessSubstitution, wordPartOutputSubstitution:
			if part.kind == wordPartOutputSubstitution {
				build.text(r.expandOutputSubstitution(ctx, part.script, savedStatus), false)
			} else {
				build.text(r.expandProcessSubstitution(ctx, part.script, savedStatus), false)
			}
		case wordPartCommandSubstitution:
			if part.script != nil {
				build.expansion(r.commandSubstitutionScript(ctx, *part.script, savedStatus), part.quote)
			}
		}
	}
	fields, patterns := build.finish()
	if len(fields) == 0 {
		if !item.quotedEmpty {
			return nil, nil
		}
		fields, patterns = []string{""}, nil
	}
	return fields, patterns
}

// buildParameter adds a parameter expansion to the word being built.
func (r *Runtime) buildParameter(ctx context.Context, build *fieldBuilder, part wordPart, savedStatus int) {
	// Through a nameref, `${!ref}` is the name it leads to; see nameref.go.
	if name, ok := r.namerefIndirection(part.text); ok {
		build.expansion(name, part.quote)
		return
	}
	part.text = r.namerefText(part.text)
	// `${!ref...}` is the expansion of the parameter ref names; see parameter_indirect.go.
	if text, indirect, err := r.indirectText(ctx, part.text, savedStatus); indirect {
		if err != nil || text == "" {
			if err != nil {
				r.reportIndirectError(err)
			}
			build.expansion("", part.quote)
			return
		}
		part.text = text
	}
	// A default's word is fields of its own; see parameter_default_fields.go.
	if r.buildDefault(ctx, build, part, savedStatus) {
		return
	}
	// Unquoted, an array's `*` forms are a field per element, as `$*` is: with IFS empty,
	// `${a[*]}` over (a 'b c') is a and b c, in bash. They were joined first, into ab c.
	star := part.quote == quoteUnquoted && isArrayStarReference(part.text)
	expander := *r
	expander.starFields = star
	values := expander.expandParameterPart(ctx, part, savedStatus)
	if joined, isList := r.assignedList(part, values); isList {
		build.text(joined, false)
		return
	}
	list := positionalList(part.text)
	switch {
	// Unquoted, `$@`, `$*` and `${a[@]}` are a field per element, each split in turn, an
	// empty one vanishing, or in bash mode, and for an array, which is bash's alone, joined by
	// IFS and split; see unquotedList.
	case part.quote == quoteUnquoted && (isArrayAtReference(part.text) || star || list == "$@" || list == "$*"):
		joiner := r.starSeparator()
		if list == "$@" {
			joiner = r.atSeparator()
		}
		build.unquotedList(values, joiner, r.BashMode() || isArrayAtReference(part.text) || star)
	// `"${a[@]}"` is one word per element, exactly as `"$@"` is -- which is the whole
	// reason arrays are worth having, since it is the only form that keeps an element
	// containing a blank intact.
	case part.quote != quoteSingle && (isArrayAtReference(part.text) || list == "$@"):
		build.quotedList(values)
	default:
		build.expansion(values[0], part.quote)
	}
}
