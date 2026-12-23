// Package markdown parses CommonMark, with GitHub's tables, strikethrough, task lists, extended
// autolinks, footnotes and alerts, into a tree for mdcat to draw.
//
// The parse is commonmark.js's, the reference implementation's, done in its two passes: the
// lines into blocks, then each paragraph's, heading's and table cell's text into inlines. The
// GitHub extensions are cmark-gfm's rules, added where cmark-gfm adds them; alerts, which
// cmark-gfm does not have, are GitHub's as its renderer was measured drawing them (alert.go).
// No regular expression is used, and nothing is built before the first call, so a shell that
// never draws markdown pays nothing for this package at start.
//
// The two specs are the measure: tests/commonmark holds their examples, and spec_test.go says
// how many of them this parser renders as the specs do. Where it departs from them on
// purpose it says so -- emphasis_flanking.go is the one place.
package markdown

// Kind is what a node is.
type Kind uint8

const (
	Document Kind = iota
	Paragraph
	Heading
	ThematicBreak
	CodeBlock
	HTMLBlock
	BlockQuote
	List
	Item
	Table
	TableRow
	TableCell
	Text
	SoftBreak
	HardBreak
	Code
	Emphasis
	Strong
	Strikethrough
	Link
	Image
	HTMLInline
	// FootnoteDefinition is a [^label]: block, which the parse moves to the end of the document
	// in the order of the references to it, dropping one nothing refers to.
	FootnoteDefinition
	// FootnoteReference is a [^label] with a definition; one without is text.
	FootnoteReference
)

// Alert is the kind of a blockquote GitHub draws as an alert, the [!NOTE] its first line was.
type Alert uint8

const (
	AlertNone Alert = iota
	AlertNote
	AlertTip
	AlertImportant
	AlertWarning
	AlertCaution
)

// Align is a table column's alignment, from its delimiter row.
type Align uint8

const (
	AlignNone Align = iota
	AlignLeft
	AlignCenter
	AlignRight
)

// Task is a list item's checkbox, GitHub's `- [ ]` and `- [x]`.
type Task uint8

const (
	TaskNone Task = iota
	TaskOpen
	TaskDone
)

// ListData is what a list and each of its items know of the list's markers.
type ListData struct {
	Ordered bool
	// Tight is a list with no blank line between its items or inside one: its paragraphs are
	// drawn without the space between paragraphs.
	Tight     bool
	Start     int
	Bullet    byte
	Delimiter byte
	// markerOffset is the marker's indent and padding its width with the spaces after it: a
	// line indented that far continues the item.
	markerOffset int
	padding      int
}

// Node is one block or inline in the tree.
type Node struct {
	Kind                                      Kind
	Parent, FirstChild, LastChild, Prev, Next *Node

	// Literal is a Text's, Code's or HTMLInline's text, and an HTMLBlock's or CodeBlock's lines.
	Literal string
	// Info is a fenced CodeBlock's info string, the language first.
	Info   string
	Fenced bool
	// Level is a Heading's, 1 to 6.
	Level int
	List  ListData
	Task  Task
	// Destination and Title are a Link's or Image's, their escapes and entities decoded.
	Destination, Title string
	// Align is a Table's, a column each.
	Align []Align
	// Header is the TableRow of a table's header; Piped a row written with a pipe at either
	// end, which a row a paragraph's line ran on into is not.
	Header, Piped bool
	// Alert is a BlockQuote's, its [!NOTE] taken off the text.
	Alert Alert
	// Label is a FootnoteDefinition's or FootnoteReference's label, as it is written.
	Label string
	// Footnote is a FootnoteDefinition's number, from 1, and a FootnoteReference's, which is
	// its definition's. Uses is how many references a definition has, and which of them a
	// reference is.
	Footnote, Uses int
	// Definition is the FootnoteDefinition a FootnoteReference refers to.
	Definition *Node

	// What the block parse keeps while the block is open.
	open                 bool
	lastLineBlank        bool
	startLine, endLine   int
	content              []byte
	fenceChar            byte
	fenceLength, fenceAt int
	htmlType             int
}

func (n *Node) appendChild(child *Node) {
	child.unlink()
	child.Parent = n
	if n.LastChild != nil {
		n.LastChild.Next = child
		child.Prev = n.LastChild
	} else {
		n.FirstChild = child
	}
	n.LastChild = child
}

func (n *Node) insertAfter(sibling *Node) {
	sibling.unlink()
	sibling.Next = n.Next
	if sibling.Next != nil {
		sibling.Next.Prev = sibling
	}
	sibling.Prev = n
	n.Next = sibling
	sibling.Parent = n.Parent
	if sibling.Next == nil && sibling.Parent != nil {
		sibling.Parent.LastChild = sibling
	}
}

func (n *Node) unlink() {
	if n.Prev != nil {
		n.Prev.Next = n.Next
	} else if n.Parent != nil {
		n.Parent.FirstChild = n.Next
	}
	if n.Next != nil {
		n.Next.Prev = n.Prev
	} else if n.Parent != nil {
		n.Parent.LastChild = n.Prev
	}
	n.Parent, n.Next, n.Prev = nil, nil, nil
}

// Walk calls visit for each node of the tree under n, n first, entering and then, for a node
// that can hold others, leaving.
func Walk(n *Node, visit func(node *Node, entering bool)) {
	visit(n, true)
	if !n.isContainer() {
		return
	}
	for child := n.FirstChild; child != nil; child = child.Next {
		Walk(child, visit)
	}
	visit(n, false)
}

// isContainer is a node that can hold others.
func (n *Node) isContainer() bool {
	switch n.Kind {
	case ThematicBreak, CodeBlock, HTMLBlock, Text, SoftBreak, HardBreak, Code, HTMLInline, FootnoteReference:
		return false
	}
	return true
}

func text(literal string) *Node { return &Node{Kind: Text, Literal: literal} }
