package markdown

import "strings"

// What each kind of block does with a line it is still open for, and when it closes.

// continueBlock reports whether the line continues block: 0 it does, 1 it does not, 2 it did
// and the line is done with -- a closing fence.
func (p *blockParser) continueBlock(block *Node) int {
	switch block.Kind {
	case Document, List:
		return 0
	case BlockQuote:
		if p.indented || p.nextNonspace >= len(p.line) || p.line[p.nextNonspace] != '>' {
			return 1
		}
		p.advanceNextNonspace()
		p.advanceOffset(1, false)
		if isSpaceOrTab(p.line, p.offset) {
			p.advanceOffset(1, true)
		}
		return 0
	case Item:
		switch {
		case p.blank && block.FirstChild == nil:
			return 1
		case p.blank:
			p.advanceNextNonspace()
		case p.indent >= block.List.markerOffset+block.List.padding:
			p.advanceOffset(block.List.markerOffset+block.List.padding, true)
		default:
			return 1
		}
		return 0
	case FootnoteDefinition:
		// cmark-gfm's rule: four columns in, or a line with nothing on it at all. A line of
		// spaces is not empty, and ends the footnote.
		switch {
		case p.indent >= codeIndent:
			p.advanceOffset(codeIndent, true)
		case p.line != "":
			return 1
		}
		return 0
	case CodeBlock:
		return p.continueCode(block)
	case HTMLBlock:
		if p.blank && (block.htmlType == 6 || block.htmlType == 7) {
			return 1
		}
		return 0
	case Paragraph, Table:
		if p.blank {
			return 1
		}
		return 0
	}
	return 1
}

func (p *blockParser) continueCode(block *Node) int {
	if !block.Fenced {
		switch {
		case p.indent >= codeIndent:
			p.advanceOffset(codeIndent, true)
		case p.blank:
			p.advanceNextNonspace()
		default:
			return 1
		}
		return 0
	}
	if p.indent <= 3 && p.nextNonspace < len(p.line) && p.line[p.nextNonspace] == block.fenceChar {
		if length := closingFence(p.line[p.nextNonspace:], block.fenceChar); length >= block.fenceLength {
			p.finalize(block, p.lineNumber)
			return 2
		}
	}
	for skip := block.fenceAt; skip > 0 && isSpaceOrTab(p.line, p.offset); skip-- {
		p.advanceOffset(1, true)
	}
	return 0
}

// closingFence is the length of the run of fence characters line starts with, if nothing but
// spaces and tabs follows it, and 0 otherwise.
func closingFence(line string, fence byte) int {
	run := 0
	for run < len(line) && line[run] == fence {
		run++
	}
	if run < 3 || strings.Trim(line[run:], " \t") != "" {
		return 0
	}
	return run
}

func (p *blockParser) finalizeBlock(block *Node) {
	switch block.Kind {
	case Paragraph:
		content := string(block.content)
		defined := false
		for strings.HasPrefix(content, "[") {
			length := parseReference(content, p.refs)
			if length == 0 {
				break
			}
			content, defined = content[length:], true
		}
		block.content = []byte(content)
		if defined && isBlank(content) {
			block.unlink()
		}
	case CodeBlock:
		content := string(block.content)
		block.content = nil
		if block.Fenced {
			first, rest, _ := strings.Cut(content, "\n")
			block.Info = unescapeString(strings.Trim(first, " \t"))
			block.Literal = rest
			return
		}
		lines := strings.Split(content, "\n")
		for len(lines) > 0 && strings.Trim(lines[len(lines)-1], " \t") == "" {
			lines = lines[:len(lines)-1]
		}
		block.Literal = strings.Join(lines, "\n") + "\n"
	case HTMLBlock:
		content := string(block.content)
		block.content = nil
		for {
			trimmed := strings.TrimRight(content, " ")
			if !strings.HasSuffix(trimmed, "\n") {
				break
			}
			content = trimmed[:len(trimmed)-1]
		}
		block.Literal = content
	case Item:
		if block.LastChild != nil {
			block.endLine = block.LastChild.endLine
		} else {
			block.endLine = block.startLine
		}
	case List:
		block.List.Tight = true
		for item := block.FirstChild; item != nil && block.List.Tight; item = item.Next {
			if endsWithBlankLine(item) {
				block.List.Tight = false
			}
			for sub := item.FirstChild; sub != nil && block.List.Tight; sub = sub.Next {
				if endsWithBlankLine(sub) {
					block.List.Tight = false
				}
			}
		}
		if block.LastChild != nil {
			block.endLine = block.LastChild.endLine
		}
	}
}

// endsWithBlankLine is a block a blank line parts from the one after it.
func endsWithBlankLine(block *Node) bool {
	return block.Next != nil && block.endLine != block.Next.startLine-1
}

func canContain(parent, child Kind) bool {
	switch parent {
	case Document, BlockQuote, Item, FootnoteDefinition:
		return child != Item
	case List:
		return child == Item
	}
	return false
}

func acceptsLines(kind Kind) bool {
	return kind == Paragraph || kind == CodeBlock || kind == HTMLBlock || kind == Table
}

func isSpaceOrTab(line string, at int) bool {
	return at < len(line) && (line[at] == ' ' || line[at] == '\t')
}

func isBlank(s string) bool { return strings.Trim(s, " \t\r\n") == "" }
