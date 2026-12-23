package applets

import (
	"strings"

	"github.com/xiongnemo/nemosh/internal/markdown"
)

// A code block's lines, highlighted where the language is one the editor's highlighter knows.
//
// Codex highlights with syntect in the same theme as the rest; mdcat has the editor's eleven
// languages (highlight_syntax.go), coloured by group as Catppuccin colours the scopes the groups
// stand for. The language is the info string's first word, as Codex takes it, looked up as the
// highlighter's own name for it or as a file of that extension: `go`, `python` and `py`, `sh`,
// `bash` and `shell`, `json`, `yaml` and `yml`. Code without a language, or in one the
// highlighter has no rules for, is drawn as it is. Neither is ever wrapped.

func mdCodeLines(theme *mdTheme, node *markdown.Node) []mdLine {
	text := strings.TrimSuffix(node.Literal, "\n")
	if text == "" && node.Literal == "" {
		return nil
	}
	lines := strings.Split(text, "\n")
	syntax := mdSyntaxFor(node.Info)
	spans := highlightBuffer(syntax, lines)
	out := make([]mdLine, len(lines))
	for index, line := range lines {
		if index >= len(spans) || len(spans[index]) == 0 {
			out[index] = mdLine{{text: line}}
			continue
		}
		var styled mdLine
		at := 0
		for _, span := range spans[index] {
			if span.start > at {
				styled = append(styled, mdSpan{text: line[at:span.start]})
			}
			styled = append(styled, mdSpan{text: line[span.start:span.end], style: theme.syntax[span.group]})
			at = span.end
		}
		if at < len(line) {
			styled = append(styled, mdSpan{text: line[at:]})
		}
		out[index] = styled
	}
	return out
}

func mdSyntaxFor(info string) *highlightSyntax {
	words := strings.FieldsFunc(info, func(r rune) bool { return r == ' ' || r == '\t' || r == ',' || r == '{' })
	if len(words) == 0 {
		return nil
	}
	language := strings.ToLower(words[0])
	switch language {
	case "golang":
		language = "go"
	case "python3":
		language = "py"
	}
	for _, syntax := range highlightSyntaxList() {
		if syntax.name == language {
			return syntax
		}
	}
	return highlightSyntaxFor("code." + language)
}
