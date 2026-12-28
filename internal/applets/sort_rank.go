package applets

import (
	"cmp"
	"encoding/binary"
	"math"
	"slices"
	"strings"
)

// sortEntry is a line being sorted and its rank, a number that orders as the line's key does as far as
// it goes. Two lines whose ranks differ are in order by them alone, and nearly every two that are
// compared differ: the keys were cut out of both lines again, and a number read from each again, for
// every comparison, eighteen or so a line for 300,000 of them.
type sortEntry struct {
	line string
	rank uint64
}

// sortFew is how many lines are compared rather than ranked.
const sortFew = 8

// sortLines puts lines in order: with -s, those that tie as they came.
func (spec sortSpec) sortLines(lines []sortEntry) { spec.sortTied(lines, 0, 0) }

// sortTied orders lines that tie in the keys before keys[at], and in that one's first from bytes. They
// are ranked by what comes next of it, and those of one rank by what comes after that, or by the next
// key, so that each key is cut out of a line once however many lines it is compared with.
func (spec sortSpec) sortTied(lines []sortEntry, at, from int) {
	flags := spec.flags
	if at < len(spec.keys) && spec.keys[at].flags != 0 {
		flags = spec.keys[at].flags
	}
	if at == len(spec.keys) || len(lines) <= sortFew || flags&(sortHuman|sortVersion) != 0 {
		spec.order(lines, func(left, right sortEntry) int { return spec.compareFrom(at, left.line, right.line, true) })
		return
	}
	for index := range lines {
		lines[index].rank, _ = spec.rankOf(spec.keyOf(lines[index].line, spec.keys[at], flags), from, flags)
	}
	spec.order(lines, func(left, right sortEntry) int { return cmp.Compare(left.rank, right.rank) })
	for start, end := 0, 0; start < len(lines); start = end {
		for end = start + 1; end < len(lines) && lines[end].rank == lines[start].rank; {
			end++
		}
		if end-start == 1 {
			continue
		}
		tied := lines[start:end]
		_, rest := spec.rankOf(spec.keyOf(tied[0].line, spec.keys[at], flags), from, flags)
		if flags&sortOrderings == 0 && slices.ContainsFunc(tied, func(entry sortEntry) bool { return strings.IndexByte(entry.line, 0) >= 0 }) {
			// A NUL ranks as the end of a text does, and is not.
			rest = sortRankAsk
		}
		switch rest {
		case sortRankAll:
			spec.sortTied(tied, at+1, 0)
		case sortRankMore:
			spec.sortTied(tied, at, from+sortRankBytes)
		default:
			spec.order(tied, func(left, right sortEntry) int { return spec.compareFrom(at, left.line, right.line, true) })
		}
	}
}

func (spec sortSpec) order(lines []sortEntry, compare func(left, right sortEntry) int) {
	if spec.flags&sortStable != 0 {
		slices.SortStableFunc(lines, compare)
	} else {
		slices.SortFunc(lines, compare)
	}
}

// sortRankRest is what two keys of one rank have still to be asked: nothing, the bytes after the ones
// that were ranked, or, for two that hash alike or have a NUL in them, all of them.
type sortRankRest uint8

const (
	sortRankAll sortRankRest = iota
	sortRankMore
	sortRankAsk
)

// sortRankBytes is how many bytes of a text its rank holds.
const sortRankBytes = 8

// rankOf is a key's rank from its byte from on: a number's is the number, and a text's is eight bytes,
// zeros past its end. -h and -V have none.
func (spec sortSpec) rankOf(key string, from int, flags sortFlag) (uint64, sortRankRest) {
	rank, rest := uint64(0), sortRankAll
	switch flags & sortOrderings {
	case 0:
		var first [sortRankBytes]byte
		if copy(first[:], key[min(from, len(key)):]) == sortRankBytes {
			rest = sortRankMore
		}
		rank = binary.BigEndian.Uint64(first[:])
	case sortNumeric:
		value, _ := cNumber(key, false)
		rank = floatRank(value)
	case sortGeneral:
		// What is no number is before nan, and nan before -inf, which floatRank puts well over 1.
		switch value, end := cNumber(key, true); {
		case end == 0:
		case math.IsNaN(value):
			rank = 1
		default:
			rank = floatRank(value)
		}
	case sortMonth:
		if month, ok := monthOf(key); ok {
			rank = uint64(month) + 1
		}
	case sortRandom:
		rank, rest = sortRandomHash(spec.seed, key), sortRankAsk
	}
	if flags&sortReverse != 0 {
		rank = ^rank
	}
	return rank, rest
}

// floatRank is value as a number whose order is value's: a double's bits are in order but for the
// sign, and in the other order below zero. The two zeros are one.
func floatRank(value float64) uint64 {
	bits := math.Float64bits(value + 0)
	if bits>>63 != 0 {
		return ^bits
	}
	return bits | 1<<63
}

// compare is compareFrom the first key.
func (spec sortSpec) compare(left, right string, tieBreak bool) int {
	return spec.compareFrom(0, left, right, tieBreak)
}

// compareFrom is busybox's compare_keys, from one of the keys on: each in turn, as the key's letters
// or else the ones outside a key say; then, unless -s or tieBreak is off, the lines whole, byte by
// byte, as the options outside a key say. -r reverses whichever decided, except that -s keeps tied
// lines in the order they came.
func (spec sortSpec) compareFrom(first int, left, right string, tieBreak bool) int {
	flags, result := spec.flags, 0
	for _, key := range spec.keys[first:] {
		if flags = key.flags; flags == 0 {
			flags = spec.flags
		}
		leftKey, rightKey := spec.keyOf(left, key, flags), spec.keyOf(right, key, flags)
		if flags&sortRandom != 0 {
			result = spec.compareRandom(leftKey, rightKey)
		} else {
			result = compareSortKey(leftKey, rightKey, flags)
		}
		if result != 0 {
			break
		}
	}
	if result == 0 && tieBreak {
		if spec.flags&sortStable != 0 {
			return 0
		}
		flags, result = spec.flags, strings.Compare(left, right)
	}
	if flags&sortReverse != 0 {
		return -result
	}
	return result
}
