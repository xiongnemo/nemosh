package markdown

import (
	"strings"
	"testing"
	"time"
)

// What the spec's examples do not reach: the one departure from the spec, the table rules the
// GitHub spec leaves to cmark-gfm, and input shaped to make a parser quadratic.

func gfmHTML(source string) string { return renderHTML(Parse(source), true) }

// A CJK character beside a run of * counts as the space or punctuation the flanking rules ask
// for on the side away from the emphasis, so bold Chinese that ends in punctuation is bold.
func TestCJKEmphasis(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ source, want string }{
		{"**需要你决定：**后面", "<p><strong>需要你决定：</strong>后面</p>\n"},
		{"这是**“引号”**的", "<p>这是<strong>“引号”</strong>的</p>\n"},
		{"中文**粗体**中文", "<p>中文<strong>粗体</strong>中文</p>\n"},
		{"*强调。*然后", "<p><em>强调。</em>然后</p>\n"},
		{"~~删除：~~保留", "<p><del>删除：</del>保留</p>\n"},
		{"「**重要**」と", "<p>「<strong>重要</strong>」と</p>\n"},
		// The spec's own cases are where they were: no CJK character, no change.
		{`a**"foo"**`, "<p>a**&quot;foo&quot;**</p>\n"},
		{`**foo "*bar*" foo**`, "<p><strong>foo &quot;<em>bar</em>&quot; foo</strong></p>\n"},
	} {
		if got := gfmHTML(test.source); got != test.want {
			t.Errorf("%q gave %q, want %q", test.source, got, test.want)
		}
	}
}

func TestTables(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ source, want string }{
		// A header with no rows has no tbody.
		{"| a | b |\n| - | :-: |\n", "<table>\n<thead>\n<tr>\n<th>a</th>\n<th align=\"center\">b</th>\n</tr>\n</thead>\n</table>\n"},
		// A pipe splits a code span too, unless escaped, and the escape goes.
		{"| `a\\|b` | c |\n|---|---|\n| d | e |\n", "<table>\n<thead>\n<tr>\n<th><code>a|b</code></th>\n<th>c</th>\n</tr>\n</thead>\n<tbody>\n<tr>\n<td>d</td>\n<td>e</td>\n</tr>\n</tbody>\n</table>\n"},
		// The header is the paragraph's last line; the lines before it stay a paragraph.
		{"intro\n| a |\n| - |\n| 1 |\n", "<p>intro</p>\n<table>\n<thead>\n<tr>\n<th>a</th>\n</tr>\n</thead>\n<tbody>\n<tr>\n<td>1</td>\n</tr>\n</tbody>\n</table>\n"},
		// Neither line has a pipe: a paragraph, where cmark-gfm would see a table.
		{"a\n:-\n", "<p>a\n:-</p>\n"},
		// A header and delimiter row that disagree on the count are no table.
		{"| a | b |\n| - |\n", "<p>| a | b |\n| - |</p>\n"},
	} {
		if got := gfmHTML(test.source); got != test.want {
			t.Errorf("%q gave\n%s\nwant\n%s", test.source, got, test.want)
		}
	}
	// A row written with a pipe at either end is Piped; a paragraph's line run on into the table
	// is not, which is what mdcat draws as text after the table.
	doc := Parse("| a | b |\n|---|---|\n| 1 | 2 |\nloose line\n")
	table := doc.FirstChild
	if table.Kind != Table || !table.FirstChild.Piped || !table.FirstChild.Next.Piped || table.LastChild.Piped {
		t.Fatalf("rows: %v %v %v", table.FirstChild.Piped, table.FirstChild.Next.Piped, table.LastChild.Piped)
	}
}

func TestTaskItems(t *testing.T) {
	t.Parallel()
	doc := Parse("- [ ] open\n- [x] done\n- [X] done too\n- [y] not one\n- [ ]tight\n")
	want := []Task{TaskOpen, TaskDone, TaskDone, TaskNone, TaskNone}
	index := 0
	for item := doc.FirstChild.FirstChild; item != nil; item = item.Next {
		if item.Task != want[index] {
			t.Errorf("item %d: task %d, want %d", index, item.Task, want[index])
		}
		index++
	}
	if got := doc.FirstChild.FirstChild.FirstChild.FirstChild.Literal; got != "open" {
		t.Errorf("the marker stayed in the text: %q", got)
	}
}

func TestAutolinkProtocols(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ source, want string }{
		{"mailto:foo@bar.baz", `<p><a href="mailto:foo@bar.baz">mailto:foo@bar.baz</a></p>` + "\n"},
		{"mailto:a.b-c_d@a.b.", `<p><a href="mailto:a.b-c_d@a.b">mailto:a.b-c_d@a.b</a>.</p>` + "\n"},
		{"mailto:a.b-c_d@a.b-", "<p>mailto:a.b-c_d@a.b-</p>\n"},
		{"xmpp:foo@bar.baz/txt@bin.com", `<p><a href="xmpp:foo@bar.baz/txt@bin.com">xmpp:foo@bar.baz/txt@bin.com</a></p>` + "\n"},
		{"xmpp:foo@bar.baz/txt/bin", `<p><a href="xmpp:foo@bar.baz/txt">xmpp:foo@bar.baz/txt</a>/bin</p>` + "\n"},
		{"see http://localhost:8080/x.", `<p>see <a href="http://localhost:8080/x">http://localhost:8080/x</a>.</p>` + "\n"},
		{"**www.example.com**", `<p><strong><a href="http://www.example.com">www.example.com</a></strong></p>` + "\n"},
		{"[www.example.com](/x)", `<p><a href="/x">www.example.com</a></p>` + "\n"},
	} {
		if got := gfmHTML(test.source); got != test.want {
			t.Errorf("%q gave %q, want %q", test.source, got, test.want)
		}
	}
}

// GitHub's alerts, each case as GitHub's own renderer (POST /markdown, mode gfm) drew it on
// 2026-12-23: only a blockquote at the top of the document, [!TYPE] of five types in any case
// as the whole of its first line, and something after it. The marker is the text the inlines
// make, so an escaped bracket is one and a link or bold is not.
func TestAlerts(t *testing.T) {
	t.Parallel()
	quote := func(inner string) string { return "<blockquote>\n" + inner + "</blockquote>\n" }
	for _, test := range []struct {
		source string
		alert  Alert
		want   string
	}{
		{"> [!NOTE]\n> text", AlertNote, quote("<p>text</p>\n")},
		{"> [!note]\n> text", AlertNote, quote("<p>text</p>\n")},
		{"> [!Warning]\n> text", AlertWarning, quote("<p>text</p>\n")},
		{"> [!TIP]\n> a", AlertTip, quote("<p>a</p>\n")},
		{"> [!IMPORTANT]\n> a", AlertImportant, quote("<p>a</p>\n")},
		{"> [!CAUTION]\n> a", AlertCaution, quote("<p>a</p>\n")},
		{"> [!NOTE]\n>\n> text", AlertNote, quote("<p>text</p>\n")},
		{"> [!NOTE]\n> # heading", AlertNote, quote("<h1>heading</h1>\n")},
		{"> [!NOTE]\nlazy", AlertNote, quote("<p>lazy</p>\n")},
		{"> [!NOTE]   \n> text", AlertNote, quote("<p>text</p>\n")},
		{"> [!NOTE]\\\n> text", AlertNote, quote("<p>text</p>\n")},
		{"> \\[!NOTE]\n> text", AlertNote, quote("<p>text</p>\n")},
		{"   > [!NOTE]\n   > text", AlertNote, quote("<p>text</p>\n")},
		{"> [!NOTE] text on same line", AlertNone, quote("<p>[!NOTE] text on same line</p>\n")},
		{"> [!NOTE]", AlertNone, quote("<p>[!NOTE]</p>\n")},
		{"> [!FOO]\n> text", AlertNone, quote("<p>[!FOO]\ntext</p>\n")},
		{"> [! NOTE]\n> text", AlertNone, quote("<p>[! NOTE]\ntext</p>\n")},
		{"> **[!NOTE]**\n> text", AlertNone, quote("<p><strong>[!NOTE]</strong>\ntext</p>\n")},
		{"> text\n>\n> [!NOTE]\n> more", AlertNone, quote("<p>text</p>\n<p>[!NOTE]\nmore</p>\n")},
		{"[!NOTE]: /url\n\n> [!NOTE]\n> text", AlertNone, quote("<p><a href=\"/url\">!NOTE</a>\ntext</p>\n")},
		{"- > [!NOTE]\n  > text", AlertNone, "<ul>\n<li>\n" + quote("<p>[!NOTE]\ntext</p>\n") + "</li>\n</ul>\n"},
		{"> > [!NOTE]\n> > text", AlertNone, quote(quote("<p>[!NOTE]\ntext</p>\n"))},
	} {
		doc := Parse(test.source)
		got := AlertNone
		Walk(doc, func(n *Node, entering bool) {
			if entering && n.Kind == BlockQuote && n.Alert != AlertNone {
				got = n.Alert
			}
		})
		if html := renderHTML(doc, true); got != test.alert || html != test.want {
			t.Errorf("%q: alert %d, want %d; gave\n%swant\n%s", test.source, got, test.alert, html, test.want)
		}
	}
}

// Footnotes where cmark-gfm's tests do not go, each as GitHub's renderer drew it on 2026-12-23
// (its ids carry a hash, which cmark-gfm's do not; what is a footnote and what text is left
// are the same). A label is the reference's text with escapes and entities decoded, up to an
// inline that is not text; a line of spaces ends a footnote; a definition in a quote leaves it.
func TestFootnotes(t *testing.T) {
	t.Parallel()
	ref := func(label string) string {
		return `<sup class="footnote-ref"><a href="#fn-` + label + `" id="fnref-` + label + `" data-footnote-ref>1</a></sup>`
	}
	notes := func(label, body string) string {
		return "<section class=\"footnotes\" data-footnotes>\n<ol>\n<li id=\"fn-" + label + "\">\n<p>" + body +
			` <a href="#fnref-` + label + `" class="footnote-backref" data-footnote-backref data-footnote-backref-idx="1" aria-label="Back to reference 1">↩</a>` +
			"</p>\n</li>\n</ol>\n</section>\n"
	}
	for _, test := range []struct{ source, want string }{
		{"x[^a\\_b]\n\n[^a\\_b]: note", "<p>x[^a_b]</p>\n"},
		{"x[^a&#95;b]\n\n[^a_b]: note", "<p>x" + ref("a_b") + "</p>\n" + notes("a_b", "note")},
		{"x[^a`c`b]\n\n[^a`c`b]: note", "<p>x[^a]</p>\n"},
		{"x[^a*b*c]\n\n[^a*b*c]: note", "<p>x" + ref("a*b*c") + "</p>\n" + notes("a*b*c", "note")},
		{"text![^1]\n\n[^1]: n", "<p>text!" + ref("1") + "</p>\n" + notes("1", "n")},
		{"x[^ foo]\n\n[^foo]: note", "<p>x" + ref("foo") + "</p>\n" + notes("foo", "note")},
		{"x[^FOO]\n\n[^foo]: note", "<p>x" + ref("foo") + "</p>\n" + notes("foo", "note")},
		{"x[^1]\n\n[^1]: a\n  \n    b", "<p>x" + ref("1") + "</p>\n<pre><code>b\n</code></pre>\n" + notes("1", "a")},
		{"x[^1]\n\n> [^1]: in a quote", "<p>x" + ref("1") + "</p>\n<blockquote>\n</blockquote>\n" + notes("1", "in a quote")},
		{"x[^1]\n\n[^1]: first\n\n[^1]: second", "<p>x" + ref("1") + "</p>\n" + notes("1", "first")},
		{"Hello[^\"><script>alert(1)</script>]\n\n[^\"><script>alert(1)</script>]: pwned", "<p>Hello[^&quot;&gt;]</p>\n"},
	} {
		if got := gfmHTML(test.source); got != test.want {
			t.Errorf("%q gave\n%swant\n%s", test.source, got, test.want)
		}
	}
}

// Inputs that make a naive parser quadratic, from commonmark.js's pathological tests, each
// expected in well under a second at this size; a quadratic one takes minutes.
func TestPathologicalInput(t *testing.T) {
	t.Parallel()
	const n = 30000
	for name, source := range map[string]string{
		"nested brackets":     strings.Repeat("[", n) + "a" + strings.Repeat("]", n),
		"unclosed brackets":   strings.Repeat("[a", n),
		"unclosed emphasis":   strings.Repeat("*a ", n),
		"alternating":         strings.Repeat("*a_", n),
		"openers and closers": strings.Repeat("a**b", n) + strings.Repeat("c* ", n),
		"nested quotes":       strings.Repeat(">", n) + " a",
		"nested lists":        strings.Repeat("- ", 2000) + "a",
		"backticks":           strings.Repeat("`a``", n),
		"link definitions":    strings.Repeat("[a]: /b\n", n) + strings.Repeat("[a] ", n),
		"table rows":          "| a | b |\n|---|---|\n" + strings.Repeat("| 1 | 2 |\n", n),
		"footnote references": strings.Repeat("[^a] ", n) + "\n\n[^a]: b",
		"unknown footnotes":   strings.Repeat("[^a] ", n),
		"footnotes":           strings.Repeat("[^a]: b\n", n) + "[^a]",
		"alerts":              strings.Repeat("> [!NOTE]\n> a\n\n", n),
	} {
		start := time.Now()
		Parse(source)
		if elapsed := time.Since(start); elapsed > 10*time.Second {
			t.Errorf("%s took %v", name, elapsed)
		}
	}
}
