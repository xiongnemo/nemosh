package runtime

type Script struct {
	program []programNode
	// warnings are said on standard error before the script runs; see collectHeredocs.
	warnings []string
	// hints are said before a prompt's input runs; see escape_hint.go.
	hints []string
}

// Empty is whether the script holds no command: a blank line, or one only a comment.
func (s Script) Empty() bool { return len(s.program) == 0 }

type programNode interface{ programNode() }

type listNode struct{ value list }

func (listNode) programNode() {}

type backgroundNode struct{ value programNode }

func (backgroundNode) programNode() {}

type functionName struct{ value string }

func (n functionName) String() string { return n.value }

type functionDefinition struct {
	name functionName
	body commandNode
	// file is where the definition ran, for $BASH_SOURCE while the function does, and aliases
	// the aliases its line was read with, which its body is substituted from; see alias_view.go.
	file    string
	aliases map[string]string
	// traced is `declare -ft`: the function inherits the DEBUG and RETURN traps; see
	// declare_trace.go.
	traced bool
	// exported is `export -f`: the function is passed on in the environment; see
	// export_function.go.
	exported bool
	// refused is a name with an expansion or quoting in it, read in bash mode and held as
	// written: the definition is refused when it runs, as bash refuses it, saying the line it
	// ends on. See parser_bash.go.
	refused bool
	// line is where the definition is, and a refused one's end; see extdebug.go.
	line int
}

func (functionDefinition) programNode() {}

type ifNode struct {
	condition list
	thenBody  []programNode
	elseBody  []programNode
}

func (ifNode) programNode() {}

type loopKind uint8

const (
	loopFor loopKind = iota
	loopWhile
	loopUntil
	// loopArithmetic is `for ((init; condition; step))`, whose three parts are
	// arithmetic expressions rather than a name and a word list.
	loopArithmetic
	// loopSelect is `select name in words`: a for loop whose iteration reads a
	// choice from the terminal rather than stepping through the list.
	loopSelect
)

// arithmeticLoop is the three expressions of a C-style for. Any of them may be
// empty: `for ((;;))` is a loop forever, which is what an empty condition means.
type arithmeticLoop struct {
	initialize string
	condition  string
	step       string
}

type loopNode struct {
	kind      loopKind
	condition list
	name      string
	values    []word
	body      []programNode
	// arith is set only for loopArithmetic, where name and values are unused.
	arith arithmeticLoop
	// overArguments is `for name` with no `in`: the list is the positional
	// parameters, which POSIX 2.9.4.2 specifies.
	overArguments bool
	// refusedName is a for or select loop's variable as written, read in bash mode, when it is
	// no name: refused when the loop runs, as bash refuses it. See parser_bash.go.
	refusedName string
	// line is the header's source line, for what the header expands; see line_numbers.go.
	line int
}

func (loopNode) programNode() {}

type caseNode struct {
	word word
	arms []caseArmNode
	// line is the header's source line, for what the selector expands.
	line int
}

func (caseNode) programNode() {}

type caseArmNode struct {
	patterns []word
	body     []programNode
	// terminator decides what happens after the body runs: `;;` stops, `;;&` goes on
	// testing the patterns below, and `;&` runs the next arm's body without testing
	// it. Measured against bash; see execute_case.go.
	terminator string
}

type list struct {
	items []listItem
}

type listItem struct {
	value      andOr
	background bool
}

type andOr struct {
	pipelines []pipeline
	operators []tokenKind
}

type pipeline struct {
	commands []commandNode
	negated  bool
	// timed is bash's time keyword over the pipeline, "time" or "time -p"; see time_keyword.go.
	timed string
}

type commandNode interface{ commandNode() }

type simpleCommand struct {
	words     []word
	redirects []redirectOperation
	// line is the source line the command starts on, which is what $LINENO reports while
	// it runs; see line_numbers.go.
	line int
	// condition is a `[[ ]]` command's expression, read with the script; see
	// double_bracket_parse.go. Its words stay in words, as written, for what prints them.
	condition *conditionNode
}

func (simpleCommand) commandNode() {}

type braceGroup struct {
	body      Script
	redirects []redirectOperation
	// line is where the closer and its redirections are written, `done > f` or `} > f`, which bash
	// says such a redirection's failure on, and for a function's body where its definition begins;
	// 0 for none. See compoundRedirectLine.
	line int
	// implied is a group no one wrote: a compound with something before or after it, `if ...; fi | cat`,
	// is held as one. A job's text leaves its braces out; see job_text.go.
	implied bool
}

func (braceGroup) commandNode() {}

type subshellCommand struct {
	body      Script
	redirects []redirectOperation
	line      int
}

func (subshellCommand) commandNode() {}
