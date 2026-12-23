package markdown

import "strings"

// The block pass: commonmark.js's blocks.js, line by line. Each line first continues the open
// blocks it can, from the document down; then starts what new blocks it opens; then its text
// goes to the block left open at the bottom, a paragraph's lazily if the line continued too
// little to say otherwise.

const codeIndent = 4

type blockParser struct {
	doc, tip, oldtip     *Node
	line                 string
	lineNumber           int
	offset, column       int
	nextNonspace         int
	nextNonspaceColumn   int
	indent               int
	indented, blank      bool
	partiallyConsumedTab bool
	allClosed            bool
	lastMatched          *Node
	refs                 map[string]reference
	// gfm is GitHub's extensions: tables, task lists, strikethrough and extended autolinks.
	gfm bool
}

// Parse is the tree of source, read as GitHub reads it.
func Parse(source string) *Node { return parse(source, true) }

// parse is the tree of source, as GitHub reads it with gfm and as CommonMark does without:
// the spec's own examples are measured without the extensions, as cmark-gfm measures them,
// since an extension is what makes `https://example.com` a link where CommonMark says it is
// text.
func parse(source string, gfm bool) *Node {
	p := &blockParser{refs: map[string]reference{}, gfm: gfm}
	p.doc = &Node{Kind: Document, open: true, startLine: 1}
	p.tip, p.oldtip, p.lastMatched = p.doc, p.doc, p.doc
	lines := splitLines(source)
	for _, line := range lines {
		p.incorporateLine(line)
	}
	for p.tip != nil {
		p.finalize(p.tip, len(lines))
	}
	p.processInlines()
	return p.doc
}

// splitLines is source's lines, a \r\n, \n or \r ending each, the last line's ending optional.
func splitLines(source string) []string {
	var lines []string
	for len(source) > 0 {
		end := strings.IndexAny(source, "\r\n")
		if end < 0 {
			lines = append(lines, source)
			break
		}
		lines = append(lines, source[:end])
		if source[end] == '\r' && end+1 < len(source) && source[end+1] == '\n' {
			end++
		}
		source = source[end+1:]
	}
	return lines
}

func (p *blockParser) incorporateLine(line string) {
	container := p.doc
	p.oldtip = p.tip
	p.offset, p.column = 0, 0
	p.blank, p.partiallyConsumedTab = false, false
	p.lineNumber++
	p.line = strings.ReplaceAll(line, "\x00", "\uFFFD")

	allMatched := true
	for container.LastChild != nil && container.LastChild.open {
		container = container.LastChild
		p.findNextNonspace()
		switch p.continueBlock(container) {
		case 1:
			allMatched = false
		case 2:
			return
		}
		if !allMatched {
			container = container.Parent
			break
		}
	}
	p.allClosed = container == p.oldtip
	p.lastMatched = container

	matchedLeaf := container.Kind != Paragraph && container.Kind != Table && acceptsLines(container.Kind)
	for !matchedLeaf {
		p.findNextNonspace()
		if !p.indented && !maybeSpecial(p.line, p.nextNonspace) {
			p.advanceNextNonspace()
			break
		}
		started := 0
		for _, start := range blockStarts {
			if started = start(p, container); started != 0 {
				break
			}
		}
		if started == 0 {
			p.advanceNextNonspace()
			break
		}
		container = p.tip
		matchedLeaf = started == 2
	}

	if !p.allClosed && !p.blank && p.tip.Kind == Paragraph {
		p.addLine()
		return
	}
	p.closeUnmatchedBlocks()
	switch {
	case container.Kind == Table:
		if !p.blank {
			addTableRow(container, p.line[p.offset:])
		}
	case acceptsLines(container.Kind):
		p.addLine()
		if container.Kind == HTMLBlock && container.htmlType >= 1 && container.htmlType <= 5 &&
			htmlBlockEnds(container.htmlType, p.line[p.offset:]) {
			p.finalize(container, p.lineNumber)
		}
	case p.offset < len(p.line) && !p.blank:
		p.addChild(Paragraph, p.offset)
		p.advanceNextNonspace()
		p.addLine()
	}
}

// maybeSpecial is a line whose first character could start a block, so that the starts need
// trying.
func maybeSpecial(line string, at int) bool {
	return at < len(line) && strings.IndexByte("#`~*+_=<>0123456789-|:[", line[at]) >= 0
}

func (p *blockParser) findNextNonspace() {
	i, columns := p.offset, p.column
	for i < len(p.line) {
		if p.line[i] == ' ' {
			i++
			columns++
		} else if p.line[i] == '\t' {
			i++
			columns += 4 - columns%4
		} else {
			break
		}
	}
	p.blank = i == len(p.line)
	p.nextNonspace, p.nextNonspaceColumn = i, columns
	p.indent = columns - p.column
	p.indented = p.indent >= codeIndent
}

func (p *blockParser) advanceNextNonspace() {
	p.offset, p.column = p.nextNonspace, p.nextNonspaceColumn
	p.partiallyConsumedTab = false
}

// advanceOffset moves count characters on, or count columns when columns is set, a tab
// counting as the columns to its stop and partly consumed if count ends inside it.
func (p *blockParser) advanceOffset(count int, columns bool) {
	for count > 0 && p.offset < len(p.line) {
		if p.line[p.offset] != '\t' {
			p.partiallyConsumedTab = false
			p.offset++
			p.column++
			count--
			continue
		}
		toTab := 4 - p.column%4
		if !columns {
			p.partiallyConsumedTab = false
			p.column += toTab
			p.offset++
			count--
			continue
		}
		p.partiallyConsumedTab = toTab > count
		advance := min(toTab, count)
		p.column += advance
		if !p.partiallyConsumedTab {
			p.offset++
		}
		count -= advance
	}
}

func (p *blockParser) addLine() {
	if p.partiallyConsumedTab {
		p.offset++
		p.tip.content = append(p.tip.content, strings.Repeat(" ", 4-p.column%4)...)
	}
	p.tip.content = append(p.tip.content, p.line[p.offset:]...)
	p.tip.content = append(p.tip.content, '\n')
}

// addChild opens a block of kind as the tip's child, closing every tip that cannot hold one.
func (p *blockParser) addChild(kind Kind, offset int) *Node {
	for !canContain(p.tip.Kind, kind) {
		p.finalize(p.tip, p.lineNumber-1)
	}
	block := &Node{Kind: kind, open: true, startLine: p.lineNumber}
	p.tip.appendChild(block)
	p.tip = block
	return block
}

func (p *blockParser) closeUnmatchedBlocks() {
	if p.allClosed {
		return
	}
	for p.oldtip != p.lastMatched {
		parent := p.oldtip.Parent
		p.finalize(p.oldtip, p.lineNumber-1)
		p.oldtip = parent
	}
	p.allClosed = true
}

func (p *blockParser) finalize(block *Node, line int) {
	above := block.Parent
	block.open = false
	block.endLine = line
	p.finalizeBlock(block)
	p.tip = above
}

// processInlines parses the text of every paragraph, heading and table cell.
func (p *blockParser) processInlines() {
	if p.gfm {
		markTasks(p.doc)
	}
	inlines := &inlineParser{refs: p.refs, gfm: p.gfm}
	var visit func(*Node)
	visit = func(n *Node) {
		for child := n.FirstChild; child != nil; {
			next := child.Next
			switch child.Kind {
			case Paragraph, Heading, TableCell:
				inlines.parse(child)
			default:
				visit(child)
			}
			child = next
		}
	}
	visit(p.doc)
	if p.gfm {
		processFootnotes(p.doc)
		markAlerts(p.doc)
	}
}
