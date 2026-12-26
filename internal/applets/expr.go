package applets

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// expr evaluates one expression and prints the result.
//
// POSIX's grammar, lowest precedence first, which is the whole substance of the
// utility -- an implementation that evaluates left to right gets `2 + 3 * 4`
// wrong and nothing else about it looks broken:
//
//	|            or
//	&            and
//	= > >= < <= !=   comparison
//	+ -
//	* / %
//	:            regular expression match
//
// Measured against GNU, which is where the exit status surprises people:
//
//	$ expr 2 + 3 \* 4     14
//	$ expr \( 2 + 3 \) \* 4   20
//	$ expr 0              0, and the status is 1
//
// The status is 0 when the result is neither empty nor zero, 1 when it is, and 2
// for a bad expression. So `expr` cannot be used with `set -e` to test a sum that
// might legitimately be zero, and that is not a bug here.
func newExprApplet() Applet {
	return simpleApplet{name: "expr", runContext: func(_ context.Context, args []string, _ io.Reader, stdout, _ io.Writer) error {
		// busybox's words for no expression and for a word in a sum, "too few arguments" and
		// "non-numeric argument"; they were GNU's, "missing operand" and "non-integer argument".
		if len(args) == 0 {
			return ExitStatusMessage(2, fmt.Errorf("too few arguments"))
		}
		parser := &exprParser{tokens: args}
		value, err := parser.parseOr()
		if err != nil {
			return ExitStatusMessage(2, err)
		}
		if !parser.done() {
			return ExitStatusMessage(2, fmt.Errorf("syntax error: unexpected %s", parser.peek()))
		}
		fmt.Fprintln(stdout, value)
		if value == "" || value == "0" {
			return ExitStatus(1)
		}
		return nil
	}}
}

type exprParser struct {
	tokens []string
	at     int
}

func (p *exprParser) done() bool { return p.at >= len(p.tokens) }

func (p *exprParser) peek() string {
	if p.done() {
		return ""
	}
	return p.tokens[p.at]
}

func (p *exprParser) take() string {
	token := p.peek()
	p.at++
	return token
}

// Each level parses the one below it and then loops on its own operators, which
// is what makes precedence come out right without a table.
func (p *exprParser) parseOr() (string, error) {
	left, err := p.parseAnd()
	if err != nil {
		return "", err
	}
	for p.peek() == "|" {
		p.take()
		right, err := p.parseAnd()
		if err != nil {
			return "", err
		}
		// POSIX: the first operand if it is neither null nor zero, else the
		// second. Not a boolean -- `expr "" \| abc` is `abc`.
		if isTruthy(left) {
			continue
		}
		// The second operand, and `0` where that is null. Measured: GNU prints 0
		// for `expr "" \| ""` rather than an empty line, so a null result of a
		// logical operator is spelled as the number.
		left = right
		if left == "" {
			left = "0"
		}
	}
	return left, nil
}

func (p *exprParser) parseAnd() (string, error) {
	left, err := p.parseComparison()
	if err != nil {
		return "", err
	}
	for p.peek() == "&" {
		p.take()
		right, err := p.parseComparison()
		if err != nil {
			return "", err
		}
		if isTruthy(left) && isTruthy(right) {
			continue
		}
		left = "0"
	}
	return left, nil
}

func comparisons(key string) bool {
	switch key {
	case "=", "!=", "<", "<=", ">", ">=":
		return true
	}
	return false
}

func (p *exprParser) parseComparison() (string, error) {
	left, err := p.parseAdditive()
	if err != nil {
		return "", err
	}
	for comparisons(p.peek()) {
		operator := p.take()
		right, err := p.parseAdditive()
		if err != nil {
			return "", err
		}
		left = compareExprValues(operator, left, right)
	}
	return left, nil
}

func (p *exprParser) parseAdditive() (string, error) {
	left, err := p.parseMultiplicative()
	if err != nil {
		return "", err
	}
	for p.peek() == "+" || p.peek() == "-" {
		operator := p.take()
		right, err := p.parseMultiplicative()
		if err != nil {
			return "", err
		}
		if left, err = arithmetic(operator, left, right); err != nil {
			return "", err
		}
	}
	return left, nil
}

func (p *exprParser) parseMultiplicative() (string, error) {
	left, err := p.parseMatch()
	if err != nil {
		return "", err
	}
	for p.peek() == "*" || p.peek() == "/" || p.peek() == "%" {
		operator := p.take()
		right, err := p.parseMatch()
		if err != nil {
			return "", err
		}
		if left, err = arithmetic(operator, left, right); err != nil {
			return "", err
		}
	}
	return left, nil
}

// parseMatch is `:`, the anchored regular expression match, and the highest
// precedence binary operator.
func (p *exprParser) parseMatch() (string, error) {
	left, err := p.parsePrimary()
	if err != nil {
		return "", err
	}
	for p.peek() == ":" {
		p.take()
		pattern, err := p.parsePrimary()
		if err != nil {
			return "", err
		}
		if left, err = matchExpr(left, pattern); err != nil {
			return "", err
		}
	}
	return left, nil
}

// parsePrimary is a parenthesised expression, one of the named functions, or a
// value.
func (p *exprParser) parsePrimary() (string, error) {
	// done() rather than an empty token, because an empty *argument* is a legal
	// operand: `expr "" \| abc` is `abc`, and conflating the two made that a
	// syntax error.
	if p.done() {
		return "", fmt.Errorf("syntax error: expression ended early")
	}
	switch token := p.peek(); token {
	case "(":
		p.take()
		inner, err := p.parseOr()
		if err != nil {
			return "", err
		}
		if p.take() != ")" {
			return "", fmt.Errorf("syntax error: missing )")
		}
		return inner, nil
	case "length", "substr", "index", "match":
		return p.parseFunction(token)
	case "quote":
		// busybox's: the word after it is a value, whatever it is to expr.
		p.take()
		if p.done() {
			return "", fmt.Errorf("syntax error: expression ended early")
		}
	case "+":
		// GNU's spelling of it. Before an operator it is a value itself, as busybox reads it.
		if p.take(); p.done() || exprOperator(p.peek()) {
			return token, nil
		}
	}
	return p.take(), nil
}

// exprOperator is whether a word stands between two values.
func exprOperator(word string) bool {
	switch word {
	case "|", "&", ":", "+", "-", "*", "/", "%":
		return true
	}
	return comparisons(word)
}

// parseFunction covers GNU's named forms, which are not POSIX but are what people
// have in scripts: `length STRING`, `substr STRING POS LEN`, `index STRING CHARS`
// and `match STRING BRE`.
func (p *exprParser) parseFunction(name string) (string, error) {
	p.take()
	switch name {
	case "length":
		value, err := p.parsePrimary()
		if err != nil {
			return "", err
		}
		return strconv.Itoa(len([]rune(value))), nil
	case "match":
		value, err := p.parsePrimary()
		if err != nil {
			return "", err
		}
		pattern, err := p.parsePrimary()
		if err != nil {
			return "", err
		}
		return matchExpr(value, pattern)
	case "index":
		value, err := p.parsePrimary()
		if err != nil {
			return "", err
		}
		chars, err := p.parsePrimary()
		if err != nil {
			return "", err
		}
		at := strings.IndexAny(value, chars)
		if at < 0 {
			return "0", nil
		}
		// In characters, as length and substr count.
		return strconv.Itoa(utf8.RuneCountInString(value[:at]) + 1), nil
	}
	// substr: one-based, and out-of-range yields the empty string rather than an
	// error, which is what GNU does and what a script slicing a short value needs.
	value, err := p.parsePrimary()
	if err != nil {
		return "", err
	}
	position, err := p.parsePrimary()
	if err != nil {
		return "", err
	}
	length, err := p.parsePrimary()
	if err != nil {
		return "", err
	}
	start, startOk := exprNumber(position)
	count, countOk := exprNumber(length)
	// A start past the value's bytes is past its characters too, so what is left is a position
	// and a length an int holds, as it is not on windows/386 for every number busybox's 64-bit
	// arithmetic reads: `expr substr abcdef 4294967298 1` was b there.
	if !startOk || !countOk || start < 1 || count < 1 || start > int64(len(value)) {
		return "", nil
	}
	// Characters for UTF-8, bytes otherwise; see text_encoding.go.
	return substringText(value, int(start-1), int(min(count, int64(len(value))))), nil
}
