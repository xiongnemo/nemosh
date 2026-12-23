package applets

import (
	"strings"

	"github.com/rivo/uniseg"
	"github.com/xiongnemo/nemosh/internal/markdown"
)

// Tables, as Codex lays them out (markdown_render.rs, render_table_lines and what it calls).
//
// Each column starts as wide as its widest cell, three at the least, and when the table is wider
// than the line the columns give way by kind: one of long tokens, paths and URLs, first, then
// one of prose, and one of short values, counts and names, last, each kind keeping a floor it
// can still be read at. A table that cannot fit at three a column, or whose values would be cut
// into strips, is drawn as records instead, a field to a line; see mdcat_table_records.go.

const (
	mdTableGap     = 2
	mdTablePadding = 1
)

// mdCell is a cell's lines, one for each break in it.
type mdCell []mdLine

func (c mdCell) plain() string {
	parts := make([]string, len(c))
	for index, line := range c {
		parts[index] = line.text()
	}
	return strings.Join(parts, " ")
}

func (c mdCell) width() int {
	widest := 0
	for _, line := range c {
		widest = max(widest, line.width())
	}
	return widest
}

type mdColumnKind uint8

const (
	mdNarrative mdColumnKind = iota
	mdTokenHeavy
	mdCompact
)

type mdColumn struct {
	widest, headerToken, bodyToken int
	kind                           mdColumnKind
}

func (r *mdRenderer) table(node *markdown.Node) {
	r.separate()
	columns := len(node.Align)
	var header []mdCell
	var rows [][]mdCell
	var piped []bool
	for row := node.FirstChild; row != nil; row = row.Next {
		cells := make([]mdCell, columns)
		index := 0
		for cell := row.FirstChild; cell != nil && index < columns; cell = cell.Next {
			cells[index] = mdInlines(r.theme, cell, mdStyle{})
			index++
		}
		if row.Header {
			header = cells
			continue
		}
		rows, piped = append(rows, cells), append(piped, row.Piped)
	}
	if header == nil {
		header = make([]mdCell, columns)
	}
	var kept [][]mdCell
	var spill []mdCell
	for index, row := range rows {
		var next []mdCell
		if index+1 < len(rows) {
			next = rows[index+1]
		}
		if columns > 1 && mdSpillover(row, piped[index], next) {
			spill = append(spill, row[0])
			continue
		}
		kept = append(kept, row)
	}
	lines, laidOut := r.tableLines(header, kept, node.Align)
	for _, line := range lines {
		r.emit(line, !laidOut)
	}
	for _, cell := range spill {
		for _, line := range cell {
			r.emit(line, true)
		}
	}
	r.blank = true
}

// tableLines is the table as lines laid out already, or, for a table with no rows that cannot
// fit, as its source to be wrapped like any text.
func (r *mdRenderer) tableLines(header []mdCell, rows [][]mdCell, align []markdown.Align) ([]mdLine, bool) {
	prefix := r.prefix(r.pending).width()
	metrics := mdColumnMetrics(header, rows)
	available, recordWidth := -1, -1
	if r.width > 0 {
		available = max(0, r.width-prefix-(len(header)-1)*mdTableGap-len(header)*2*mdTablePadding)
		recordWidth = max(0, r.width-prefix)
	}
	headerStyle := r.theme.tableHeader
	widths := mdColumnWidths(metrics, available)
	switch {
	case widths == nil && len(rows) == 0:
		return mdPipeLines(header, align), false
	case widths == nil || mdShouldRecord(rows, widths, metrics):
		return mdRecords(header, rows, metrics, recordWidth, headerStyle, r.theme.separator), true
	}
	out := mdTableRow(header, widths, align, headerStyle)
	out = append(out, mdSeparator(widths, "━", r.theme.separator))
	for index, row := range rows {
		out = append(out, mdTableRow(row, widths, align, mdStyle{})...)
		if index+1 < len(rows) {
			out = append(out, mdSeparator(widths, "─", r.theme.separator))
		}
	}
	return out, true
}

func mdColumnMetrics(header []mdCell, rows [][]mdCell) []mdColumn {
	metrics := make([]mdColumn, len(header))
	for column := range header {
		headerPlain := header[column].plain()
		m := mdColumn{widest: header[column].width(), headerToken: mdLongestToken(headerPlain)}
		tokens, longTokens, words, cells, cellWidths := 0, 0, 0, 0, 0
		for _, row := range rows {
			m.widest = max(m.widest, row[column].width())
			plain := row[column].plain()
			count := 0
			for _, token := range strings.Fields(plain) {
				width := uniseg.StringWidth(token)
				m.bodyToken = max(m.bodyToken, width)
				if width >= 20 {
					longTokens++
				}
				count++
			}
			if count > 0 {
				tokens, words, cells, cellWidths = tokens+count, words+count, cells+1, cellWidths+uniseg.StringWidth(plain)
			}
		}
		averageWords, averageWidth := float64(len(strings.Fields(headerPlain))), float64(uniseg.StringWidth(headerPlain))
		if cells > 0 {
			averageWords, averageWidth = float64(words)/float64(cells), float64(cellWidths)/float64(cells)
		}
		switch {
		case longTokens > 0 && longTokens >= tokens-longTokens:
			m.kind = mdTokenHeavy
		case averageWords >= 4 || averageWidth >= 28:
			m.kind = mdNarrative
		default:
			m.kind = mdCompact
		}
		metrics[column] = m
	}
	return metrics
}

func mdLongestToken(text string) int {
	longest := 0
	for _, token := range strings.Fields(text) {
		longest = max(longest, uniseg.StringWidth(token))
	}
	return longest
}

// mdColumnWidths is how wide each column is drawn, or nil when even three apiece will not fit in
// available, which is -1 for no limit.
func mdColumnWidths(metrics []mdColumn, available int) []int {
	const least = 3
	widths := make([]int, len(metrics))
	floors := make([]int, len(metrics))
	total, floorTotal := 0, 0
	for index, m := range metrics {
		widths[index] = max(m.widest, least)
		target := 16
		if m.kind == mdCompact {
			target = max(m.headerToken, min(m.bodyToken, 16))
		}
		floors[index] = min(max(target, least), m.widest)
		total, floorTotal = total+widths[index], floorTotal+floors[index]
	}
	if available < 0 {
		return widths
	}
	if available < len(metrics)*least {
		return nil
	}
	if floorTotal > available {
		minimums := make([]int, len(metrics))
		for index := range minimums {
			minimums[index] = least
		}
		mdShrink(floors, minimums, metrics, floorTotal-available)
	}
	if total > available && mdShrink(widths, floors, metrics, total-available) > 0 {
		return nil
	}
	return widths
}

// mdShrink takes amount from widths, no column below its floor: from the columns of long tokens
// first, then of prose, then of short values, and within a kind from the one with most to spare,
// so columns alike stay alike. What it could not take it returns.
func mdShrink(widths, floors []int, metrics []mdColumn, amount int) int {
	for _, kind := range [...]mdColumnKind{mdTokenHeavy, mdNarrative, mdCompact} {
		slack, high := 0, 0
		for index, width := range widths {
			if metrics[index].kind == kind {
				spare := max(width-floors[index], 0)
				slack, high = slack+spare, max(high, spare)
			}
		}
		take := min(amount, slack)
		if take == 0 {
			continue
		}
		// The highest cap on what a column keeps over its floor that takes no more than take.
		low := 0
		for low < high {
			limit := low + (high-low)/2
			removed := 0
			for index, width := range widths {
				if metrics[index].kind == kind {
					removed += max(max(width-floors[index], 0)-limit, 0)
				}
			}
			if removed > take {
				low = limit + 1
			} else {
				high = limit
			}
		}
		removed := 0
		for index, width := range widths {
			if metrics[index].kind == kind {
				reduction := max(max(width-floors[index], 0)-low, 0)
				widths[index] -= reduction
				removed += reduction
			}
		}
		for index, remainder := 0, take-removed; index < len(widths) && remainder > 0; index++ {
			if metrics[index].kind == kind && max(widths[index]-floors[index], 0) == low {
				widths[index]--
				remainder--
			}
		}
		if amount -= take; amount == 0 {
			break
		}
	}
	return amount
}
