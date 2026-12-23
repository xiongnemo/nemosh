package applets

import (
	"strings"

	"github.com/rivo/uniseg"
	"github.com/xiongnemo/nemosh/internal/markdown"
)

// A table's rows drawn: in the grid, as records, or, for one with no rows that will not fit, as
// the pipes it was written in. Codex's render_table_row, table_key_value.rs and
// render_table_pipe_fallback.

// mdWrapCell is a cell's lines wrapped to width, one empty line for an empty cell.
func mdWrapCell(cell mdCell, width int) []mdLine {
	var out []mdLine
	for _, line := range cell {
		out = append(out, mdWrap(line, max(width, 1), nil, nil)...)
	}
	if len(out) == 0 {
		out = []mdLine{nil}
	}
	return out
}

// mdTableRow is one row of the grid, as many lines as its tallest cell. A column's padding and
// the gap after it go only where a later column has something on that line.
func mdTableRow(row []mdCell, widths []int, align []markdown.Align, style mdStyle) []mdLine {
	wrapped := make([][]mdLine, len(row))
	height := 1
	for column, cell := range row {
		wrapped[column] = mdWrapCell(cell, widths[column])
		height = max(height, len(wrapped[column]))
	}
	out := make([]mdLine, 0, height)
	for at := 0; at < height; at++ {
		last := -1
		for column := range wrapped {
			if at < len(wrapped[column]) && wrapped[column][at].width() > 0 {
				last = column
			}
		}
		var line mdLine
		for column := 0; column <= last; column++ {
			var content mdLine
			if at < len(wrapped[column]) {
				content = wrapped[column][at]
			}
			remaining := max(widths[column]-content.width(), 0)
			left := 0
			switch align[column] {
			case markdown.AlignCenter:
				left = remaining / 2
			case markdown.AlignRight:
				left = remaining
			}
			line = append(line, mdSpan{text: strings.Repeat(" ", mdTablePadding+left)})
			line = append(line, content...)
			if column < last {
				line = append(line, mdSpan{text: strings.Repeat(" ", remaining-left+mdTablePadding+mdTableGap)})
			}
		}
		for index := range line {
			line[index].style = style.patch(line[index].style)
		}
		out = append(out, line)
	}
	return out
}

func mdSeparator(widths []int, rule string, style mdStyle) mdLine {
	parts := make([]string, len(widths))
	for index, width := range widths {
		parts[index] = strings.Repeat(rule, width+2*mdTablePadding)
	}
	return mdLine{{text: strings.Join(parts, strings.Repeat(" ", mdTableGap)), style: style}}
}

// mdShouldRecord is whether enough rows would lose their values to the grid to draw records:
// a short value or a long token cut in a narrow column, or prose left in tall strips. Codex's
// should_render_records, with its thresholds.
func mdShouldRecord(rows [][]mdCell, widths []int, metrics []mdColumn) bool {
	if len(rows) == 0 {
		return false
	}
	affected := 0
	for _, row := range rows {
		cut, tall, starved := false, 0, false
		for column, cell := range row {
			fragmented := false
			for _, token := range strings.Fields(cell.plain()) {
				fragmented = fragmented || uniseg.StringWidth(token) > widths[column]
			}
			kind := metrics[column].kind
			cut = cut || kind == mdCompact && fragmented || kind == mdTokenHeavy && widths[column] < 12 && fragmented
			if kind != mdCompact {
				height := len(mdWrapCell(cell, widths[column]))
				if height >= 4 {
					tall++
				}
				starved = starved || kind == mdNarrative && widths[column] < 12 && height >= 7
			}
		}
		if cut || tall >= 2 || starved {
			affected++
		}
	}
	threshold := 1
	if len(rows) > 1 {
		threshold = max(2, (len(rows)+2)/3)
	}
	return affected >= threshold
}

// mdRecords is each row as its fields, a line for each, its header's name in the header's style
// and the value beside it, or under it when beside would leave the value under 24 columns, or 12
// in a table of short values only. Records are ruled apart. width is -1 for no limit.
func mdRecords(header []mdCell, rows [][]mdCell, metrics []mdColumn, width int, labelStyle, ruleStyle mdStyle) []mdLine {
	labelWidth := 0
	for _, cell := range header {
		labelWidth = max(labelWidth, uniseg.StringWidth(cell.plain()))
	}
	least := 12
	for _, m := range metrics {
		if m.kind != mdCompact {
			least = 24
		}
	}
	beside := width < 0 || 1+labelWidth+2+least <= width
	var out []mdLine
	for index, row := range rows {
		for column, value := range row {
			label := mdLine{{text: header[column].plain(), style: labelStyle}}
			if beside {
				indent := 1 + labelWidth + 2
				valueWidth := max(width-indent, 3)
				if width < 0 {
					valueWidth = max(value.width(), 3)
				}
				for at, line := range mdWrapCell(value, valueWidth) {
					lead := mdLine{{text: strings.Repeat(" ", indent)}}
					if at == 0 {
						lead = mdLine{{text: " "}, label[0], {text: strings.Repeat(" ", labelWidth-label.width()+2)}}
					}
					out = append(out, append(lead, line...))
				}
				continue
			}
			labelWrap, valueWidth := max(width-1, 1), max(width-2, 1)
			if width < 0 {
				labelWrap, valueWidth = max(label.width(), 1), max(value.width(), 1)
			}
			out = append(out, mdWrap(label, labelWrap, mdLine{{text: " "}}, mdLine{{text: " "}})...)
			for _, line := range mdWrapCell(value, valueWidth) {
				out = append(out, append(mdLine{{text: "  "}}, line...))
			}
		}
		if index+1 < len(rows) {
			ruleWidth := width
			if ruleWidth < 0 {
				ruleWidth = 0
				for _, line := range out {
					ruleWidth = max(ruleWidth, line.width())
				}
			}
			out = append(out, mdLine{{text: strings.Repeat("─", ruleWidth), style: ruleStyle}})
		}
	}
	return out
}

// mdPipeLines is a table with no rows that cannot fit, as it was written, with its pipes.
func mdPipeLines(header []mdCell, align []markdown.Align) []mdLine {
	line := mdLine{{text: "|"}}
	for _, cell := range header {
		line = append(line, mdSpan{text: " "})
		for index, part := range cell {
			if index > 0 {
				line = append(line, mdSpan{text: " "})
			}
			for _, span := range part {
				line = append(line, mdSpan{text: strings.ReplaceAll(span.text, "|", `\|`), style: span.style})
			}
		}
		line = append(line, mdSpan{text: " |"})
	}
	delimiter := "|"
	for _, a := range align {
		delimiter += [...]string{"---", ":---", ":---:", "---:"}[a] + "|"
	}
	return []mdLine{line, {{text: delimiter}}}
}

// mdSpillover is whether a row is a paragraph the table ran on into rather than a row: written
// with no pipe at either end and with something in its first cell alone, or HTML, or a label
// for HTML after it. Codex's is_spillover_row.
func mdSpillover(row []mdCell, piped bool, next []mdCell) bool {
	first, alone := mdFirstAlone(row)
	if !alone {
		return false
	}
	if !piped || mdLooksLikeHTML(first) {
		return true
	}
	if strings.HasSuffix(strings.TrimRight(first, " "), ":") {
		if text, ok := mdFirstAlone(next); ok && mdLooksLikeHTML(text) {
			return true
		}
		if next == nil {
			for _, word := range strings.Fields(strings.TrimRight(strings.TrimSpace(first), ":")) {
				if strings.EqualFold(word, "html") {
					return true
				}
			}
		}
	}
	return false
}

func mdFirstAlone(row []mdCell) (string, bool) {
	if len(row) == 0 {
		return "", false
	}
	first := row[0].plain()
	if strings.TrimSpace(first) == "" {
		return "", false
	}
	for _, cell := range row[1:] {
		if strings.TrimSpace(cell.plain()) != "" {
			return "", false
		}
	}
	return first, true
}

func mdLooksLikeHTML(text string) bool {
	for index := 0; index < len(text); index++ {
		if text[index] != '<' {
			continue
		}
		at := index + 1
		if at < len(text) && (text[at] == '/' || text[at] == '!') {
			at++
		}
		if at < len(text) && isASCIILetterByte(text[at]) && strings.IndexByte(text[at+1:], '>') >= 0 {
			return true
		}
	}
	return false
}

func isASCIILetterByte(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }
