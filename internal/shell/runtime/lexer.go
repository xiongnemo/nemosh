package runtime

import (
	"errors"
	"strings"
)

type tokenKind uint8

const (
	tokenWord tokenKind = iota
	tokenAndIf
	tokenOrIf
	tokenPipe
	tokenRedirect
	tokenBackground
	// tokenPipeStderr is `|&`, which never leaves the lexer; see expandPipeStderr.
	tokenPipeStderr
)

type shellToken struct {
	kind            tokenKind
	value           string
	literalDollarAt map[int]struct{}
	parsed          *word
	// raw is a word as it was written, quotes and all, for an error that names it.
	raw   string
	group *parsedGroup
	// arrayLiteral marks a declaration utility's operand written as an array literal,
	// `x=(a b)`, and not one that only expanded to text like it; see arrayOperands.
	arrayLiteral bool
	// offset is where the token begins in the text it was read from; see line_breaks.go.
	offset int
}

func scanShellTokens(line string) ([]shellToken, error) {
	return scanShellTokensWithBudget(line, &parseBudget{}, 0)
}

func scanShellTokensWithBudget(line string, budget *parseBudget, depth int) ([]shellToken, error) {
	tokens, _, err := scanShellTokensWithPositions(line, budget, depth)
	return tokens, err
}

func scanShellTokensWithPositions(line string, budget *parseBudget, depth int) ([]shellToken, []int, error) {
	var tokens []shellToken
	var starts []int
	var buffer strings.Builder
	var literalDollarAt map[int]struct{}
	var parts []wordPart
	// dropped is where the word's backslashes are that escape what needed no escape, for a hint.
	var dropped []int
	wordPresent := false
	wordStart := 0
	inSingle := false
	inDouble := false
	quoteOpened := 0
	escaped := false
	// inCondition is set between an unquoted `[[` and its `]]`. See the operator
	// check below for why the lexer has to know.
	inCondition := false
	// groupDepth is how many parentheses are open of an extended pattern group, or of a
	// regular expression after `=~`; see regexWordOpens.
	groupDepth := 0
	appendToken := func(token shellToken) error {
		if err := budget.consumeTokens(1); err != nil {
			return err
		}
		inCondition = conditionAfterToken(inCondition, token, tokens)
		tokens = append(tokens, token)
		starts = append(starts, wordStart)
		return nil
	}
	flush := func(end int) error {
		if !wordPresent {
			return nil
		}
		value := buffer.String()
		raw := line[wordStart:end]
		dropped = budget.hintDroppedEscapes(raw, wordStart, dropped)
		typed := &word{
			parts:       append([]wordPart(nil), parts...),
			quotedEmpty: value == "",
			expandTilde: wordExpandsTilde(raw),
		}
		if err := appendToken(shellToken{kind: tokenWord, value: value, literalDollarAt: literalDollarAt, parsed: typed, raw: raw}); err != nil {
			return err
		}
		buffer.Reset()
		parts = nil
		literalDollarAt = nil
		wordPresent = false
		return nil
	}
	for index := 0; index < len(line); index++ {
		char := line[index]
		if !wordPresent {
			wordStart = index
		}
		if escaped {
			if char == '$' {
				markLiteralDollar(&literalDollarAt, buffer.Len())
			}
			buffer.WriteByte(char)
			parts = append(parts, wordPart{kind: wordPartEscaped, text: line[index : index+1], quote: quoteFor(inSingle, inDouble)})
			dropped = budget.noteDroppedEscape(dropped, index-1, wordStart, char, inDouble || inCondition)
			wordPresent = true
			escaped = false
			continue
		}
		if char == '\\' && !inSingle && escapesInsideDoubleQuotes(line, index, inDouble) {
			wordPresent = true
			escaped = true
			continue
		}
		if char == '\'' && !inDouble || char == '"' && !inSingle {
			wordPresent = true
			parts, quoteOpened = quoteBoundary(parts, quoteOpened, buffer.Len(), char, inSingle || inDouble)
			inSingle = inSingle != (char == '\'')
			inDouble = inDouble != (char == '"')
			continue
		}
		// Before the command substitution branch, because `$((` starts with
		// `$(` and would otherwise be parsed as a subshell inside one. Bash mode's `$[...]` is
		// spelled so by now; see respellLegacyArithmetic.
		if expression, end, ok := arithmeticSpanAt(line, index, false); ok && !inSingle {
			buffer.WriteString(line[index : end+1])
			parts = append(parts, wordPart{kind: wordPartArithmetic, text: expression, quote: quoteFor(inSingle, inDouble)})
			wordPresent = true
			index = end
			continue
		}
		if char == '$' && index+1 < len(line) && line[index+1] == '(' && !inSingle {
			if end, ok := commandSubstitutionEnd(line, index+2); ok {
				buffer.WriteString(line[index : end+1])
				nested, err := parseNestedScript(line[index+2:end], line[:index+2], budget, depth)
				part := wordPart{kind: wordPartCommandSubstitution, text: line[index : end+1], quote: quoteFor(inSingle, inDouble)}
				if err != nil {
					return nil, nil, err
				}
				part.script = &nested
				parts = append(parts, part)
				wordPresent = true
				index = end
				continue
			}
		}
		if !inSingle && !inDouble {
			// `((expr))` at the start of a command becomes `let expr`, which is the
			// equivalence bash documents. Only at the start: `echo ((` is two
			// ordinary words, and a `(` after a word is not this. See
			// arithmetic_command.go.
			if char == '(' && !wordPresent && (len(tokens) == 0 || tokens[len(tokens)-1].kind != tokenWord) {
				if end := arithmeticCommandEnd(line, index); end > 0 {
					for _, token := range arithmeticCommandTokens(line, index, end) {
						if err := appendToken(token); err != nil {
							return nil, nil, err
						}
					}
					index = end
					continue
				}
			}
			// `<(command)` -- process substitution. Before the operator check below,
			// which would otherwise take the `<` for a redirect and leave `(command)`
			// as a subshell. `>(command)` is recognised too, so that it can be refused
			// by name. See process_substitution.go.
			substitution, end, err := processSubstitutionPart(line, index, budget, depth)
			if err != nil {
				return nil, nil, err
			}
			if end > 0 {
				buffer.WriteString(substitution.text)
				parts = append(parts, substitution)
				wordPresent = true
				index = end
				continue
			}
			// `@(a|b)` and its four siblings: the whole group is one word, and a `|`, a
			// blank or a parenthesis inside it is its own character, not a pipe, a
			// separator or a subshell. Eighth scan to need this -- without it the group
			// reached the case parser intact and then tokenized into three words,
			// reported as `case: invalid pattern`. See pattern_extended.go. The rest of
			// what is inside is lexed as any word is, as bash lexes it: the group went
			// in as its literal characters, so `?($ext|h)` held a `$`, and `@(a|'*')`
			// its quotes.
			if groupDepth > 0 || extendedGroupOpensAt(line, index) || regexWordOpens(char, inCondition, tokens) {
				groupDepth = extendedGroupDepth(groupDepth, char)
				if strings.IndexByte(extendedGroupLiterals, char) >= 0 {
					buffer.WriteByte(char)
					appendLineByte(&parts, line, index, quoteUnquoted)
					wordPresent = true
					continue
				}
			}
			// `$'...'` -- ANSI-C quoting. Before the array-assignment branch only
			// because both start from an unquoted position; they cannot overlap.
			// The decoded text goes in as a *single-quoted* part, because `$'a b'`
			// is one word in bash: quoting it here is what keeps field splitting
			// and pathname expansion off it. See ansi_quote.go.
			if char == '$' && index+1 < len(line) && line[index+1] == '\'' {
				if text, width, ok := decodeAnsiQuote(line[index:]); ok {
					buffer.WriteString(text)
					appendLiteralPart(&parts, text, quoteSingle)
					wordPresent = true
					index += width - 1
					continue
				}
			}
			// `$"..."` is bash's string for translating, which with no message catalog is the
			// double-quoted string itself, so the `$` goes, as bash drops it. It stayed: `$hello`.
			if char == '$' && strings.HasPrefix(line[index+1:], `"`) {
				continue
			}
			// `a=(one two three)` is an array assignment, not a subshell. The `(
			// belongs to the word only when it comes directly after `name=` or
			// `name+=`, which is the test bash applies too -- everywhere else a
			// parenthesis still starts a subshell. What is between them is checked
			// here and lexed into elements when it runs; see array_literal.go.
			if char == '(' && looksLikeArrayAssignment(buffer.String()) {
				end, err := arrayLiteralEnd(line, index, depth, budget.bash)
				if err != nil {
					return nil, nil, err
				}
				text := line[index : end+1]
				buffer.WriteString(text)
				appendLiteralPart(&parts, text, quoteUnquoted)
				wordPresent = true
				index = end
				continue
			}
			// A newline that reaches the lexer unquoted is a blank. The script was cut
			// into commands at its newlines before this, so one that is left is inside a
			// construct that spans lines, and in an array literal it separates elements:
			// it stayed in the element after it, so `a=(\n1\n2\n)` made "1" and "\n2".
			if char == ' ' || char == '\t' || char == '\n' {
				if err := flush(index); err != nil {
					return nil, nil, err
				}
				continue
			}
			// Inside `[[ ]]` none of these are the shell's operators. bash makes `[[` a
			// reserved word for exactly this reason: `&&`, `||`, `<` and `>` are
			// part of the conditional's own grammar there, so splitting the line
			// on them would tear the expression apart -- and `[[ a < b ]]`, which
			// is a lexical comparison, would create a file called `b`. Measured
			// before this: it did. They are words of their own; see lexedOperator.
			if kind, width := lexedOperator(line[index:], inCondition && line[wordStart:index] != "]]"); width > 0 {
				// `&>` takes no descriptor: the 2 of `echo hi 2&>log` is a word, bash's reading, and
				// was dropped.
				if kind == tokenRedirect && line[index] != '&' && (isDigits(line[wordStart:index]) || isDescriptorName(line[wordStart:index])) {
					buffer.WriteString(line[index : index+width])
					if err := appendToken(shellToken{kind: tokenRedirect, value: buffer.String()}); err != nil {
						return nil, nil, err
					}
					buffer.Reset()
					parts = nil
					literalDollarAt = nil
					wordPresent = false
					index += width - 1
					continue
				}
				if err := flush(index); err != nil {
					return nil, nil, err
				}
				wordStart = index
				if err := appendToken(operatorToken(kind, line[index:index+width])); err != nil {
					return nil, nil, err
				}
				index += width - 1
				continue
			}
		}
		if char == '$' && inSingle {
			markLiteralDollar(&literalDollarAt, buffer.Len())
		}
		// A `${` with no `}` after it used to fall through to the literal
		// branch, so `echo ${x` printed `${x` and exited 0 -- a typo the shell
		// carried out instead of reporting. dash calls it a syntax error and so
		// does this.
		if char == '$' && !inSingle && index+1 < len(line) && line[index+1] == '{' &&
			!strings.ContainsRune(line[index+1:], '}') {
			return nil, nil, errors.New("syntax error: missing '}'")
		}
		if char == '$' && !inSingle {
			end, err := quotedParameterEnd(line, index+1, inDouble)
			if err != nil {
				return nil, nil, err
			}
			if end > index+1 {
				text := line[index:end]
				buffer.WriteString(text)
				parts = append(parts, wordPart{kind: wordPartParameter, text: text, quote: quoteFor(inSingle, inDouble)})
				wordPresent = true
				index = end - 1
				continue
			}
		}
		buffer.WriteByte(char)
		// The one-byte slice, not string(char): converting a byte to a string
		// goes through rune, so every byte above 0x7F would come out as its own
		// two-byte UTF-8 sequence and a multi-byte character would be shredded.
		// Consecutive literal parts concatenate, so the sequence reassembles.
		appendLineByte(&parts, line, index, quoteFor(inSingle, inDouble))
		wordPresent = true
	}
	if escaped {
		return nil, nil, errors.New("trailing backslash")
	}
	if inSingle || inDouble {
		return nil, nil, errors.New("unterminated quote")
	}
	if err := flush(len(line)); err != nil {
		return nil, nil, err
	}
	tokens, starts = expandPipeStderr(tokens, starts)
	return tokens, starts, nil
}
