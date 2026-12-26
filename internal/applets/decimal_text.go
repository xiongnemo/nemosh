package applets

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

// Reading and writing numbers in bases other than ten, which is what `ibase` and `obase` are
// for.
//
// Two rules here are surprising enough to be worth stating, and both were measured:
//
//   - **A digit too large for the input base is clamped, not refused.** `ibase=8; 19` is 15,
//     because the `9` becomes a `7`. That is POSIX's rule and both references follow it; it
//     exists so that `ibase=16; 1F` and `ibase=16; 1f` can both work without the lexer
//     knowing the base.
//   - **A leading zero is not printed.** `0.5` comes back as `.5`. Every bc does this, and a
//     script comparing output has to expect it.
//
// Long output is broken with a backslash, as the references break it, because bc's output
// really is meant to be read by a person.

// parseDecimalDigits reads a number written in `base`, with an optional fractional part.
func parseDecimalDigits(text string, base int) (bigDecimal, error) {
	whole, fraction, hasFraction := strings.Cut(text, ".")
	value := big.NewInt(0)
	radix := big.NewInt(int64(base))
	for _, digit := range whole {
		place, ok := decimalDigitValue(digit, base)
		if !ok {
			return bigDecimal{}, fmt.Errorf("invalid character '%c' in a number", digit)
		}
		value.Add(value.Mul(value, radix), big.NewInt(int64(place)))
	}
	if !hasFraction {
		return bigDecimal{unscaled: value}, nil
	}
	// The fraction is read as an integer over base^n and then expressed in decimal, which
	// is the only way a base-16 fraction can land on a decimal scale at all.
	numerator := big.NewInt(0)
	for _, digit := range fraction {
		place, ok := decimalDigitValue(digit, base)
		if !ok {
			return bigDecimal{}, fmt.Errorf("invalid character '%c' in a number", digit)
		}
		numerator.Add(numerator.Mul(numerator, radix), big.NewInt(int64(place)))
	}
	scale := len(fraction)
	denominator := new(big.Int).Exp(radix, big.NewInt(int64(scale)), nil)
	lifted := new(big.Int).Mul(numerator, powerOfTen(scale))
	lifted.Quo(lifted, denominator)
	whole10 := bigDecimal{unscaled: value}.rescale(scale)
	return addDecimal(whole10, bigDecimal{unscaled: lifted, scale: scale}), nil
}

// decimalDigitValue answers a digit's value, clamped to the base's largest digit.
func decimalDigitValue(digit rune, base int) (int, bool) {
	var value int
	switch {
	case digit >= '0' && digit <= '9':
		value = int(digit - '0')
	case digit >= 'A' && digit <= 'F':
		value = int(digit-'A') + 10
	case digit >= 'a' && digit <= 'f':
		value = int(digit-'a') + 10
	default:
		return 0, false
	}
	if value >= base {
		// Clamped rather than refused -- see the file comment.
		return base - 1, true
	}
	return value, true
}

// maxOutputBase is busybox's largest obase; GNU's has none.
const maxOutputBase = 999

// formatDecimal writes a number in `base`, width digits to a line, as bc and dc wrap one.
func formatDecimal(value bigDecimal, base, width int) (string, error) {
	if base < 2 || base > maxOutputBase {
		return "", fmt.Errorf("obase must be between 2 and %d", maxOutputBase)
	}
	return wrapDecimalOutput(decimalDigits(value, base), width), nil
}

// decimalDigits is a number's digits. Above base sixteen each digit is a decimal number of its own,
// as wide as the largest one, a blank before each but the first of the fraction: `01 23 45.67 80`,
// POSIX's form. An obase above sixteen was refused.
func decimalDigits(value bigDecimal, base int) string {
	if value.isZero() {
		// A zero is `0` whatever its scale: `1.50 - 1.5` prints 0, not .00. Measured three
		// ways in both references, and it is the one place the scale does not show.
		return "0"
	}
	var out strings.Builder
	if value.sign() < 0 {
		out.WriteByte('-')
		value = negateDecimal(value)
	}
	// The leading zero goes: bc prints `.5`, not `0.5`.
	if whole := new(big.Int).Quo(value.integer(), powerOfTen(value.scale)); whole.Sign() != 0 {
		if base <= 16 {
			out.WriteString(strings.ToUpper(whole.Text(base)))
		} else {
			writeWideDigits(&out, whole, base)
		}
	}
	if value.scale > 0 {
		out.WriteByte('.')
		writeFraction(&out, new(big.Int).Rem(value.integer(), powerOfTen(value.scale)), value.scale, base)
	}
	return out.String()
}

func writeWideDigits(out *strings.Builder, whole *big.Int, base int) {
	var digits []int64
	radix, digit := big.NewInt(int64(base)), new(big.Int)
	for rest := new(big.Int).Set(whole); rest.Sign() > 0; {
		rest.QuoRem(rest, radix, digit)
		digits = append(digits, digit.Int64())
	}
	for index := len(digits) - 1; index >= 0; index-- {
		fmt.Fprintf(out, " %0*d", len(strconv.Itoa(base-1)), digits[index])
	}
}

// writeFraction converts the fractional part by repeated multiplication, which is how a
// decimal fraction becomes a base-N one.
//
// As many digits as the scale is worth in the base: until the base to that power has more decimal
// digits than the scale, as both references count them, so .1 is .0001 in binary and .06 in octal.
// It was as many digits as the scale, whatever the base, and .1 in binary came out as .0. The count
// is what keeps `obase=16; scale=4` from running forever on a fraction with no end in the new base.
func writeFraction(out *strings.Builder, fraction *big.Int, scale, base int) {
	divisor, radix, digit := powerOfTen(scale), big.NewInt(int64(base)), new(big.Int)
	for worth, first := big.NewInt(1), true; worth.Cmp(divisor) < 0; first = false {
		fraction.Mul(fraction, radix)
		fraction.QuoRem(fraction, divisor, digit)
		// QuoRem leaves the quotient in its receiver.
		fraction, digit = digit, fraction
		switch {
		case base <= 16:
			out.WriteString(strings.ToUpper(digit.Text(base)))
		case first:
			fmt.Fprintf(out, "%0*d", len(strconv.Itoa(base-1)), digit.Int64())
		default:
			fmt.Fprintf(out, " %0*d", len(strconv.Itoa(base-1)), digit.Int64())
		}
		worth.Mul(worth, radix)
	}
}

// wrapDecimalOutput breaks a long number with a trailing backslash, as the references do, after
// width characters; 0 breaks none.
//
// Not cosmetic: `2^300` is 91 digits, and a terminal that soft-wraps it makes the reader
// count characters to find out whether two runs agree.
func wrapDecimalOutput(text string, width int) string {
	if width == 0 {
		return text
	}
	var out strings.Builder
	for len(text) > width {
		out.WriteString(text[:width])
		out.WriteString("\\\n")
		text = text[width:]
	}
	out.WriteString(text)
	return out.String()
}

// decimalLineWidth is how many digits bc puts on a line before the backslash, and dc one more, as
// busybox's and GNU's do. variable, BC_LINE_LENGTH or DC_LINE_LENGTH, is the line's length with its
// newline instead: 0 breaks no line, and one too short for a digit is as though unset.
func decimalLineWidth(view ProcessView, variable string) int {
	width, taken := 68, 2
	if variable == "DC_LINE_LENGTH" {
		width, taken = 69, 1
	}
	text, _ := view.LookupEnv(variable)
	length, err := strconv.Atoi(text)
	switch {
	case err != nil || length < 0:
		return width
	case length == 0:
		return 0
	case length <= taken:
		return width
	}
	return length - taken
}
