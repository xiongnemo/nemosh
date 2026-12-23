package markdown

import "strings"

// GitHub's extended autolinks, found in the text once the inlines are parsed, as cmark-gfm's
// autolink extension finds them: www.DOMAIN at the start of a line or after a space or one of
// * _ ~ (; http://, https:// and ftp:// followed by a domain; mailto: and xmpp: before an
// address; and a bare address. Each ends at a space or a <, less what the spec's path
// validation takes off its end -- trailing punctuation, a ) with no ( to match, and what looks
// like an entity reference.

func findAutolinks(n *Node) {
	for child := n.FirstChild; child != nil; child = child.Next {
		switch child.Kind {
		case Text:
			child = linkText(child)
		case Link, Image, Code, HTMLInline:
		default:
			findAutolinks(child)
		}
	}
}

// linkText splits the links out of a text node, answering the last node it left.
func linkText(node *Node) *Node {
	literal := node.Literal
	for at := 0; at < len(literal); at++ {
		start, end, destination := autolinkAt(literal, at)
		if end == 0 {
			continue
		}
		link := &Node{Kind: Link, Destination: destination}
		link.appendChild(text(literal[start:end]))
		node.Literal = literal[:start]
		node.insertAfter(link)
		rest := text(literal[end:])
		link.insertAfter(rest)
		if node.Literal == "" {
			node.unlink()
		}
		if rest.Literal == "" {
			rest.unlink()
			return link
		}
		return linkText(rest)
	}
	return node
}

// autolinkAt is the autolink that begins at at, or that the address whose @ is at at makes.
func autolinkAt(s string, at int) (int, int, string) {
	rest := s[at:]
	afterLetter := at > 0 && isASCIILetter(s[at-1])
	switch {
	case strings.HasPrefix(rest, "www.") && (at == 0 || strings.IndexByte(" \t\n*_~(", s[at-1]) >= 0):
		if end := domainEnd(s, at, true); end > 0 {
			if end = trimLinkEnd(s, at, linkEnd(s, end)); end > at {
				return at, end, "http://" + s[at:end]
			}
		}
	case !afterLetter && (hasPrefixFold(rest, "http://") || hasPrefixFold(rest, "https://") || hasPrefixFold(rest, "ftp://")):
		if end := domainEnd(s, at+strings.Index(rest, "://")+3, false); end > 0 {
			end = trimLinkEnd(s, at, linkEnd(s, end))
			return at, end, s[at:end]
		}
	case !afterLetter && (hasPrefixFold(rest, "mailto:") || hasPrefixFold(rest, "xmpp:")):
		if end := addressEnd(s, at+strings.IndexByte(rest, ':')+1, hasPrefixFold(rest, "xmpp:")); end > 0 {
			return at, end, s[at:end]
		}
	case s[at] == '@':
		// The address is what is before the @ back to the first character an address cannot
		// hold, whatever that is: the scheme has had its chance above, so that at:x@y.com and
		// x@y.com/z@y.com are addresses after the : and the /, as cmark-gfm finds them.
		start := at
		for start > 0 && (isAlnum(s[start-1]) || strings.IndexByte(".-_+", s[start-1]) >= 0) {
			start--
		}
		if start < at {
			if end := addressEnd(s, start, false); end > 0 {
				return start, end, "mailto:" + s[start:end]
			}
		}
	}
	return 0, 0, ""
}

// domainEnd is the end of the domain at at: letters, digits, _ and - in segments parted by
// periods, no _ in the last two. A www domain needs a period, as the one after www is.
func domainEnd(s string, at int, needPeriod bool) int {
	end, periods, underscores, lastUnderscores := at, 0, 0, 0
	for ; end < len(s); end++ {
		c := s[end]
		if c == '.' {
			periods++
			lastUnderscores, underscores = underscores, 0
		} else if c == '_' {
			underscores++
		} else if !isAlnum(c) && c != '-' && c < 0x80 {
			break
		}
	}
	if end == at || needPeriod && periods == 0 || underscores > 0 || lastUnderscores > 0 {
		return 0
	}
	return end
}

// linkEnd is the first space or < at or after at.
func linkEnd(s string, at int) int {
	for at < len(s) && s[at] != ' ' && s[at] != '\t' && s[at] != '\n' && s[at] != '<' {
		at++
	}
	return at
}

// trimLinkEnd is the spec's path validation: what comes off the end of s[start:end] because it
// is no part of the link.
func trimLinkEnd(s string, start, end int) int {
	for end > start {
		switch last := s[end-1]; {
		case strings.IndexByte("?!.,:*_~'\"", last) >= 0:
			end--
		case last == ')':
			if strings.Count(s[start:end], ")") <= strings.Count(s[start:end], "(") {
				return end
			}
			end--
		case last == ';':
			name := end - 2
			for name > start && isASCIILetter(s[name]) {
				name--
			}
			if name < end-2 && s[name] == '&' {
				end = name
			} else {
				end--
			}
		default:
			return end
		}
	}
	return end
}

// addressEnd is the end of the address at at -- letters, digits and . - _ + before an @, and
// a domain with a period in it ending in a letter after -- or 0. An xmpp address may go on
// with a /resource.
func addressEnd(s string, at int, resource bool) int {
	user := at
	for user < len(s) && (isAlnum(s[user]) || strings.IndexByte(".-_+", s[user]) >= 0) {
		user++
	}
	if user == at || user >= len(s) || s[user] != '@' {
		return 0
	}
	end, periods := user+1, 0
	for ; end < len(s); end++ {
		if c := s[end]; c == '.' && end+1 < len(s) && isAlnum(s[end+1]) {
			periods++
		} else if !isAlnum(c) && c != '-' && c != '_' {
			break
		}
	}
	if periods == 0 || !isASCIILetter(s[end-1]) {
		return 0
	}
	if resource && end < len(s) && s[end] == '/' {
		for end++; end < len(s) && (isAlnum(s[end]) || s[end] == '@' || s[end] == '.'); end++ {
		}
		for s[end-1] == '.' {
			end--
		}
	}
	return end
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

func isAlnum(c byte) bool { return isASCIILetter(c) || c >= '0' && c <= '9' }
