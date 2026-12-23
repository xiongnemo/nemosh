package applets

import (
	"bufio"
	"io"
	"strconv"
	"strings"

	"github.com/rivo/uniseg"
	"github.com/xiongnemo/nemosh/internal/markdown"
)

// mdcat's styles, and the two palettes they are drawn from.
//
// The palettes are Codex's: its TUI takes each Markdown element's colour from the syntax theme
// by TextMate scope, a level-one heading from markup.heading.1.markdown and so on
// (codex-rs/tui/src/markdown_render.rs, MarkdownStyles::for_theme), and its default themes are
// Catppuccin's -- Mocha on a dark terminal and Latte on a light one. The scopes were read once
// and the colours they resolve to are written here, so nothing is parsed at run time. Codex
// tells the two apart by asking the terminal for its background; mdcat is told, with --theme,
// and takes the dark one otherwise.

// mdStyle is how a run of text is drawn: a foreground, as SGR parameters, and attributes.
type mdStyle struct {
	fg    string
	attrs mdAttr
}

type mdAttr uint8

const (
	mdBold mdAttr = 1 << iota
	mdDim
	mdItalic
	mdUnderline
	mdStrike
)

// patch is s with over drawn on it, as ratatui's Style::patch: over's colour if it has one, and
// both one's attributes.
func (s mdStyle) patch(over mdStyle) mdStyle {
	if over.fg != "" {
		s.fg = over.fg
	}
	s.attrs |= over.attrs
	return s
}

func (s mdStyle) with(attrs mdAttr) mdStyle { s.attrs |= attrs; return s }

// sgr is the sequence that draws s from nothing: a reset, then what s has.
func (s mdStyle) sgr() string {
	var out strings.Builder
	out.WriteString("\x1b[0")
	for index, code := range [...]string{"1", "2", "3", "4", "9"} {
		if s.attrs&(1<<index) != 0 {
			out.WriteString(";" + code)
		}
	}
	if s.fg != "" {
		out.WriteString(";" + s.fg)
	}
	out.WriteString("m")
	return out.String()
}

type mdSpan struct {
	text  string
	style mdStyle
}

// mdLine is a line of output, or of a paragraph before it is wrapped.
type mdLine []mdSpan

func (l mdLine) width() int {
	total := 0
	for _, span := range l {
		total += uniseg.StringWidth(span.text)
	}
	return total
}

func (l mdLine) text() string {
	var out strings.Builder
	for _, span := range l {
		out.WriteString(span.text)
	}
	return out.String()
}

// trimRight is l without the spaces it ends in, unless they are drawn: underlined or struck.
func (l mdLine) trimRight() mdLine {
	for len(l) > 0 {
		last := l[len(l)-1]
		if last.style.attrs&(mdUnderline|mdStrike) != 0 {
			break
		}
		trimmed := strings.TrimRight(last.text, " ")
		if trimmed != "" {
			l[len(l)-1].text = trimmed
			break
		}
		l = l[:len(l)-1]
	}
	return l
}

// writeMdLines writes lines, in colour or as text. A style is set where it changes and every
// line that ends in one is reset, so a pager that draws a line at a time draws each rightly.
func writeMdLines(out io.Writer, lines []mdLine, colour bool) error {
	writer := bufio.NewWriter(out)
	for _, line := range lines {
		current := mdStyle{}
		for _, span := range line {
			if colour && span.style != current {
				writer.WriteString(span.style.sgr())
				current = span.style
			}
			writer.WriteString(span.text)
		}
		if current != (mdStyle{}) {
			writer.WriteString("\x1b[0m")
		}
		writer.WriteByte('\n')
	}
	return writer.Flush()
}

type mdTheme struct {
	heading                        [6]mdStyle
	code, emphasis, strong, strike mdStyle
	ordered, bullet, link, quote   mdStyle
	tableHeader, separator         mdStyle
	footnote                       mdStyle
	alert                          [markdown.AlertCaution + 1]mdStyle
	syntax                         [groupSymbol + 1]mdStyle
}

// mdColour is the SGR foreground for a colour written #rrggbb.
func mdColour(hex string) mdStyle {
	value, _ := strconv.ParseUint(hex[1:], 16, 32)
	return mdStyle{fg: "38;2;" + strconv.Itoa(int(value>>16)) + ";" + strconv.Itoa(int(value>>8&0xff)) + ";" + strconv.Itoa(int(value&0xff))}
}

// mdcatTheme is Catppuccin Mocha's colours, or with light Latte's, in the places Codex puts them.
// The ordered marker is the terminal's light blue in both, as Codex's is where the theme gives
// numbered lists no colour of their own, and the table's rules are dim, as Codex's are when it
// cannot tell the terminal's colours.
func mdcatTheme(light bool) *mdTheme {
	// red, peach, yellow, green, teal, blue, pink, mauve, overlay2
	palette := [...]string{"#f38ba8", "#fab387", "#f9e2af", "#a6e3a1", "#94e2d5", "#89b4fa", "#f5c2e7", "#cba6f7", "#9399b2"}
	if light {
		palette = [...]string{"#d20f39", "#fe640b", "#df8e1d", "#40a02b", "#179299", "#1e66f5", "#ea76cb", "#8839ef", "#7c7f93"}
	}
	red, peach, yellow := mdColour(palette[0]), mdColour(palette[1]), mdColour(palette[2])
	theme := &mdTheme{
		heading:     [6]mdStyle{red.with(mdBold | mdUnderline), peach.with(mdBold), yellow.with(mdBold | mdItalic), yellow.with(mdItalic), yellow.with(mdItalic), yellow.with(mdItalic)},
		code:        mdColour(palette[3]),
		emphasis:    red.with(mdItalic),
		strong:      red.with(mdBold),
		strike:      mdStyle{attrs: mdStrike},
		ordered:     mdStyle{fg: "94"},
		bullet:      mdColour(palette[4]),
		link:        mdColour(palette[5]).with(mdUnderline),
		quote:       mdColour(palette[6]),
		tableHeader: yellow.with(mdBold),
		separator:   mdStyle{attrs: mdDim},
		footnote:    mdColour(palette[5]),
	}
	// Codex draws no alert; these are the colours GitHub gives each, blue, green, purple, amber
	// and red, as the palette has them.
	theme.alert = [markdown.AlertCaution + 1]mdStyle{
		markdown.AlertNote:      mdColour(palette[5]),
		markdown.AlertTip:       mdColour(palette[3]),
		markdown.AlertImportant: mdColour(palette[7]),
		markdown.AlertWarning:   yellow,
		markdown.AlertCaution:   red,
	}
	// The highlighter's groups, as Catppuccin colours their scopes: comment, string, keyword,
	// constant.numeric, entity.name.type and punctuation.
	theme.syntax = [groupSymbol + 1]mdStyle{
		groupComment: mdColour(palette[8]).with(mdItalic),
		groupString:  mdColour(palette[3]),
		groupKeyword: mdColour(palette[7]),
		groupNumber:  peach,
		groupType:    yellow.with(mdItalic),
		groupSymbol:  mdColour(palette[8]),
	}
	return theme
}
