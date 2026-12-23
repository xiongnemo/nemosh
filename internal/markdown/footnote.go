package markdown

// cmark-gfm's process_footnotes, once every inline is parsed. A reference's label is looked up
// as a link's is, case and runs of space aside, and the first definition of a label is the
// one. A definition is numbered by the first reference to it, and the definitions go to the end
// of the document in that order; one nothing refers to goes, as does a second of a label. A
// reference with no definition is its text again. That text is not searched for autolinks
// again, where cmark-gfm, whose autolinks come after its footnotes, would link a URL in it.

// maxLabelLength is cmark's MAX_LINK_LABEL_LENGTH: a longer reference's label is looked up as
// none.
const maxLabelLength = 1000

func processFootnotes(doc *Node) {
	var definitions, references []*Node
	Walk(doc, func(n *Node, entering bool) {
		switch {
		case n.Kind == FootnoteDefinition && !entering:
			definitions = append(definitions, n)
		case n.Kind == FootnoteReference:
			references = append(references, n)
		}
	})
	byLabel := make(map[string]*Node, len(definitions))
	for _, definition := range definitions {
		key := footnoteKey(definition.Label)
		if _, taken := byLabel[key]; key != "" && !taken {
			byLabel[key] = definition
		}
	}
	var numbered, restored []*Node
	for _, reference := range references {
		definition := byLabel[footnoteKey(reference.Label)]
		if definition == nil || len(reference.Label) > maxLabelLength {
			if parent := reference.Parent; len(restored) == 0 || restored[len(restored)-1] != parent {
				restored = append(restored, parent)
			}
			reference.insertAfter(text("[^" + reference.Label + "]"))
			reference.unlink()
			continue
		}
		if definition.Footnote == 0 {
			numbered = append(numbered, definition)
			definition.Footnote = len(numbered)
		}
		definition.Uses++
		reference.Definition, reference.Footnote, reference.Uses = definition, definition.Footnote, definition.Uses
	}
	for _, parent := range restored {
		mergeText(parent)
	}
	for _, definition := range definitions {
		definition.unlink()
	}
	for _, definition := range numbered {
		doc.appendChild(definition)
	}
}

// footnoteKey is a label as a lookup sees it, or "" for one that is only space.
func footnoteKey(label string) string {
	if label == "" {
		return ""
	}
	return normalizeLabel("[" + label + "]")
}
