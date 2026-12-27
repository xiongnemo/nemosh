package runtime

import (
	"slices"
	"strings"
)

// evaluateArithmetic is the `$(( ))` expansion of POSIX 2.6.4: signed integer
// arithmetic over the C operator set, with a bare name standing for the value
// of that shell variable and an unset or non-numeric one standing for zero.
// Assignment writes back to the shell variable, so `$((i += 1))` both yields
// the new value and stores it.
//
// An empty expression is zero, in both references: `$(( ))`, and `$(( $unset ))`
// once the unset name has expanded to nothing. It was a syntax error here, so the
// second form -- an arithmetic on an optional setting -- failed only when the
// setting was absent. `let ""` is status 1 as a result, as both give it.
func (r *Runtime) evaluateArithmetic(expression string) (int64, error) {
	return r.evaluateArithmeticAt(expression, 0, 0)
}

// evaluateArithmeticAt evaluates at a nesting depth: 0 for an expression as written, more
// for a variable's value evaluated in turn; nesting counts a subscript's evaluation too. See
// arithmetic_names.go.
func (r *Runtime) evaluateArithmeticAt(expression string, depth, nesting int) (int64, error) {
	if strings.TrimSpace(expression) == "" {
		return 0, nil
	}
	parser := &arithmeticParser{tokens: arithmeticTokensOf(expression), runtime: *r, depth: depth, nesting: nesting}
	value, err := parser.comma()
	if err == nil && parser.index < len(parser.tokens) {
		err = parser.leftover()
	}
	if err != nil {
		return 0, r.locateFault(err, expression, parser.tokens)
	}
	return value, nil
}

// assignment is the lowest-precedence level and the only one that writes:
// `x = expr` and the compound forms POSIX 2.6.4 lists. Right-associative, so
// `a = b = 1` sets both.
// comma evaluates each expression and answers with the last, which is what
// `$((1,2))` is 2 for. The lowest precedence there is, so it sits outside
// assignment: `$((a=1, b=2))` sets both and answers 2.
func (p *arithmeticParser) comma() (int64, error) {
	value, err := p.assignment()
	if err != nil {
		return 0, err
	}
	for p.peek() == "," {
		p.index++
		if value, err = p.assignment(); err != nil {
			return 0, err
		}
	}
	return value, nil
}

func (p *arithmeticParser) assignment() (int64, error) {
	name, operator, ok := p.assignmentTarget()
	if !ok {
		return p.ternary()
	}
	// A compound operator reads its target before the right side is evaluated and writes back
	// the element it read, as bash's does: `((a[i++] += i))` adds the new i to a[0]. The right
	// side came first and the write evaluated the subscript again, so the sum went to a[1].
	// `=` evaluates the subscript at the write, after the right side, as there.
	var current int64
	if operator != "=" {
		var err error
		if name, err = p.once(name); err != nil {
			return 0, err
		}
		if current, err = p.lookup(name); err != nil {
			return 0, err
		}
	}
	value, err := p.assignment()
	if err != nil {
		return 0, err
	}
	if operator != "=" {
		p.operand = p.lastRead()
		if value, err = p.apply(current, strings.TrimSuffix(operator, "="), value); err != nil {
			return 0, err
		}
	}
	if err := p.store(name, value); err != nil {
		return 0, err
	}
	return value, nil
}

// assignmentTarget consumes `name OP` when that is what comes next, and leaves
// the parser untouched when it is not -- `x == 1` is a comparison, and only the
// two-token lookahead can tell it from `x = 1`.
func (p *arithmeticParser) assignmentTarget() (string, string, bool) {
	if p.index+1 >= len(p.tokens) || !isArithmeticName(p.tokens[p.index]) {
		return "", "", false
	}
	operator := p.tokens[p.index+1]
	if !slices.Contains(arithmeticAssignmentOperators, operator) {
		return "", "", false
	}
	name := p.tokens[p.index]
	p.index += 2
	return name, operator, true
}

var arithmeticAssignmentOperators = []string{
	"=", "+=", "-=", "*=", "/=", "%=", "<<=", ">>=", "&=", "^=", "|=",
}

type arithmeticParser struct {
	tokens  []string
	index   int
	runtime Runtime
	// depth is how many variable values deep this evaluation is, and nesting how many values
	// and subscripts; see lookup.
	depth, nesting int
	// skipping is set while an arm of `?:` that the condition did not pick is read: its
	// shape is checked, and nothing in it is stored, looked up or refused. See branch.
	skipping int
	// operand is the token a division's right side begins at, which bash's error names.
	operand int
}

// The binary operators in order of increasing precedence, which is the order C
// gives them and the order POSIX adopts.
var arithmeticPrecedence = [][]string{
	{"||"},
	{"&&"},
	{"|"},
	{"^"},
	{"&"},
	{"==", "!="},
	{"<=", ">=", "<", ">"},
	{"<<", ">>"},
	{"+", "-"},
	{"*", "/", "%"},
}

func (p *arithmeticParser) ternary() (int64, error) {
	condition, err := p.binary(0)
	if err != nil || p.peek() != "?" {
		return condition, err
	}
	p.index++
	// The middle arm is a whole expression, as C has it, so `1 ? a=1 : 42` assigns; the
	// last is a conditional again. It read a conditional for both and stopped at the `=`.
	whenTrue, err := p.branch(condition != 0, p.comma)
	if err != nil {
		return 0, err
	}
	if p.peek() != ":" {
		return 0, p.fault("arithmetic syntax error: expected :", "`:' expected for conditional expression", p.lastRead())
	}
	p.index++
	whenFalse, err := p.branch(condition == 0, p.ternary)
	if err != nil {
		return 0, err
	}
	if condition != 0 {
		return whenTrue, nil
	}
	return whenFalse, nil
}

// branch reads one arm of `?:`, evaluating it only when the condition picked it. The other is
// read for its shape alone: `1 ? 2 : 1/0` is 2 and `0 ? (y=1) : 2` leaves y as it was, in both
// references, where both arms were evaluated and the first refused the division. A syntax
// error in either arm is still one.
func (p *arithmeticParser) branch(taken bool, parse func() (int64, error)) (int64, error) {
	if !taken {
		p.skipping++
		defer func() { p.skipping-- }()
	}
	return parse()
}

func (p *arithmeticParser) binary(level int) (int64, error) {
	if level >= len(arithmeticPrecedence) {
		return p.power()
	}
	left, err := p.binary(level + 1)
	if err != nil {
		return 0, err
	}
	for {
		operator := p.peek()
		// A character no operator is refuses the expression where it stands, before an
		// assignment it follows is made, as both references read it: `(( a = 3 + 4 # x ))`
		// leaves a alone. It ended the operand, a was 7, and the # was refused after.
		if strayArithmeticToken(operator) {
			return 0, p.strayFault(operator)
		}
		if !slices.Contains(arithmeticPrecedence[level], operator) {
			return left, nil
		}
		p.index++
		operand := p.index
		// && and || stop early, which matters because the right side may
		// divide by zero. The right side is read for its shape and not evaluated, as the
		// untaken arm of ?: is, so `0 && (x = 44)` leaves x alone as C has it and bash does;
		// it was assigned. The answer is 0 or 1 all the same: `2 || 3` is 1 in both
		// references, and it was the 2.
		if operator == "&&" && left == 0 || operator == "||" && left != 0 {
			if _, err := p.branch(false, func() (int64, error) { return p.binary(level + 1) }); err != nil {
				return 0, err
			}
			left = boolValue(operator == "||")
			continue
		}
		right, err := p.binary(level + 1)
		if err != nil {
			return 0, err
		}
		p.operand = operand
		if left, err = p.apply(left, operator, right); err != nil {
			return 0, err
		}
	}
}

func (p *arithmeticParser) unary() (int64, error) {
	// `++i` and `--i`: the value after the change. Before the sign operators,
	// because `++` used to lex as two `+` and be read as unary plus applied twice
	// -- which returned the variable unchanged and reported nothing. `$((++i))`
	// gave 0 for an i of 0, silently.
	if operator := p.peek(); operator == "++" || operator == "--" {
		p.index++
		return p.step(operator, false)
	}
	switch operator := p.peek(); operator {
	case "-", "+", "!", "~":
		p.index++
		value, err := p.unary()
		if err != nil {
			return 0, err
		}
		switch operator {
		case "-":
			return -value, nil
		case "!":
			return boolValue(value == 0), nil
		case "~":
			return ^value, nil
		}
		return value, nil
	}
	return p.primary()
}

func (p *arithmeticParser) primary() (int64, error) {
	token := p.peek()
	if token == "" {
		return 0, p.fault("arithmetic syntax error: expression ended early", "arithmetic syntax error: operand expected", len(p.tokens)-1)
	}
	p.index++
	// A whole expression inside parentheses, assignments and commas included: `(x = 22)` and
	// `(1, 2)` are what both references take. It read a conditional and stopped at the `=`.
	if token == "(" {
		value, err := p.comma()
		if err != nil {
			return 0, err
		}
		if p.peek() != ")" {
			return 0, p.fault("arithmetic syntax error: expected )", "missing `)'", p.lastRead())
		}
		p.index++
		return value, nil
	}
	if value, ok := parseArithmeticInteger(token); ok {
		return value, nil
	}
	// `base#digits`, bash's explicit radix form. See parseArithmeticBase.
	if value, ok := parseArithmeticBase(token); ok {
		return value, nil
	}
	if !isArithmeticName(token) {
		return 0, p.operandFault(token)
	}
	token, err := p.once(token)
	if err != nil {
		return 0, err
	}
	value, err := p.lookup(token)
	if err != nil {
		return 0, err
	}
	// `i++` and `i--`: the value before the change. This is what `for ((i=0;
	// i<n; i++))` is written with, and the difference from the prefix form is the
	// value the expression has, not what the variable ends up holding.
	if operator := p.peek(); operator == "++" || operator == "--" {
		p.index++
		if err := p.store(token, stepped(value, operator)); err != nil {
			return 0, err
		}
		return value, nil
	}
	return value, nil
}
