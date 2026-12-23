package applets

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/rivo/uniseg"
	"github.com/xiongnemo/nemosh/internal/markdown"
)

// A paragraph's inlines, as styled text: a line for each hard break, wrapped later.
//
// Codex's rules (markdown_render.rs): styles nest, an inner colour over an outer one; a link to
// the web draws its label in the link style, code too, and its destination after it in
// parentheses; and an image is its text. Three things differ, each where Codex's input is a
// model's and mdcat's is a file. A soft break is a space, as GitHub draws it, where Codex keeps
// the model's line, so a file wrapped at 72 columns is wrapped again to the terminal; between two
// wide characters it is nothing, as Chinese has no space to put there. A link that is its own
// label -- <https://x>, or a bare www.x that GitHub's autolinks find -- is drawn once, where
// Codex has no such links and draws both. And <br>, which is how a table cell breaks a line, is
// a line break.

type mdInline struct {
	theme  *mdTheme
	lines  []mdLine
	styles []mdStyle
	links  int
	// soft is a soft break waiting for the text after it, which says whether it is a space.
	soft      bool
	softStyle mdStyle
	last      rune
}

// mdInlines is node's inlines in lines, each span over base.
func mdInlines(theme *mdTheme, node *markdown.Node, base mdStyle) []mdLine {
	b := &mdInline{theme: theme, lines: []mdLine{nil}, styles: []mdStyle{base}}
	b.children(node)
	return b.lines
}

func (b *mdInline) style() mdStyle { return b.styles[len(b.styles)-1] }

func (b *mdInline) add(text string, style mdStyle) {
	if text == "" {
		return
	}
	if b.links > 0 {
		style = style.patch(b.theme.link)
	}
	if b.soft {
		b.soft = false
		next, _ := utf8.DecodeRuneInString(text)
		if !mdWide(b.last) || !mdWide(next) {
			b.append(" ", b.softStyle)
		}
	}
	b.append(text, style)
	b.last, _ = utf8.DecodeLastRuneInString(text)
}

func (b *mdInline) append(text string, style mdStyle) {
	line := &b.lines[len(b.lines)-1]
	if count := len(*line); count > 0 && (*line)[count-1].style == style {
		(*line)[count-1].text += text
		return
	}
	*line = append(*line, mdSpan{text: text, style: style})
}

func (b *mdInline) lineBreak() {
	b.soft = false
	b.lines = append(b.lines, nil)
}

func mdWide(r rune) bool { return r >= 0x1100 && uniseg.StringWidth(string(r)) == 2 }

func (b *mdInline) children(node *markdown.Node) {
	for child := node.FirstChild; child != nil; child = child.Next {
		b.node(child)
	}
}

func (b *mdInline) node(node *markdown.Node) {
	switch node.Kind {
	case markdown.Text:
		b.add(node.Literal, b.style())
	case markdown.SoftBreak:
		b.soft, b.softStyle = true, b.style()
		if b.links > 0 {
			b.softStyle = b.softStyle.patch(b.theme.link)
		}
	case markdown.HardBreak:
		b.lineBreak()
	case markdown.Code:
		b.add(node.Literal, b.style().patch(b.theme.code))
	case markdown.HTMLInline:
		if mdBreakTag(node.Literal) {
			b.lineBreak()
		} else {
			b.add(strings.ReplaceAll(node.Literal, "\n", " "), b.style())
		}
	case markdown.Emphasis:
		b.styled(node, b.theme.emphasis)
	case markdown.Strong:
		b.styled(node, b.theme.strong)
	case markdown.Strikethrough:
		b.styled(node, b.theme.strike)
	case markdown.Link:
		b.link(node)
	case markdown.FootnoteReference:
		b.add("["+strconv.Itoa(node.Footnote)+"]", b.style().patch(b.theme.footnote))
	default:
		b.children(node)
	}
}

func (b *mdInline) styled(node *markdown.Node, style mdStyle) {
	b.styles = append(b.styles, b.style().patch(style))
	b.children(node)
	b.styles = b.styles[:len(b.styles)-1]
}

func (b *mdInline) link(node *markdown.Node) {
	web := mdWebLink(node.Destination)
	if web {
		b.links++
	}
	b.children(node)
	if web {
		b.links--
	}
	if node.Destination == "" || mdOwnLabel(mdPlain(node), node.Destination) {
		return
	}
	base := b.styles[0]
	b.add(" (", base)
	b.add(node.Destination, base.patch(b.theme.link))
	b.add(")", base)
}

func mdWebLink(destination string) bool {
	lower := strings.ToLower(destination)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

// mdOwnLabel is whether a link's label is its destination, as an autolink's is.
func mdOwnLabel(label, destination string) bool {
	return label == destination || "mailto:"+label == destination || "http://"+label == destination
}

// mdPlain is the text of node's inlines, without their styles.
func mdPlain(node *markdown.Node) string {
	var out strings.Builder
	markdown.Walk(node, func(n *markdown.Node, entering bool) {
		if entering && (n.Kind == markdown.Text || n.Kind == markdown.Code) {
			out.WriteString(n.Literal)
		}
	})
	return out.String()
}

func mdBreakTag(html string) bool {
	tag := strings.ToLower(strings.ReplaceAll(html, " ", ""))
	return tag == "<br>" || tag == "<br/>"
}
