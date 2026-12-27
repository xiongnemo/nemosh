package applets

import "strconv"

// appendNumber adds value in base to a line being made, at least width characters of it, with fill
// before it: %*d, %0*o and %0*x, without a string for each number of a dump.
func appendNumber(to []byte, value uint64, base, width int, fill byte) []byte {
	var digits [64]byte
	text := strconv.AppendUint(digits[:0], value, base)
	for blank := width - len(text); blank > 0; blank-- {
		to = append(to, fill)
	}
	return append(to, text...)
}

// appendSigned is appendNumber of a signed number in decimal, blanks before its sign.
func appendSigned(to []byte, value int64, width int) []byte {
	if value >= 0 {
		return appendNumber(to, uint64(value), 10, width, ' ')
	}
	var digits [24]byte
	text := strconv.AppendInt(digits[:0], value, 10)
	return append(appendBlanks(to, width-len(text)), text...)
}

func appendBlanks(to []byte, count int) []byte {
	for ; count > 0; count-- {
		to = append(to, ' ')
	}
	return to
}
