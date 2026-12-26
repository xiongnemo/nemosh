package applets

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// posixRegex is a compiled pattern, which finds the leftmost match and the longest of those, as
// POSIX has it. Go's RE2 does the matching, told to take the longest: it took the first
// alternative that matched, so `echo ab | sed -E 's/a|ab/X/'` left the b.
//
// RE2 has no back-references, and cannot say `\<` apart from `\>`, both being `\b` to it. A pattern
// with one, or with an edge of a word that is not plainly at the side of the word it is, is
// matched by an rxProgram instead; see posix_regex_match.go.
// perl is a -P pattern's, which matches where re is nil and in a line that is not ASCII; see
// perl_regex.go.
type posixRegex struct {
	re      *regexp.Regexp
	program *rxProgram
	perl    *perlRegex
	// word is the group -w's words are in; see rxOptions.
	word int
}

// rxOptions is what is asked of a pattern beside itself.
type rxOptions struct {
	fold bool
	// multiline has ^ and $ match at a line's ends inside the text, sed's M flag.
	multiline bool
	// start is a match at the start of the text only, expr's.
	start bool
	// line is a match of the whole text only, grep's -x, and word one with no word character on
	// either side, its -w, where the match holds those characters and group word the rest.
	line, word bool
}

// compilePosix compiles one pattern.
func compilePosix(pattern string, syntax rxSyntax, options rxOptions) (*posixRegex, error) {
	return compilePosixAll([]string{pattern}, syntax, options)
}

// compilePosixAll compiles patterns any of which may match, as grep's several -e do. Each keeps its
// own numbers for its groups.
func compilePosixAll(patterns []string, syntax rxSyntax, options rxOptions) (*posixRegex, error) {
	groups := 0
	if options.word {
		groups = 1
	}
	var trees []*rxNode
	for _, pattern := range patterns {
		tree, count, err := parsePosixRegex(pattern, syntax, groups)
		if err != nil {
			return nil, err
		}
		groups = count
		trees = append(trees, tree)
	}
	return compilePosixTrees(strings.Join(patterns, "|"), trees, groups, options)
}

// compilePosixTrees compiles the parsed patterns, named what for a refusal.
func compilePosixTrees(what string, trees []*rxNode, groups int, options rxOptions) (*posixRegex, error) {
	tree := &rxNode{kind: rxAlternate, subs: trees}
	compiled := &posixRegex{}
	edge := func(char byte) *rxNode { return &rxNode{kind: rxEdge, edge: char} }
	switch {
	case options.start:
		tree = &rxNode{kind: rxConcat, subs: []*rxNode{edge('`'), tree}}
	case options.line:
		tree = &rxNode{kind: rxConcat, subs: []*rxNode{edge('`'), tree, edge('\'')}}
	case options.word:
		beside := func(end byte) *rxNode {
			other := &rxSet{ranges: []rune{'0', '9', 'A', 'Z', '_', '_', 'a', 'z'}, negated: true}
			return &rxNode{kind: rxAlternate, subs: []*rxNode{edge(end), {kind: rxClass, set: other}}}
		}
		compiled.word = 1
		tree = &rxNode{kind: rxConcat, subs: []*rxNode{beside('`'), {kind: rxGroup, group: 1, subs: []*rxNode{tree}}, beside('\'')}}
	}
	if !tree.plain(false, false) {
		program, err := compileProgram(tree, groups, options)
		if err != nil {
			return nil, asBadRegex(what, err)
		}
		compiled.program = program
		return compiled, nil
	}
	var source strings.Builder
	if options.fold {
		source.WriteString("(?i)")
	}
	if options.multiline {
		source.WriteString("(?m)")
	}
	tree.write(&source)
	re, err := regexp.Compile(source.String())
	if err != nil {
		return nil, asBadRegex(what, err)
	}
	re.Longest()
	compiled.re = re
	return compiled, nil
}

// write is the tree in Go's syntax.
func (n *rxNode) write(out *strings.Builder) {
	switch n.kind {
	case rxLiteral:
		writeRune(out, n.char)
	case rxAny:
		// A newline too, which a pattern space of two lines has between them.
		out.WriteString("(?s:.)")
	case rxClass:
		out.WriteByte('[')
		if n.set.negated {
			out.WriteByte('^')
		}
		for index := 0; index < len(n.set.ranges); index += 2 {
			writeRune(out, n.set.ranges[index])
			out.WriteByte('-')
			writeRune(out, n.set.ranges[index+1])
		}
		out.WriteByte(']')
	case rxGroup:
		out.WriteByte('(')
		n.subs[0].write(out)
		out.WriteByte(')')
	case rxConcat:
		for _, sub := range n.subs {
			sub.write(out)
		}
	case rxAlternate:
		out.WriteString("(?:")
		for index, sub := range n.subs {
			if index > 0 {
				out.WriteByte('|')
			}
			sub.write(out)
		}
		out.WriteByte(')')
	case rxRepeat:
		out.WriteString("(?:")
		n.subs[0].write(out)
		out.WriteByte(')')
		switch {
		case n.min == 0 && n.max < 0:
			out.WriteByte('*')
		case n.min == 1 && n.max < 0:
			out.WriteByte('+')
		case n.max < 0:
			out.WriteString("{" + strconv.Itoa(n.min) + ",}")
		default:
			out.WriteString("{" + strconv.Itoa(n.min) + "," + strconv.Itoa(n.max) + "}")
		}
	case rxEdge:
		switch n.edge {
		case '^', '$':
			out.WriteByte(n.edge)
		case '`':
			out.WriteString(`\A`)
		case '\'':
			out.WriteString(`\z`)
		case 'B':
			out.WriteString(`\B`)
		default:
			out.WriteString(`\b`)
		}
	}
}

func writeRune(out *strings.Builder, char rune) {
	if char < utf8.RuneSelf && char >= '0' && (char <= '9' || char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z') {
		out.WriteRune(char)
		return
	}
	out.WriteString(`\x{` + strconv.FormatInt(int64(char), 16) + `}`)
}

func (p *posixRegex) MatchString(text string) bool {
	if engine := p.engine(text); engine != nil {
		return engine.find(text, 0) != nil
	}
	return p.re.MatchString(text)
}

func (p *posixRegex) Match(text []byte) bool {
	if p.program == nil && p.perl == nil || p.program == nil && p.re != nil && isASCII(text) {
		return p.re.Match(text)
	}
	return p.MatchString(string(text))
}

func (p *posixRegex) FindStringSubmatchIndex(text string) []int {
	if engine := p.engine(text); engine != nil {
		return engine.find(text, 0)
	}
	return p.re.FindStringSubmatchIndex(text)
}

func (p *posixRegex) FindStringIndex(text string) []int {
	if engine := p.engine(text); engine != nil {
		if found := engine.find(text, 0); found != nil {
			return found[:2]
		}
		return nil
	}
	return p.re.FindStringIndex(text)
}

func (p *posixRegex) FindAllStringSubmatchIndex(text string, count int) [][]int {
	if engine := p.engine(text); engine != nil {
		return engine.findAll(text, count)
	}
	return p.re.FindAllStringSubmatchIndex(text, count)
}

func (p *posixRegex) FindAllStringIndex(text string, count int) [][]int {
	engine := p.engine(text)
	if engine == nil {
		return p.re.FindAllStringIndex(text, count)
	}
	found := engine.findAll(text, count)
	for index := range found {
		found[index] = found[index][:2]
	}
	return found
}

// FindStringSubmatch is the text of the match and of each group, "" for one that took no part.
func (p *posixRegex) FindStringSubmatch(text string) []string {
	found := p.FindStringSubmatchIndex(text)
	if found == nil {
		return nil
	}
	groups := make([]string, len(found)/2)
	for index := range groups {
		if found[2*index] >= 0 {
			groups[index] = text[found[2*index]:found[2*index+1]]
		}
	}
	return groups
}

// split is text cut at every match, as Regexp.Split cuts it: awk's split and its FS.
func (p *posixRegex) split(text string) []string {
	if p.program == nil {
		return p.re.Split(text, -1)
	}
	if text == "" {
		return []string{""}
	}
	var pieces []string
	from, to := 0, 0
	for _, match := range p.FindAllStringIndex(text, -1) {
		to = match[0]
		if match[1] != 0 {
			pieces = append(pieces, text[from:to])
		}
		from = match[1]
	}
	if to != len(text) {
		pieces = append(pieces, text[from:])
	}
	return pieces
}

// CompileExtendedRegex is an extended expression for the shell's [[ =~ ]].
func CompileExtendedRegex(pattern string, fold bool) (interface{ FindStringSubmatch(string) []string }, error) {
	return compilePosix(pattern, rxSyntax{extended: true, braces: true}, rxOptions{fold: fold})
}
