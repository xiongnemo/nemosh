package markdown

import "strings"

// The blocks a line can open, tried in this order, each answering 0 for not here, 1 for a
// container whose children the rest of the line may start, and 2 for a leaf, which takes the
// rest of the line. The order is the spec's precedence: a setext underline before a thematic
// break, a thematic break before a footnote definition and that before a list item, as
// cmark-gfm has it, and GitHub's table last, as cmark-gfm tries its extensions after every
// block of its own.
var blockStarts = [...]func(*blockParser, *Node) int{
	startBlockQuote, startATXHeading, startFence, startHTMLBlock, startSetextHeading,
	startThematicBreak, startFootnoteDefinition, startListItem, startIndentedCode, startTable,
}

// startFootnoteDefinition is [^label]: with no space, tab or ] in the label, and the spaces and
// tabs after it, cmark-gfm's footnote_definition. It is a container, as an item is: what is
// after it on the line, and each line after indented four columns, is the footnote's.
func startFootnoteDefinition(p *blockParser, _ *Node) int {
	rest := p.line[p.nextNonspace:]
	if p.indented || !p.gfm || !strings.HasPrefix(rest, "[^") {
		return 0
	}
	end := 2
	for end < len(rest) && strings.IndexByte("] \t\r\n", rest[end]) < 0 {
		end++
	}
	if end == 2 || !strings.HasPrefix(rest[end:], "]:") {
		return 0
	}
	matched := end + 2
	for matched < len(rest) && (rest[matched] == ' ' || rest[matched] == '\t') {
		matched++
	}
	p.closeUnmatchedBlocks()
	p.advanceNextNonspace()
	p.advanceOffset(matched, false)
	definition := p.addChild(FootnoteDefinition, p.offset)
	definition.Label = rest[2:end]
	return 1
}

func startBlockQuote(p *blockParser, _ *Node) int {
	if p.indented || p.line[p.nextNonspace] != '>' {
		return 0
	}
	p.advanceNextNonspace()
	p.advanceOffset(1, false)
	if isSpaceOrTab(p.line, p.offset) {
		p.advanceOffset(1, true)
	}
	p.closeUnmatchedBlocks()
	p.addChild(BlockQuote, p.nextNonspace)
	return 1
}

func startATXHeading(p *blockParser, _ *Node) int {
	rest := p.line[p.nextNonspace:]
	level := 0
	for level < len(rest) && rest[level] == '#' {
		level++
	}
	if p.indented || level == 0 || level > 6 || level < len(rest) && rest[level] != ' ' && rest[level] != '\t' {
		return 0
	}
	p.advanceNextNonspace()
	p.advanceOffset(level, false)
	p.closeUnmatchedBlocks()
	heading := p.addChild(Heading, p.nextNonspace)
	heading.Level = level
	heading.content = []byte(trimClosingHashes(p.line[p.offset:]))
	p.advanceOffset(len(p.line)-p.offset, false)
	return 2
}

// trimClosingHashes is a heading's text without the run of # that may close it, which counts
// only after a space or tab, or as the whole of the text.
func trimClosingHashes(text string) string {
	trimmed := strings.TrimRight(text, " \t")
	body := strings.TrimRight(trimmed, "#")
	switch {
	case len(body) == len(trimmed):
		return text
	case strings.Trim(body, " \t") == "":
		return ""
	case body[len(body)-1] == ' ' || body[len(body)-1] == '\t':
		return body
	}
	return text
}

func startFence(p *blockParser, _ *Node) int {
	rest := p.line[p.nextNonspace:]
	if p.indented || rest[0] != '`' && rest[0] != '~' {
		return 0
	}
	length := 0
	for length < len(rest) && rest[length] == rest[0] {
		length++
	}
	if length < 3 || rest[0] == '`' && strings.IndexByte(rest[length:], '`') >= 0 {
		return 0
	}
	p.closeUnmatchedBlocks()
	block := p.addChild(CodeBlock, p.nextNonspace)
	block.Fenced, block.fenceLength, block.fenceChar, block.fenceAt = true, length, rest[0], p.indent
	p.advanceNextNonspace()
	p.advanceOffset(length, false)
	return 2
}

func startHTMLBlock(p *blockParser, container *Node) int {
	if p.indented || p.line[p.nextNonspace] != '<' {
		return 0
	}
	lazy := !p.allClosed && !p.blank && p.tip.Kind == Paragraph
	kind := htmlBlockStart(p.line[p.nextNonspace:])
	if kind == 0 || kind == 7 && (container.Kind == Paragraph || lazy) {
		return 0
	}
	p.closeUnmatchedBlocks()
	// The spaces before it are the block's own, so the offset stays where it is.
	block := p.addChild(HTMLBlock, p.offset)
	block.htmlType = kind
	return 2
}

func startSetextHeading(p *blockParser, container *Node) int {
	if p.indented || container.Kind != Paragraph {
		return 0
	}
	rest := strings.TrimRight(p.line[p.nextNonspace:], " \t")
	if rest == "" || strings.Trim(rest, "=") != "" && strings.Trim(rest, "-") != "" {
		return 0
	}
	p.closeUnmatchedBlocks()
	content := string(container.content)
	for strings.HasPrefix(content, "[") {
		length := parseReference(content, p.refs)
		if length == 0 {
			break
		}
		content = content[length:]
	}
	container.content = []byte(content)
	if content == "" {
		return 0
	}
	heading := &Node{Kind: Heading, open: true, startLine: container.startLine, content: container.content, Level: 2}
	if rest[0] == '=' {
		heading.Level = 1
	}
	container.insertAfter(heading)
	container.unlink()
	p.tip = heading
	p.advanceOffset(len(p.line)-p.offset, false)
	return 2
}

func startThematicBreak(p *blockParser, _ *Node) int {
	if p.indented || !isThematicBreak(p.line[p.nextNonspace:]) {
		return 0
	}
	p.closeUnmatchedBlocks()
	p.addChild(ThematicBreak, p.nextNonspace)
	p.advanceOffset(len(p.line)-p.offset, false)
	return 2
}

// isThematicBreak is three or more of one of * - _, with spaces and tabs between and nothing
// else.
func isThematicBreak(line string) bool {
	marks := 0
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == line[0] && (line[0] == '*' || line[0] == '-' || line[0] == '_'):
			marks++
		case line[i] != ' ' && line[i] != '\t':
			return false
		}
	}
	return marks >= 3
}

func startIndentedCode(p *blockParser, _ *Node) int {
	if !p.indented || p.tip.Kind == Paragraph || p.blank {
		return 0
	}
	p.advanceOffset(codeIndent, true)
	p.closeUnmatchedBlocks()
	p.addChild(CodeBlock, p.offset)
	return 2
}
