package applets

import (
	"strings"

	"github.com/rivo/uniseg"
)

// Wrapping a line of styled text, as Codex's TUI wraps it (wrapping.rs, on textwrap): first fit,
// at the places Unicode's line breaking algorithm, UAX #14, allows a break, which is after a
// space, after a hyphen or a slash, and between two CJK characters; a word too long for a line
// broken where it runs out; and a URL left whole, wider than the line or not, so it can still be
// copied and clicked. uniseg's Step already answers where a line may break, and is linked
// already, for less and the editor.

// mdWord is a piece of text between two places a line may break: bytes start to end, of which
// the last are spaces.
type mdWord struct {
	start, content, end int
	width, space        int
	url                 bool
}

func mdWords(text string) []mdWord {
	urls := mdURLs(text)
	var words []mdWord
	word := mdWord{}
	offset, state := 0, -1
	for rest := text; rest != ""; {
		cluster, remaining, boundaries, next := uniseg.StepString(rest, state)
		width := boundaries >> uniseg.ShiftWidth
		offset += len(cluster)
		if cluster == " " || cluster == "\t" {
			word.space += max(width, 1)
		} else {
			word.width += word.space + width
			word.space = 0
			word.content = offset
		}
		word.end = offset
		inURL := mdWithin(urls, offset)
		if remaining != "" && boundaries&uniseg.MaskLine != uniseg.LineDontBreak && !inURL {
			words = append(words, word)
			word = mdWord{start: offset, content: offset, end: offset}
		} else if inURL {
			word.url = true
		}
		rest, state = remaining, next
	}
	if word.end > word.start {
		words = append(words, word)
	}
	return words
}

// mdURLs is where text has URLs, as byte ranges: a word between spaces, its punctuation aside,
// with a scheme and :// or beginning www., as Codex's is_url_like_token has it, near enough.
func mdURLs(text string) [][2]int {
	var ranges [][2]int
	for start := 0; start < len(text); {
		for start < len(text) && text[start] == ' ' {
			start++
		}
		end := start
		for end < len(text) && text[end] != ' ' {
			end++
		}
		token := strings.Trim(text[start:end], "()[]{}<>,.;:!'\"")
		scheme, rest, found := strings.Cut(token, "://")
		if found && scheme != "" && rest != "" && strings.Trim(scheme, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789+.-") == "" ||
			strings.HasPrefix(strings.ToLower(token), "www.") && strings.Contains(token[4:], ".") {
			at := start + strings.Index(text[start:end], token)
			ranges = append(ranges, [2]int{at, at + len(token)})
		}
		start = end
	}
	return ranges
}

// mdWithin is whether offset is inside one of ranges, so a break there would split a URL.
func mdWithin(ranges [][2]int, offset int) bool {
	for _, r := range ranges {
		if offset > r[0] && offset < r[1] {
			return true
		}
	}
	return false
}

// mdWrap is line in lines at most width wide, the first after first and the rest after rest. A
// width of 0 or less wraps nothing.
func mdWrap(line mdLine, width int, first, rest mdLine) []mdLine {
	if width <= 0 {
		return []mdLine{append(append(mdLine{}, first...), line...)}
	}
	text := line.text()
	var ranges [][2]int
	lineStart, lineEnd, used := -1, 0, 0
	avail := max(1, width-first.width())
	finish := func() {
		ranges = append(ranges, [2]int{max(lineStart, 0), lineEnd})
		lineStart, used, avail = -1, 0, max(1, width-rest.width())
	}
	for _, word := range mdWords(text) {
		if lineStart >= 0 && used+word.width > avail {
			finish()
		}
		if word.width > avail && !word.url {
			// Too long for any line: as much as fits on each, a cluster at a time.
			for at, state := word.start, -1; at < word.content; {
				cluster, _, boundaries, next := uniseg.StepString(text[at:word.content], state)
				clusterWidth := boundaries >> uniseg.ShiftWidth
				if lineStart >= 0 && used+clusterWidth > avail {
					finish()
				}
				if lineStart < 0 {
					lineStart = at
				}
				at += len(cluster)
				lineEnd, used, state = at, used+clusterWidth, next
			}
			used += word.space
			continue
		}
		if lineStart < 0 {
			lineStart = word.start
		}
		lineEnd, used = word.content, used+word.width+word.space
	}
	if lineStart >= 0 || len(ranges) == 0 {
		finish()
	}
	out := make([]mdLine, 0, len(ranges))
	for index, r := range ranges {
		indent := rest
		if index == 0 {
			indent = first
		}
		out = append(out, append(append(mdLine{}, indent...), mdSlice(line, r[0], r[1])...))
	}
	return out
}

// mdSlice is the spans of line that bytes start to end of its text fall in, cut to them.
func mdSlice(line mdLine, start, end int) mdLine {
	var out mdLine
	offset := 0
	for _, span := range line {
		from, to := max(start-offset, 0), min(end-offset, len(span.text))
		if from < to {
			out = append(out, mdSpan{text: span.text[from:to], style: span.style})
		}
		offset += len(span.text)
	}
	return out
}
