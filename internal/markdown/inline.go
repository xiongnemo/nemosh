package markdown

import "strings"

// The inline pass: commonmark.js's inlines.js. A block's text is read left to right into text,
// code spans, autolinks, raw HTML and breaks; each run of * _ or ~ and each [ or ![ is put down
// as text and remembered, and a ] that closes a link, or the end of the text, settles which of
// the runs are emphasis, by the delimiter stack.

type inlineParser struct {
	refs       map[string]reference
	subject    string
	pos        int
	delimiters *delimiter
	brackets   *bracket
	gfm        bool
}

type delimiter struct {
	char              byte
	count, original   int
	node              *Node
	previous, next    *delimiter
	canOpen, canClose bool
}

type bracket struct {
	node              *Node
	previous          *bracket
	previousDelimiter *delimiter
	index             int
	image, active     bool
	bracketAfter      bool
}

func (p *inlineParser) parse(block *Node) {
	p.subject = strings.Trim(string(block.content), " \t\n")
	block.content = nil
	p.pos, p.delimiters, p.brackets = 0, nil, nil
	for p.pos < len(p.subject) {
		p.parseInline(block)
	}
	p.processEmphasis(nil)
	mergeText(block)
	if p.gfm {
		findAutolinks(block)
	}
}

func (p *inlineParser) parseInline(block *Node) {
	handled := false
	switch c := p.subject[p.pos]; c {
	case '\n':
		handled = p.parseNewline(block)
	case '\\':
		handled = p.parseBackslash(block)
	case '`':
		handled = p.parseBackticks(block)
	case '*', '_':
		handled = p.handleDelimiter(c, block)
	case '~':
		handled = p.gfm && p.handleDelimiter(c, block)
	case '[':
		p.addBracket(block, "[", p.pos, false)
		p.pos++
		handled = true
	case '!':
		handled = p.parseBang(block)
	case ']':
		handled = p.parseCloseBracket(block)
	case '<':
		handled = p.parseAutolink(block) || p.parseHTMLTag(block)
	case '&':
		handled = p.parseEntity(block)
	default:
		end := p.pos + 1
		for end < len(p.subject) && strings.IndexByte("\n\\`*_~[]!<&", p.subject[end]) < 0 {
			end++
		}
		block.appendChild(text(p.subject[p.pos:end]))
		p.pos, handled = end, true
	}
	if !handled {
		block.appendChild(text(p.subject[p.pos : p.pos+1]))
		p.pos++
	}
}

// parseNewline is a soft break, or a hard one after two spaces; the spaces at the end of the
// line before it and at the start of the next are dropped.
func (p *inlineParser) parseNewline(block *Node) bool {
	p.pos++
	kind := SoftBreak
	if last := block.LastChild; last != nil && last.Kind == Text && strings.HasSuffix(last.Literal, " ") {
		if strings.HasSuffix(last.Literal, "  ") {
			kind = HardBreak
		}
		last.Literal = strings.TrimRight(last.Literal, " ")
	}
	block.appendChild(&Node{Kind: kind})
	for p.pos < len(p.subject) && p.subject[p.pos] == ' ' {
		p.pos++
	}
	return true
}

func (p *inlineParser) parseBackslash(block *Node) bool {
	p.pos++
	switch {
	case p.pos < len(p.subject) && p.subject[p.pos] == '\n':
		p.pos++
		block.appendChild(&Node{Kind: HardBreak})
	case p.pos < len(p.subject) && isASCIIPunctuation(p.subject[p.pos]):
		block.appendChild(text(p.subject[p.pos : p.pos+1]))
		p.pos++
	default:
		block.appendChild(text("\\"))
	}
	return true
}

// parseBackticks is a code span: a run of backticks, and the next run of as many. Its line
// endings are spaces, and one space at each end is dropped when both have one and it is not
// all spaces.
func (p *inlineParser) parseBackticks(block *Node) bool {
	start := p.pos
	for p.pos < len(p.subject) && p.subject[p.pos] == '`' {
		p.pos++
	}
	ticks := p.pos - start
	for at := p.pos; at < len(p.subject); {
		if p.subject[at] != '`' {
			at++
			continue
		}
		run := at
		for at < len(p.subject) && p.subject[at] == '`' {
			at++
		}
		if at-run != ticks {
			continue
		}
		contents := strings.ReplaceAll(p.subject[p.pos:run], "\n", " ")
		if len(contents) > 2 && contents[0] == ' ' && contents[len(contents)-1] == ' ' && strings.Trim(contents, " ") != "" {
			contents = contents[1 : len(contents)-1]
		}
		block.appendChild(&Node{Kind: Code, Literal: contents})
		p.pos = at
		return true
	}
	block.appendChild(text(p.subject[start:p.pos]))
	return true
}

func (p *inlineParser) parseEntity(block *Node) bool {
	decoded, length := decodeEntity(p.subject, p.pos)
	if length == 0 {
		return false
	}
	block.appendChild(text(decoded))
	p.pos += length
	return true
}

// parseAutolink is <URI> or <address@domain>.
func (p *inlineParser) parseAutolink(block *Node) bool {
	end := strings.IndexByte(p.subject[p.pos:], '>')
	if end < 0 {
		return false
	}
	inner := p.subject[p.pos+1 : p.pos+end]
	destination := ""
	switch {
	case isAbsoluteURI(inner):
		destination = inner
	case isEmailAddress(inner):
		destination = "mailto:" + inner
	default:
		return false
	}
	link := &Node{Kind: Link, Destination: destination}
	link.appendChild(text(inner))
	block.appendChild(link)
	p.pos += end + 1
	return true
}

func (p *inlineParser) parseHTMLTag(block *Node) bool {
	length := scanInlineHTML(p.subject, p.pos)
	if length == 0 {
		return false
	}
	block.appendChild(&Node{Kind: HTMLInline, Literal: p.subject[p.pos : p.pos+length]})
	p.pos += length
	return true
}

// isAbsoluteURI is a scheme of 2 to 32 characters, a colon, and no space, < or >.
func isAbsoluteURI(s string) bool {
	colon := strings.IndexByte(s, ':')
	if colon < 2 || colon > 32 || !isASCIILetter(s[0]) {
		return false
	}
	for i := 1; i < colon; i++ {
		if c := s[i]; !isASCIILetter(c) && (c < '0' || c > '9') && c != '+' && c != '.' && c != '-' {
			return false
		}
	}
	for i := colon + 1; i < len(s); i++ {
		if s[i] <= ' ' || s[i] == '<' || s[i] == '>' {
			return false
		}
	}
	return true
}

// isEmailAddress is the HTML5 spec's address, which CommonMark's autolink takes.
func isEmailAddress(s string) bool {
	local, domain, found := strings.Cut(s, "@")
	if !found || local == "" || domain == "" {
		return false
	}
	for i := 0; i < len(local); i++ {
		if c := local[i]; !isASCIILetter(c) && (c < '0' || c > '9') && strings.IndexByte(".!#$%&'*+/=?^_`{|}~-", c) < 0 {
			return false
		}
	}
	for _, label := range strings.Split(domain, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := 0; i < len(label); i++ {
			if c := label[i]; !isASCIILetter(c) && (c < '0' || c > '9') && c != '-' {
				return false
			}
		}
	}
	return true
}

// mergeText joins each run of text nodes into one, all the way down.
func mergeText(n *Node) {
	for child := n.FirstChild; child != nil; child = child.Next {
		if child.Kind == Text && child.Next != nil && child.Next.Kind == Text {
			var joined strings.Builder
			joined.WriteString(child.Literal)
			for child.Next != nil && child.Next.Kind == Text {
				joined.WriteString(child.Next.Literal)
				child.Next.unlink()
			}
			child.Literal = joined.String()
		}
		mergeText(child)
	}
}
