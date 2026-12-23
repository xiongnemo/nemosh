package markdown

// Emphasis, strong emphasis and GitHub's strikethrough, by the delimiter stack: commonmark.js's
// processEmphasis, with cmark-gfm's ~ beside * and _. A run of ~ is one or two long, and closes
// only a run as long as itself, all of it.

func (p *inlineParser) handleDelimiter(char byte, block *Node) bool {
	start := p.pos
	for p.pos < len(p.subject) && p.subject[p.pos] == char {
		p.pos++
	}
	count := p.pos - start
	canOpen, canClose := flanking(p.subject, start, p.pos, char)
	node := text(p.subject[start:p.pos])
	block.appendChild(node)
	if char == '~' && count > 2 {
		return true
	}
	if canOpen || canClose {
		d := &delimiter{char: char, count: count, original: count, node: node, previous: p.delimiters, canOpen: canOpen, canClose: canClose}
		if d.previous != nil {
			d.previous.next = d
		}
		p.delimiters = d
	}
	return true
}

func (p *inlineParser) removeDelimiter(d *delimiter) {
	if d.previous != nil {
		d.previous.next = d.next
	}
	if d.next != nil {
		d.next.previous = d.previous
	} else {
		p.delimiters = d.previous
	}
}

// openersBottom is the index of the lowest opener a closer need look for: a list for each of
// ~, and of * and _ by whether the closer can open and its length mod 3, which is what the rule
// of three makes an opener's fitness turn on.
func openersBottom(closer *delimiter) int {
	switch closer.char {
	case '~':
		return 0
	case '_':
		return 1 + bool01(closer.canOpen)*3 + closer.original%3
	}
	return 7 + bool01(closer.canOpen)*3 + closer.original%3
}

func bool01(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (p *inlineParser) processEmphasis(stackBottom *delimiter) {
	var bottoms [13]*delimiter
	for index := range bottoms {
		bottoms[index] = stackBottom
	}
	closer := p.delimiters
	for closer != nil && closer.previous != stackBottom {
		closer = closer.previous
	}
	for closer != nil {
		if !closer.canClose {
			closer = closer.next
			continue
		}
		bottom := openersBottom(closer)
		opener, found := closer.previous, false
		for opener != nil && opener != stackBottom && opener != bottoms[bottom] {
			if opener.char == closer.char && opener.canOpen && fits(opener, closer) {
				found = true
				break
			}
			opener = opener.previous
		}
		oldCloser := closer
		if found {
			closer = p.matchDelimiters(opener, closer)
		} else {
			closer = closer.next
			bottoms[bottom] = oldCloser.previous
			if !oldCloser.canOpen {
				p.removeDelimiter(oldCloser)
			}
		}
	}
	for p.delimiters != nil && p.delimiters != stackBottom {
		p.removeDelimiter(p.delimiters)
	}
}

// fits is the rule of three: a run that can both open and close cannot match one whose length
// would make their sum a multiple of 3, unless both lengths are. A ~ fits only a run as long.
func fits(opener, closer *delimiter) bool {
	if closer.char == '~' {
		return opener.count == closer.count
	}
	odd := (closer.canOpen || opener.canClose) && closer.original%3 != 0 && (opener.original+closer.original)%3 == 0
	return !odd
}

// matchDelimiters wraps what is between opener and closer in the emphasis they make, and
// answers the closer to go on from.
func (p *inlineParser) matchDelimiters(opener, closer *delimiter) *delimiter {
	used, kind := 1, Emphasis
	switch {
	case closer.char == '~':
		used, kind = closer.count, Strikethrough
	case closer.count >= 2 && opener.count >= 2:
		used, kind = 2, Strong
	}
	openerNode, closerNode := opener.node, closer.node
	opener.count -= used
	closer.count -= used
	openerNode.Literal = openerNode.Literal[:len(openerNode.Literal)-used]
	closerNode.Literal = closerNode.Literal[:len(closerNode.Literal)-used]

	emphasis := &Node{Kind: kind}
	for child := openerNode.Next; child != nil && child != closerNode; {
		next := child.Next
		emphasis.appendChild(child)
		child = next
	}
	openerNode.insertAfter(emphasis)

	// The runs between the two can match nothing now.
	for between := closer.previous; between != nil && between != opener; {
		previous := between.previous
		p.removeDelimiter(between)
		between = previous
	}
	if opener.count == 0 {
		openerNode.unlink()
		p.removeDelimiter(opener)
	}
	if closer.count == 0 {
		closerNode.unlink()
		next := closer.next
		p.removeDelimiter(closer)
		return next
	}
	return closer
}
