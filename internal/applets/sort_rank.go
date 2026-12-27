package applets

import (
	"encoding/binary"
	"math"
	"slices"
	"strings"
)

// sortEntry is a line being sorted and its rank, a number that orders as the line's first key does
// as far as it goes. Two lines whose ranks differ are in order by them alone, and nearly every two
// that are compared differ: the keys were cut out of both lines again, and a number read from each
// again, for every comparison, eighteen or so a line for 300,000 of them.
type sortEntry struct {
	line string
	rank uint64
}

// sortLines puts lines in order: with -s, those that tie as they came.
func (spec sortSpec) sortLines(lines []sortEntry) {
	key := spec.keys[0]
	flags := key.flags
	if flags == 0 {
		flags = spec.flags
	}
	whole := false
	for index := range lines {
		lines[index].rank, whole = spec.rankOf(spec.keyOf(lines[index].line, key, flags), flags)
	}
	// Where the rank is all there is to the first key, lines that tie go on to the second.
	first := 0
	if whole {
		first = 1
	}
	compare := func(left, right sortEntry) int {
		switch {
		case left.rank < right.rank:
			return -1
		case left.rank > right.rank:
			return 1
		}
		return spec.compareFrom(first, left.line, right.line, true)
	}
	if spec.flags&sortStable != 0 {
		slices.SortStableFunc(lines, compare)
	} else {
		slices.SortFunc(lines, compare)
	}
}

// rankOf is a key's rank, and whether two keys of one rank tie: a number's is the number, and a
// text's is its first eight bytes, after which there may be more to it. -h and -V have none.
func (spec sortSpec) rankOf(key string, flags sortFlag) (uint64, bool) {
	rank, whole := uint64(0), true
	switch flags & sortOrderings {
	case 0:
		var first [8]byte
		copy(first[:], key)
		rank, whole = binary.BigEndian.Uint64(first[:]), false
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
		rank, whole = sortRandomHash(spec.seed, key), false
	default:
		return 0, false
	}
	if flags&sortReverse != 0 {
		rank = ^rank
	}
	return rank, whole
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
