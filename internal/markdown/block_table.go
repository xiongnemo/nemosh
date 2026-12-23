package markdown

import "strings"

// GitHub's tables and task lists, by cmark-gfm's rules.
//
// A table is a paragraph's last line, its header, followed by a delimiter row with as many
// cells, each of hyphens with a colon at either end for its alignment. The rows run on until a
// blank line or a line that starts some other block, and a row's cells past the header's are
// dropped, as its missing ones are empty. A pipe splits cells everywhere, inside a code span
// too, unless a backslash escapes it. One of the header and the delimiter row must have a pipe,
// where cmark-gfm asks for none: without it `a` over `:-` was a table.

func startTable(p *blockParser, container *Node) int {
	if !p.gfm || p.indented || container.Kind != Paragraph || p.nextNonspace >= len(p.line) {
		return 0
	}
	delimiter := p.line[p.nextNonspace:]
	aligns, ok := delimiterRow(delimiter)
	if !ok {
		return 0
	}
	content := strings.TrimSuffix(string(container.content), "\n")
	before, header := "", content
	if cut := strings.LastIndexByte(content, '\n'); cut >= 0 {
		before, header = content[:cut+1], content[cut+1:]
	}
	cells := splitRow(header)
	if len(cells) != len(aligns) || !strings.ContainsRune(header+delimiter, '|') {
		return 0
	}
	p.closeUnmatchedBlocks()
	if before != "" {
		container.content = []byte(before)
		p.finalize(container, p.lineNumber-2)
	} else {
		p.tip = container.Parent
		container.unlink()
	}
	table := p.addChild(Table, p.nextNonspace)
	table.startLine, table.Align = p.lineNumber-1, aligns
	row := &Node{Kind: TableRow, Header: true, Piped: piped(header)}
	for _, cell := range cells {
		row.appendChild(&Node{Kind: TableCell, content: []byte(cell)})
	}
	table.appendChild(row)
	p.advanceOffset(len(p.line)-p.offset, false)
	return 2
}

// addTableRow is a line of the table's body, as many cells as the header has.
func addTableRow(table *Node, line string) {
	if strings.Trim(line, " \t") == "" {
		return
	}
	cells := splitRow(line)
	row := &Node{Kind: TableRow, Piped: piped(line)}
	for index := range table.Align {
		cell := &Node{Kind: TableCell}
		if index < len(cells) {
			cell.content = []byte(cells[index])
		}
		row.appendChild(cell)
	}
	table.appendChild(row)
}

func piped(line string) bool {
	line = strings.Trim(line, " \t")
	return strings.HasPrefix(line, "|") || strings.HasSuffix(line, "|")
}

// delimiterRow is the alignments of a delimiter row, or false when line is not one.
func delimiterRow(line string) ([]Align, bool) {
	cells := splitRow(line)
	if len(cells) == 0 {
		return nil, false
	}
	aligns := make([]Align, len(cells))
	for index, cell := range cells {
		dashes := strings.TrimSuffix(strings.TrimPrefix(cell, ":"), ":")
		if dashes == "" || strings.Trim(dashes, "-") != "" {
			return nil, false
		}
		switch left, right := cell[0] == ':', cell[len(cell)-1] == ':'; {
		case left && right:
			aligns[index] = AlignCenter
		case left:
			aligns[index] = AlignLeft
		case right:
			aligns[index] = AlignRight
		}
	}
	return aligns, true
}

// splitRow is a row's cells, trimmed, a pipe at either end of it dropped, and each escaped pipe
// in them a pipe.
func splitRow(line string) []string {
	line = strings.Trim(line, " \t")
	line = strings.TrimPrefix(line, "|")
	var cells []string
	var cell strings.Builder
	ended := false
	for index := 0; index < len(line); index++ {
		ended = false
		switch {
		case line[index] == '\\' && index+1 < len(line):
			if line[index+1] != '|' {
				cell.WriteByte('\\')
			}
			cell.WriteByte(line[index+1])
			index++
		case line[index] == '|':
			cells = append(cells, strings.Trim(cell.String(), " \t"))
			cell.Reset()
			ended = true
		default:
			cell.WriteByte(line[index])
		}
	}
	if !ended {
		cells = append(cells, strings.Trim(cell.String(), " \t"))
	}
	return cells
}

// markTasks finds GitHub's task list items: an item whose first paragraph begins [ ], [x] or
// [X] and a space or tab. The marker leaves the paragraph and becomes the item's Task.
func markTasks(n *Node) {
	for child := n.FirstChild; child != nil; child = child.Next {
		markTasks(child)
	}
	if n.Kind != Item || n.FirstChild == nil || n.FirstChild.Kind != Paragraph {
		return
	}
	content := n.FirstChild.content
	if len(content) < 4 || content[0] != '[' || content[2] != ']' || content[3] != ' ' && content[3] != '\t' {
		return
	}
	switch content[1] {
	case ' ':
		n.Task = TaskOpen
	case 'x', 'X':
		n.Task = TaskDone
	default:
		return
	}
	n.FirstChild.content = content[4:]
}
