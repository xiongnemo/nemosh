package markdown

// Links and images: a [ or ![ is text until a ] closes it with (destination "title"), a label
// a definition names, or the brackets' own text as the label.

func (p *inlineParser) addBracket(block *Node, literal string, index int, image bool) {
	node := text(literal)
	block.appendChild(node)
	if p.brackets != nil {
		p.brackets.bracketAfter = true
	}
	p.brackets = &bracket{node: node, previous: p.brackets, previousDelimiter: p.delimiters, index: index, image: image, active: true}
}

func (p *inlineParser) parseBang(block *Node) bool {
	if p.pos+1 < len(p.subject) && p.subject[p.pos+1] == '[' {
		p.addBracket(block, "![", p.pos+1, true)
		p.pos += 2
		return true
	}
	block.appendChild(text("!"))
	p.pos++
	return true
}

func (p *inlineParser) parseCloseBracket(block *Node) bool {
	p.pos++
	start := p.pos
	opener := p.brackets
	if opener == nil {
		block.appendChild(text("]"))
		return true
	}
	if !opener.active {
		block.appendChild(text("]"))
		p.brackets = opener.previous
		return true
	}
	destination, title, matched := p.inlineLink()
	if !matched {
		destination, title, matched = p.referenceLink(opener, start)
	}
	if !matched {
		p.brackets = opener.previous
		p.pos = start
		block.appendChild(text("]"))
		return true
	}

	kind := Link
	if opener.image {
		kind = Image
	}
	link := &Node{Kind: kind, Destination: destination, Title: title}
	for child := opener.node.Next; child != nil; {
		next := child.Next
		link.appendChild(child)
		child = next
	}
	block.appendChild(link)
	p.processEmphasis(opener.previousDelimiter)
	p.brackets = opener.previous
	opener.node.unlink()
	// No link inside a link: every [ before this one is text now, though an image may hold one.
	if !opener.image {
		for earlier := p.brackets; earlier != nil; earlier = earlier.previous {
			if !earlier.image {
				earlier.active = false
			}
		}
	}
	return true
}

// inlineLink is the (destination "title") after a ], or false, the position put back.
func (p *inlineParser) inlineLink() (string, string, bool) {
	if p.pos >= len(p.subject) || p.subject[p.pos] != '(' {
		return "", "", false
	}
	at := skipSpaceAndNewline(p.subject, p.pos+1)
	destination, end, ok := scanLinkDestination(p.subject, at)
	if !ok {
		return "", "", false
	}
	title := ""
	if spaced := skipSpaceAndNewline(p.subject, end); spaced > end {
		if scanned, after, found := scanLinkTitle(p.subject, spaced); found {
			title, end = scanned, after
		} else {
			end = spaced
		}
	}
	end = skipSpaceAndNewline(p.subject, end)
	if end >= len(p.subject) || p.subject[end] != ')' {
		return "", "", false
	}
	p.pos = end + 1
	return destination, title, true
}

// referenceLink is [text][label], [text][] or [text] with a definition for its label.
func (p *inlineParser) referenceLink(opener *bracket, start int) (string, string, bool) {
	label := ""
	length := scanLinkLabel(p.subject, p.pos)
	if length > 2 {
		label = p.subject[p.pos : p.pos+length]
		p.pos += length
	} else {
		if !opener.bracketAfter {
			label = p.subject[opener.index:start]
		}
		if length == 2 {
			p.pos += length
		}
	}
	if label == "" {
		return "", "", false
	}
	found, ok := p.refs[normalizeLabel(label)]
	if !ok {
		return "", "", false
	}
	return found.destination, found.title, true
}
