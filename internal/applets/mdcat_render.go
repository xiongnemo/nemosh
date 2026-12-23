package applets

import (
	"fmt"
	"strings"

	"github.com/xiongnemo/nemosh/internal/markdown"
)

// Laying the blocks out, as Codex's Writer does (markdown_render.rs), from the parsed tree rather
// than from pulldown-cmark's events. Each container a line is inside gives it a prefix: a quote
// "> ", an item the indent of its marker, and the first line of an item the marker itself. A list
// item's marker is absolute rather than added to its parent's, four columns a level, so the
// prefix is the innermost list's and every quote's. Blocks are set apart by an empty line, but
// a block that begins an item goes on the marker's line, and the items of a list are together
// unless the one before took more than a line.

type mdIndent struct {
	prefix mdLine
	marker mdLine
	list   bool
	quote  bool
}

type mdRenderer struct {
	theme *mdTheme
	width int
	lines []mdLine
	stack []mdIndent
	// pending is that the next line is an item's first, and carries its marker.
	pending bool
	// blank is that a block has ended, and the next begins after an empty line.
	blank bool
	depth int
}

// renderMarkdown is source laid out width columns wide, or unwrapped for a width of 0.
func renderMarkdown(source string, theme *mdTheme, width int) []mdLine {
	r := &mdRenderer{theme: theme, width: width}
	r.blocks(markdown.Parse(source))
	return r.lines
}

func (r *mdRenderer) blocks(parent *markdown.Node) {
	for node := parent.FirstChild; node != nil; node = node.Next {
		r.block(node)
	}
}

func (r *mdRenderer) block(node *markdown.Node) {
	switch node.Kind {
	case markdown.Paragraph:
		r.separate()
		r.inlines(node, mdStyle{}, nil)
		// A tight item's text is not a paragraph to Codex's parser, and nothing after it is set
		// apart from it.
		r.blank = node.Parent.Kind != markdown.Item || !node.Parent.Parent.List.Tight
	case markdown.Heading:
		r.separate()
		style := r.theme.heading[node.Level-1]
		r.inlines(node, style, mdLine{{text: strings.Repeat("#", node.Level) + " ", style: style}})
		r.blank = true
	case markdown.ThematicBreak:
		if len(r.lines) > 0 {
			r.emptyLine()
		}
		r.emit(mdLine{{text: "———"}}, false)
		r.blank = true
	case markdown.CodeBlock:
		r.code(node)
	case markdown.HTMLBlock:
		r.separate()
		for _, line := range strings.Split(node.Literal, "\n") {
			r.emit(mdLine{{text: line}}, true)
		}
		r.blank = true
	case markdown.BlockQuote:
		r.separate()
		r.stack = append(r.stack, mdIndent{prefix: mdLine{{text: "> "}}, quote: true})
		r.blocks(node)
		r.stack = r.stack[:len(r.stack)-1]
		r.blank = true
	case markdown.List:
		r.list(node)
	case markdown.Table:
		r.table(node)
	}
}

func (r *mdRenderer) separate() {
	if r.blank {
		r.emptyLine()
		r.blank = false
	}
}

// emptyLine sets two blocks apart: an empty line, with the quotes' marks if it is in one. Not
// before an item's first line, which has its marker to show.
func (r *mdRenderer) emptyLine() {
	if r.pending {
		return
	}
	var line mdLine
	for _, indent := range r.stack {
		if indent.quote {
			line = r.prefix(false)
			break
		}
	}
	r.push(line)
}

// prefix is what goes before a line here: before an item's first, with pending, its marker.
// Codex's prefix_spans.
func (r *mdRenderer) prefix(pending bool) mdLine {
	lastMarker, lastList := -1, -1
	for index, indent := range r.stack {
		if indent.list {
			lastList, lastMarker = index, index
		}
	}
	if !pending {
		lastMarker = -1
	}
	var out mdLine
	for index, indent := range r.stack {
		switch {
		case index == lastMarker:
			out = append(out, indent.marker...)
		case indent.list && index != lastList:
		case indent.list && lastMarker >= 0:
		default:
			out = append(out, indent.prefix...)
		}
	}
	return out
}

// emit lays out a line of content in the containers it is in, wrapped or not.
func (r *mdRenderer) emit(content mdLine, wrap bool) {
	first, rest := r.prefix(r.pending), r.prefix(false)
	r.pending = false
	width := r.width
	if !wrap {
		width = 0
	}
	for _, line := range mdWrap(content, width, first, rest) {
		r.push(line)
	}
}

// push adds a finished line, in the quote's colour if it is in one.
func (r *mdRenderer) push(line mdLine) {
	for _, indent := range r.stack {
		if indent.quote {
			for index := range line {
				line[index].style = r.theme.quote.patch(line[index].style)
			}
			break
		}
	}
	r.lines = append(r.lines, line.trimRight())
}

func (r *mdRenderer) inlines(node *markdown.Node, base mdStyle, lead mdLine) {
	for index, line := range mdInlines(r.theme, node, base) {
		if index == 0 && lead != nil {
			line = append(lead, line...)
		}
		r.emit(line, true)
	}
}

func (r *mdRenderer) code(node *markdown.Node) {
	if len(r.lines) > 0 && !r.pending {
		r.emptyLine()
	}
	indent := mdLine{}
	if !node.Fenced {
		indent = mdLine{{text: "    "}}
	}
	r.stack = append(r.stack, mdIndent{prefix: indent})
	for _, line := range mdCodeLines(r.theme, node) {
		r.emit(line, false)
	}
	r.stack = r.stack[:len(r.stack)-1]
	r.blank = true
}

func (r *mdRenderer) list(node *markdown.Node) {
	if r.depth == 0 {
		r.separate()
	}
	r.depth++
	number, multiline := node.List.Start, false
	for item := node.FirstChild; item != nil; item = item.Next {
		if multiline {
			r.emptyLine()
		}
		start := len(r.lines)
		r.item(item, node.List.Ordered, number)
		number++
		multiline = len(r.lines)-start > 1
	}
	r.depth--
	r.blank = true
}

func (r *mdRenderer) item(item *markdown.Node, ordered bool, number int) {
	width := r.depth*4 - 3
	marker := mdSpan{text: strings.Repeat(" ", width-1) + "• ", style: r.theme.bullet}
	if ordered {
		marker = mdSpan{text: fmt.Sprintf("%*d. ", width, number), style: r.theme.ordered}
	}
	switch item.Task {
	case markdown.TaskOpen:
		marker.text = strings.TrimSuffix(marker.text, "• ") + "☐ "
	case markdown.TaskDone:
		marker.text = strings.TrimSuffix(marker.text, "• ") + "☑ "
	}
	markerLine := mdLine{marker}
	r.stack = append(r.stack, mdIndent{prefix: mdLine{{text: strings.Repeat(" ", markerLine.width())}}, marker: markerLine, list: true})
	r.pending, r.blank = true, false
	if item.FirstChild != nil && item.FirstChild.Kind == markdown.List {
		// A list that begins an item starts on the line after the item's marker.
		r.emit(nil, false)
	}
	r.blocks(item)
	if r.pending {
		r.emit(nil, false)
	}
	r.stack = r.stack[:len(r.stack)-1]
	r.pending = false
}
