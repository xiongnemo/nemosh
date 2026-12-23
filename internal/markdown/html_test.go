package markdown

import (
	"strconv"
	"strings"
)

// renderHTML is the tree as commonmark.js's HTML renderer writes it, with cmark-gfm's tables,
// strikethrough, task lists and tag filter: the form the spec's examples are written in, so
// that this parser can be measured against them. It is a test's, not mdcat's: nothing ships
// HTML. The tag filter is GitHub's, applied with gfm.
func renderHTML(doc *Node, gfm bool) string {
	r := &htmlRenderer{lastOut: "\n", gfm: gfm}
	r.render(doc)
	if r.footnotes > 0 {
		r.lit("</ol>\n</section>\n")
	}
	return r.out.String()
}

type htmlRenderer struct {
	out         strings.Builder
	lastOut     string
	disableTags int
	gfm         bool
	// footnotes is how many footnotes have begun, and written which of them has had its links
	// back to its references written, as cmark-gfm's html.c counts them.
	footnotes, written int
}

func (r *htmlRenderer) raw(html string) {
	if r.gfm {
		html = filterTags(html)
	}
	r.lit(html)
}

func (r *htmlRenderer) lit(s string) {
	r.out.WriteString(s)
	r.lastOut = s
}

func (r *htmlRenderer) cr() {
	if r.lastOut != "\n" {
		r.lit("\n")
	}
}

func (r *htmlRenderer) tag(name string, attrs ...string) {
	if r.disableTags > 0 {
		return
	}
	var b strings.Builder
	b.WriteString("<" + name)
	for i := 0; i+1 < len(attrs); i += 2 {
		b.WriteString(" " + attrs[i] + "=\"" + attrs[i+1] + "\"")
	}
	if len(attrs)%2 == 1 {
		b.WriteString(" /")
	}
	b.WriteString(">")
	r.lit(b.String())
}

func (r *htmlRenderer) render(n *Node) {
	switch n.Kind {
	case Text:
		r.lit(escapeHTML(n.Literal))
	case SoftBreak:
		r.lit("\n")
	case HardBreak:
		r.tag("br", "/")
		r.cr()
	case Code:
		r.tag("code")
		r.lit(escapeHTML(n.Literal))
		r.tag("/code")
	case HTMLInline:
		r.raw(n.Literal)
	case FootnoteReference:
		label := escapeHTML(normalizeURI(n.Definition.Label))
		id := label
		if n.Uses > 1 {
			id += "-" + strconv.Itoa(n.Uses)
		}
		r.lit(`<sup class="footnote-ref"><a href="#fn-` + label + `" id="fnref-` + id + `" data-footnote-ref>` + strconv.Itoa(n.Footnote) + `</a></sup>`)
	case HTMLBlock:
		r.cr()
		r.raw(n.Literal)
		r.cr()
	case ThematicBreak:
		r.cr()
		r.tag("hr", "/")
		r.cr()
	case CodeBlock:
		var attrs []string
		if words := strings.Fields(n.Info); len(words) > 0 {
			attrs = []string{"class", "language-" + escapeHTML(words[0])}
		}
		r.cr()
		r.tag("pre")
		r.tag("code", attrs...)
		r.lit(escapeHTML(n.Literal))
		r.tag("/code")
		r.tag("/pre")
		r.cr()
	case Image:
		if r.disableTags == 0 {
			r.lit(`<img src="` + escapeHTML(normalizeURI(n.Destination)) + `" alt="`)
		}
		r.disableTags++
		r.children(n)
		r.disableTags--
		if r.disableTags == 0 {
			if n.Title != "" {
				r.lit(`" title="` + escapeHTML(n.Title))
			}
			r.lit(`" />`)
		}
	default:
		r.container(n)
	}
}

func (r *htmlRenderer) children(n *Node) {
	for child := n.FirstChild; child != nil; child = child.Next {
		r.render(child)
	}
}

func (r *htmlRenderer) container(n *Node) {
	switch n.Kind {
	case Document:
		r.children(n)
	case Paragraph:
		if grand := n.Parent.Parent; grand != nil && grand.Kind == List && grand.List.Tight {
			r.taskBox(n)
			r.children(n)
			return
		}
		r.cr()
		r.tag("p")
		r.taskBox(n)
		r.children(n)
		if n.Parent.Kind == FootnoteDefinition && n.Next == nil {
			r.lit(" ")
			r.backrefs(n.Parent)
		}
		r.tag("/p")
		r.cr()
	case FootnoteDefinition:
		// Each newline goes out alone, so that cr knows the line has ended, as cmark's, which
		// looks at the last byte written, does.
		if r.footnotes == 0 {
			r.lit("<section class=\"footnotes\" data-footnotes>\n<ol>")
			r.lit("\n")
		}
		r.footnotes++
		r.lit(`<li id="fn-` + escapeHTML(normalizeURI(n.Label)) + `">`)
		r.lit("\n")
		r.children(n)
		if r.backrefs(n) {
			r.lit("\n")
		}
		r.lit("</li>")
		r.lit("\n")
	case Heading:
		r.cr()
		r.tag("h" + strconv.Itoa(n.Level))
		r.children(n)
		r.tag("/h" + strconv.Itoa(n.Level))
		r.cr()
	case BlockQuote:
		r.cr()
		r.tag("blockquote")
		r.cr()
		r.children(n)
		r.cr()
		r.tag("/blockquote")
		r.cr()
	case List:
		name := "ul"
		var attrs []string
		if n.List.Ordered {
			name = "ol"
			if n.List.Start != 1 {
				attrs = []string{"start", strconv.Itoa(n.List.Start)}
			}
		}
		r.cr()
		r.tag(name, attrs...)
		r.cr()
		r.children(n)
		r.cr()
		r.tag("/" + name)
		r.cr()
	case Item:
		r.tag("li")
		if n.FirstChild == nil {
			r.taskBoxFor(n)
		}
		r.children(n)
		r.tag("/li")
		r.cr()
	case Emphasis, Strong, Strikethrough:
		name := map[Kind]string{Emphasis: "em", Strong: "strong", Strikethrough: "del"}[n.Kind]
		r.tag(name)
		r.children(n)
		r.tag("/" + name)
	case Link:
		attrs := []string{"href", escapeHTML(normalizeURI(n.Destination))}
		if n.Title != "" {
			attrs = append(attrs, "title", escapeHTML(n.Title))
		}
		r.tag("a", attrs...)
		r.children(n)
		r.tag("/a")
	case Table:
		r.table(n)
	}
}

// backrefs writes a footnote's links back to its references, once: after its last paragraph's
// text, or after the footnote when it does not end in one.
func (r *htmlRenderer) backrefs(definition *Node) bool {
	if r.written >= r.footnotes {
		return false
	}
	r.written = r.footnotes
	label, number := escapeHTML(normalizeURI(definition.Label)), strconv.Itoa(r.footnotes)
	r.lit(`<a href="#fnref-` + label + `" class="footnote-backref" data-footnote-backref data-footnote-backref-idx="` + number + `" aria-label="Back to reference ` + number + `">↩</a>`)
	for use := 2; use <= definition.Uses; use++ {
		index := number + "-" + strconv.Itoa(use)
		r.lit(` <a href="#fnref-` + label + "-" + strconv.Itoa(use) + `" class="footnote-backref" data-footnote-backref data-footnote-backref-idx="` + index + `" aria-label="Back to reference ` + index + `">↩<sup class="footnote-ref">` + strconv.Itoa(use) + `</sup></a>`)
	}
	return true
}

// taskBox is the checkbox of a task item, before its first paragraph's text.
func (r *htmlRenderer) taskBox(paragraph *Node) {
	if item := paragraph.Parent; item.Kind == Item && item.FirstChild == paragraph {
		r.taskBoxFor(item)
	}
}

func (r *htmlRenderer) taskBoxFor(item *Node) {
	switch item.Task {
	case TaskOpen:
		r.lit(`<input disabled="" type="checkbox"> `)
	case TaskDone:
		r.lit(`<input checked="" disabled="" type="checkbox"> `)
	}
}

func (r *htmlRenderer) table(n *Node) {
	r.cr()
	r.tag("table")
	r.cr()
	body := false
	for row := n.FirstChild; row != nil; row = row.Next {
		cell := "td"
		if row.Header {
			cell = "th"
			r.tag("thead")
			r.cr()
		} else if !body {
			body = true
			r.tag("tbody")
			r.cr()
		}
		r.tag("tr")
		r.cr()
		column := 0
		for c := row.FirstChild; c != nil; c = c.Next {
			var attrs []string
			if align := n.Align[column]; align != AlignNone {
				attrs = []string{"align", [...]string{"", "left", "center", "right"}[align]}
			}
			r.tag(cell, attrs...)
			r.children(c)
			r.tag("/" + cell)
			r.cr()
			column++
		}
		r.tag("/tr")
		r.cr()
		if row.Header {
			r.tag("/thead")
			r.cr()
		}
	}
	if body {
		r.tag("/tbody")
		r.cr()
	}
	r.tag("/table")
	r.cr()
}

func escapeHTML(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

// normalizeURI percent-encodes what a URL may not hold as it is, as commonmark.js's mdurl
// does, a %XX already there kept.
func normalizeURI(uri string) string {
	const safe = ";/?:@&=+$,-_.!~*'()#"
	var out strings.Builder
	for i := 0; i < len(uri); i++ {
		c := uri[i]
		switch {
		case c == '%' && i+2 < len(uri) && hexDigit(uri[i+1]) >= 0 && hexDigit(uri[i+2]) >= 0:
			out.WriteString(uri[i : i+3])
			i += 2
		case isAlnum(c) || strings.IndexByte(safe, c) >= 0:
			out.WriteByte(c)
		default:
			out.WriteString("%" + strings.ToUpper(strconv.FormatInt(int64(c)|0x100, 16)[1:]))
		}
	}
	return out.String()
}

// filterTags is GitHub's tag filter: the < of a tag that would change how a page around it is
// read is &lt;.
func filterTags(html string) string {
	var out strings.Builder
	for i := 0; i < len(html); i++ {
		if html[i] == '<' && filteredTag(html[i+1:]) {
			out.WriteString("&lt;")
			continue
		}
		out.WriteByte(html[i])
	}
	return out.String()
}

func filteredTag(s string) bool {
	s = strings.TrimPrefix(s, "/")
	for _, name := range [...]string{"title", "textarea", "style", "xmp", "iframe", "noembed", "noframes", "script", "plaintext"} {
		if len(s) >= len(name) && strings.EqualFold(s[:len(name)], name) {
			rest := s[len(name):]
			if rest == "" || strings.IndexByte(" \t\n>", rest[0]) >= 0 || strings.HasPrefix(rest, "/>") {
				return true
			}
		}
	}
	return false
}
