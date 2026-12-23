package markdown

import (
	"unicode"
	"unicode/utf8"
)

// Whether a run of * _ or ~ can open emphasis, close it, or both: the spec's flanking rules,
// with the one place this parser departs from the spec on purpose.
//
// The spec reads a run as left-flanking when the character after it is no space, and either no
// punctuation or punctuation the character before it is a space or punctuation to match; and
// right-flanking the mirror of that. So the closing ** of `**需要你决定：**后面` is no closer: a
// full-width colon, punctuation, comes before it and 后, a letter, after it, which in English
// would be a word run on into the emphasis. Chinese and Japanese put no space between words, so
// the rule meant to keep `a**"b"**c` from being emphasis keeps nearly every bold phrase that
// ends in punctuation from being one, and the stars are drawn.
//
// Here a CJK character beside a run counts as the space or punctuation the rule asks for, on
// the side away from the emphasis: before a run that would open, after one that would close.
// The spec itself is unchanged on this (commonmark-spec issue 650 is the discussion); this is
// in the spirit of the opt-in "CJK-friendly emphasis" several implementations have since
// taken up, though simpler than theirs, and it changes nothing where no CJK character is
// beside the run.

func flanking(subject string, start, end int, char byte) (canOpen, canClose bool) {
	before, after := '\n', '\n'
	if start > 0 {
		before, _ = utf8.DecodeLastRuneInString(subject[:start])
	}
	if end < len(subject) {
		after, _ = utf8.DecodeRuneInString(subject[end:])
	}
	afterSpace, afterPunct := isUnicodeSpace(after), isUnicodePunctuation(after)
	beforeSpace, beforePunct := isUnicodeSpace(before), isUnicodePunctuation(before)
	left := !afterSpace && (!afterPunct || beforeSpace || beforePunct || isCJK(before))
	right := !beforeSpace && (!beforePunct || afterSpace || afterPunct || isCJK(after))
	if char == '_' {
		return left && (!right || beforePunct), right && (!left || afterPunct)
	}
	return left, right
}

func isUnicodeSpace(r rune) bool {
	return r == '\t' || r == '\n' || r == '\f' || r == '\r' || unicode.Is(unicode.Zs, r)
}

// isUnicodePunctuation is the spec's, since 0.31: the P and S categories.
func isUnicodePunctuation(r rune) bool {
	if r < 0x80 {
		return isASCIIPunctuation(byte(r))
	}
	return unicode.IsPunct(r) || unicode.IsSymbol(r)
}

// isCJK is a Chinese, Japanese or Korean character, or the punctuation and full-width forms
// written with them.
func isCJK(r rune) bool {
	switch {
	case r < 0x1100:
		return false
	case r >= 0x3000 && r <= 0x303F, r >= 0xFF00 && r <= 0xFFEF:
		return true
	}
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Bopomofo)
}
