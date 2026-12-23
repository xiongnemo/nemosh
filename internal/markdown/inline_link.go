package markdown

import "strings"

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

// parseBang is ![, an image's bracket, or a ! -- which cmark-gfm makes the ! before a footnote's
// [^ always, so that text![^1] is text, a ! and a reference.
func (p *inlineParser) parseBang(block *Node) bool {
	footnote := p.gfm && p.pos+2 < len(p.subject) && p.subject[p.pos+2] == '^'
	if p.pos+1 < len(p.subject) && p.subject[p.pos+1] == '[' && !footnote {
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
	if !matched && p.footnoteReference(opener, start) {
		return true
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

// footnoteReference is cmark-gfm's [^label], tried where a link was not found: text after the
// [ that begins with ^ and has more than the ^. The label is that text and the text straight
// after it, as the inlines made it, escapes and entities decoded, to the first inline that is
// not text; the parse looks it up once every definition is known (footnote.go), and one with
// none turns back into its text there.
func (p *inlineParser) footnoteReference(opener *bracket, start int) bool {
	after := opener.node.Next
	if !p.gfm || opener.image || after == nil || after.Kind != Text ||
		!strings.HasPrefix(after.Literal, "^") || after.Literal == "^" && after.Next == nil {
		return false
	}
	var label strings.Builder
	label.WriteString(after.Literal[1:])
	for next := after.Next; next != nil && next.Kind == Text; next = next.Next {
		label.WriteString(next.Literal)
	}
	p.pos = start
	p.processEmphasis(opener.previousDelimiter)
	for after != nil {
		next := after.Next
		after.unlink()
		after = next
	}
	opener.node.insertAfter(&Node{Kind: FootnoteReference, Label: label.String()})
	opener.node.unlink()
	p.brackets = opener.previous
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
