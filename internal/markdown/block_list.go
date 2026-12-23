package markdown

import "strings"

// List items, and the lists that hold them: commonmark.js's parseListMarker.

func startListItem(p *blockParser, container *Node) int {
	if p.indented && container.Kind != List || p.nextNonspace >= len(p.line) {
		return 0
	}
	data, ok := p.parseListMarker(container)
	if !ok {
		return 0
	}
	p.closeUnmatchedBlocks()
	if p.tip.Kind != List || !listsMatch(p.tip.List, data) {
		list := p.addChild(List, p.nextNonspace)
		list.List = data
	}
	item := p.addChild(Item, p.nextNonspace)
	item.List = data
	return 1
}

func listsMatch(list, item ListData) bool {
	return list.Ordered == item.Ordered && list.Delimiter == item.Delimiter && list.Bullet == item.Bullet
}

// parseListMarker reads a bullet, or a number of up to nine digits and a . or ), with the
// spaces after it that set where the item's content begins. A list that would interrupt a
// paragraph must start at 1 and must not be empty.
func (p *blockParser) parseListMarker(container *Node) (ListData, bool) {
	data := ListData{Tight: true, markerOffset: p.indent}
	if p.indent >= 4 {
		return data, false
	}
	rest := p.line[p.nextNonspace:]
	length := 0
	switch {
	case rest[0] == '*' || rest[0] == '+' || rest[0] == '-':
		data.Bullet, length = rest[0], 1
	default:
		digits := 0
		for digits < len(rest) && digits < 10 && rest[digits] >= '0' && rest[digits] <= '9' {
			digits++
		}
		if digits == 0 || digits > 9 || digits >= len(rest) || rest[digits] != '.' && rest[digits] != ')' {
			return data, false
		}
		start := 0
		for _, digit := range rest[:digits] {
			start = start*10 + int(digit-'0')
		}
		if container.Kind == Paragraph && start != 1 {
			return data, false
		}
		data.Ordered, data.Start, data.Delimiter, length = true, start, rest[digits], digits+1
	}
	if length < len(rest) && rest[length] != ' ' && rest[length] != '\t' {
		return data, false
	}
	if container.Kind == Paragraph && strings.Trim(rest[length:], " \t") == "" {
		return data, false
	}

	p.advanceNextNonspace()
	p.advanceOffset(length, true)
	spacesColumn, spacesOffset := p.column, p.offset
	for {
		p.advanceOffset(1, true)
		if p.column-spacesColumn >= 5 || !isSpaceOrTab(p.line, p.offset) {
			break
		}
	}
	blankItem := p.offset >= len(p.line)
	spaces := p.column - spacesColumn
	if spaces >= 5 || spaces < 1 || blankItem {
		data.padding = length + 1
		p.column, p.offset = spacesColumn, spacesOffset
		if isSpaceOrTab(p.line, p.offset) {
			p.advanceOffset(1, true)
		}
	} else {
		data.padding = length + spaces
	}
	return data, true
}
