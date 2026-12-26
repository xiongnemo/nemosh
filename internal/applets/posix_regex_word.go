package applets

// Whether RE2 can match a tree as it is meant, which is a question of the edges of words: `\<` is an
// edge with a word character after it and `\>` one with a word character before it, and RE2 has only
// `\b`, either. Where the pattern itself says that character is there, `\<foo\>`, the two are the
// same; where it does not, `s/\</[/g`, taking one for the other put a bracket at both ends.

// plain is whether RE2 can. before and after are whether what comes on either side of n in the
// pattern is certain to be a word character.
func (n *rxNode) plain(before, after bool) bool {
	switch n.kind {
	case rxBackref:
		return false
	case rxEdge:
		return n.edge != '<' && n.edge != '>' || n.edge == '<' && after || n.edge == '>' && before
	case rxGroup:
		return n.subs[0].plain(before, after)
	case rxAlternate:
		for _, sub := range n.subs {
			if !sub.plain(before, after) {
				return false
			}
		}
	case rxRepeat:
		// What is beside one turn of a repetition may be another turn of it.
		if n.max != 1 {
			before, after = before && n.subs[0].wordAt(false, false), after && n.subs[0].wordAt(true, false)
		}
		return n.subs[0].plain(before, after)
	case rxConcat:
		for index, sub := range n.subs {
			if !sub.plain(wordBeside(n.subs[:index], false, before), wordBeside(n.subs[index+1:], true, after)) {
				return false
			}
		}
	}
	return true
}

// wordBeside is whether the first character of the pieces, or with first unset the last, is certain
// to be a word character, beyond being whether what comes past them is.
func wordBeside(pieces []*rxNode, first, beyond bool) bool {
	for index := range pieces {
		piece := pieces[index]
		if !first {
			piece = pieces[len(pieces)-1-index]
		}
		if !piece.empties() {
			return piece.wordAt(first, false)
		}
		if piece.kind != rxEdge && piece.kind != rxEmpty && !piece.wordAt(first, true) {
			return false
		}
	}
	return beyond
}

// wordAt is whether n's first or last character is certain to be a word character where n matches
// any, whether being the answer where it matches none.
func (n *rxNode) wordAt(first, whether bool) bool {
	switch n.kind {
	case rxLiteral:
		return n.char < 0x80 && isWordByte(byte(n.char))
	case rxClass:
		if n.set.negated {
			return false
		}
		for index := 0; index < len(n.set.ranges); index += 2 {
			for char := n.set.ranges[index]; char <= n.set.ranges[index+1]; char++ {
				if char >= 0x80 || !isWordByte(byte(char)) {
					return false
				}
			}
		}
		return true
	case rxGroup, rxRepeat:
		return n.subs[0].wordAt(first, whether)
	case rxAlternate:
		for _, sub := range n.subs {
			if !sub.wordAt(first, whether) {
				return false
			}
		}
		return true
	case rxConcat:
		return wordBeside(n.subs, first, whether)
	case rxEmpty, rxEdge:
		return whether
	}
	return false
}

// empties is whether n can match nothing.
func (n *rxNode) empties() bool {
	switch n.kind {
	case rxLiteral, rxAny, rxClass:
		return false
	case rxGroup:
		return n.subs[0].empties()
	case rxRepeat:
		return n.min == 0 || n.subs[0].empties()
	case rxConcat:
		for _, sub := range n.subs {
			if !sub.empties() {
				return false
			}
		}
	case rxAlternate:
		for _, sub := range n.subs {
			if sub.empties() {
				return true
			}
		}
		return false
	}
	return true
}
