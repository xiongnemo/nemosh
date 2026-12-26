package applets

import (
	"fmt"
	"strconv"
	"strings"
)

// seqDirective is GNU seq's -f FORMAT, which busybox's seq has not got, read as coreutils'
// long_double_format reads it: text, then one directive -- flags from "-+#0 '", a width, a
// precision, an optional L and one of efgaEFGA -- then text, %% being a percent sign on either
// side. No directive, a second one, a bare % and any other conversion are refused in its words.
type seqDirective struct {
	prefix, suffix string
	// verb is the directive for Go's fmt, without its width, which is applied afterwards. C's %g
	// has six significant digits where Go's has the fewest that read back, so it is always given
	// a precision; ' (grouping, which the C locale does not do) and L (long double) are dropped.
	verb            string
	width           int
	left, zero, hex bool
}

func parseSeqDirective(format string) (seqDirective, error) {
	quoted := "'" + format + "'"
	prefix, index, found := seqText(format, 0)
	if !found {
		return seqDirective{}, fmt.Errorf("format %s has no %% directive", quoted)
	}
	flags := index + 1
	index = skipBytes(format, flags, "-+#0 '")
	widthAt := index
	index = skipBytes(format, index, "0123456789")
	precisionAt := index
	if index < len(format) && format[index] == '.' {
		index = skipBytes(format, index+1, "0123456789")
	}
	precision := format[precisionAt:index]
	if index < len(format) && format[index] == 'L' {
		index++
	}
	if index >= len(format) {
		return seqDirective{}, fmt.Errorf("format %s ends in %%", quoted)
	}
	conversion := format[index]
	if strings.IndexByte("efgaEFGA", conversion) < 0 {
		return seqDirective{}, fmt.Errorf("format %s has unknown %%%c directive", quoted, conversion)
	}
	suffix, _, more := seqText(format, index+1)
	if more {
		return seqDirective{}, fmt.Errorf("format %s has too many %% directives", quoted)
	}
	hex := conversion == 'a' || conversion == 'A'
	verb := conversion
	switch {
	case conversion == 'a':
		verb = 'x'
	case conversion == 'A':
		verb = 'X'
	case precision == "":
		precision = ".6"
	}
	width, _ := strconv.Atoi(format[widthAt:precisionAt])
	flagText := strings.ReplaceAll(format[flags:widthAt], "'", "")
	return seqDirective{
		prefix: prefix, suffix: suffix, verb: "%" + flagText + precision + string(verb), width: width,
		left: strings.Contains(flagText, "-"), zero: strings.Contains(flagText, "0"), hex: hex,
	}, nil
}

// seqText is the text of format from index to its next directive, a % not followed by another,
// with each %% made one; and where that directive starts, and whether there was one.
func seqText(format string, index int) (string, int, bool) {
	var text strings.Builder
	for ; index < len(format); index++ {
		if format[index] == '%' {
			if index+1 >= len(format) || format[index+1] != '%' {
				return text.String(), index, true
			}
			index++
		}
		text.WriteByte(format[index])
	}
	return text.String(), index, false
}

func skipBytes(text string, index int, set string) int {
	for index < len(text) && strings.IndexByte(set, text[index]) >= 0 {
		index++
	}
	return index
}

// appendTo is value as C's printf writes it with the directive, and its text around it.
func (d seqDirective) appendTo(line []byte, value float64) []byte {
	line = append(line, d.prefix...)
	start := len(line)
	line = fmt.Appendf(line, d.verb, value)
	if d.hex {
		line = cHexExponent(line, start)
	}
	if pad := d.width - (len(line) - start); pad > 0 {
		switch at := start; {
		case d.left:
			line = insertBytes(line, len(line), ' ', pad)
		case d.zero:
			if strings.IndexByte("+- ", line[at]) >= 0 {
				at++
			}
			if d.hex {
				at += 2
			}
			line = insertBytes(line, at, '0', pad)
		default:
			line = insertBytes(line, at, ' ', pad)
		}
	}
	return append(line, d.suffix...)
}

// cHexExponent writes the exponent of a %a number in as few digits as it needs, as C does,
// where Go's %x writes two: 0x1p+0 and not 0x1p+00.
func cHexExponent(line []byte, start int) []byte {
	exponent := strings.LastIndexAny(string(line[start:]), "pP")
	if exponent < 0 {
		return line
	}
	digits := start + exponent + 2
	end := digits
	for end+1 < len(line) && line[end] == '0' {
		end++
	}
	return append(line[:digits], line[end:]...)
}

func insertBytes(line []byte, at int, fill byte, count int) []byte {
	line = append(line, make([]byte, count)...)
	copy(line[at+count:], line[at:len(line)-count])
	for index := at; index < at+count; index++ {
		line[index] = fill
	}
	return line
}

// printsAs is whether line, as appendTo wrote it, reads back as last, as strtold reads the
// number between its text, leading blanks and all: GNU prints the number just past LAST when
// it does, so that a sum that rounds past LAST still ends the sequence with it.
func (d seqDirective) printsAs(line []byte, last float64) bool {
	number := strings.TrimLeft(string(line[len(d.prefix):len(line)-len(d.suffix)]), " \t")
	value, err := strconv.ParseFloat(number, 64)
	return err == nil && value == last
}
