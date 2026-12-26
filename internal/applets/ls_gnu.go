package applets

import (
	"fmt"
	"io"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/xiongnemo/nemosh/internal/textgrid"
)

// GNU's letters for ls that busybox's has not: -m, names in a line with a comma between them; -b,
// C's escapes for what cannot be shown; -I PATTERN and -B, and --hide=PATTERN, names left out; -o
// and -G, the long form without the group; -f, everything as the directory has it; -N, names as they
// are; and --block-size and --si, what a size is counted in.

// valued sets a letter that takes a value.
func (o *lsOptions) valued(letter byte, value string) error {
	if letter == 'I' {
		o.ignored = append(o.ignored, value)
		return nil
	}
	number, err := positiveNumber(value)
	if err != nil || letter == 'T' {
		// -T is a tab size, taken and ignored as busybox takes it.
		return err
	}
	o.setWidth(number)
	return nil
}

// lsIgnores is whether -I, -B or --hide leaves a name out of a directory's listing. --hide is not
// asked under -a and -A.
func (o lsOptions) lsIgnores(name string) bool {
	if o.noBackups && strings.HasSuffix(name, "~") {
		return true
	}
	for index, pattern := range append(o.ignored[:len(o.ignored):len(o.ignored)], o.hidden...) {
		if index >= len(o.ignored) && o.lsShowsHidden() {
			return false
		}
		if matched, err := path.Match(pattern, name); err == nil && matched {
			return true
		}
	}
	return false
}

// escapedLsName is -b's name: a backslash before a blank or a backslash, and C's escape or three octal
// digits for what cannot be shown.
func escapedLsName(name string) string {
	var escaped strings.Builder
	for index := 0; index < len(name); {
		char, size := utf8.DecodeRuneInString(name[index:])
		switch {
		case char == ' ' || char == '\\':
			escaped.WriteByte('\\')
			escaped.WriteRune(char)
		case char >= 7 && char <= 13:
			escaped.WriteByte('\\')
			escaped.WriteByte("abtnvfr"[char-7])
		case char == utf8.RuneError && size == 1 || !unicode.IsPrint(char):
			for _, c := range []byte(name[index : index+size]) {
				fmt.Fprintf(&escaped, "\\%03o", c)
			}
		default:
			escaped.WriteRune(char)
		}
		index += size
	}
	return escaped.String()
}

// writeLsCommas is -m: as many names in a line as its width holds, each followed by a comma but the
// last.
func writeLsCommas(stdout io.Writer, entries []lsEntry, options lsOptions) error {
	if len(entries) == 0 {
		return nil
	}
	width := options.width
	if width == 0 {
		width = lsTerminalWidth(stdout, options) + 1
	}
	var out strings.Builder
	at := 0
	for index, entry := range entries {
		prefix := strings.TrimLeft(lsEntryPrefix(entry, options), " ")
		cells := len(prefix) + textgrid.Cells(lsMeasuredName(entry, options))
		if index > 0 {
			if at+cells+2 <= width {
				out.WriteString(", ")
				at += 2
			} else {
				out.WriteString(",\n")
				at = 0
			}
		}
		out.WriteString(prefix + lsDisplayName(entry, options))
		at += cells
	}
	out.WriteByte('\n')
	_, err := io.WriteString(stdout, out.String())
	return err
}

// lsUnit is what --block-size and --si count sizes in.
type lsUnit struct {
	// size is the bytes in one, 0 for busybox's way, and suffix what is written after the number.
	size   int64
	suffix string
	// decimal is --si: the largest unit of a thousand that leaves something before the point.
	decimal bool
}

// setBlockSize is --block-size's SIZE: a number with K, M or G after it, or the letter alone, which is
// then written after each number too, KB and the like in thousands, human-readable, -h's, or si.
func (o *lsOptions) setBlockSize(size string) error {
	o.human, o.unit = false, lsUnit{}
	switch size {
	case "human-readable":
		o.human = true
		return nil
	case "si":
		o.unit.decimal = true
		return nil
	}
	digits := strings.TrimLeft(size, "0123456789")
	number := size
	if digits == size && size != "" {
		number, o.unit.suffix = "1"+size, strings.TrimSuffix(strings.Replace(size, "KB", "kB", 1), "iB")
	}
	bytes, err := parseSizeWithSuffix(strings.TrimSuffix(number, "iB"))
	if err != nil || bytes == 0 {
		return fmt.Errorf("invalid --block-size argument '%s'", size)
	}
	o.unit.size = bytes
	return nil
}

// text is a size in the unit, rounded up as GNU rounds one.
func (u lsUnit) text(size int64) string {
	if !u.decimal {
		return fmt.Sprintf("%d%s", (size+u.size-1)/u.size, u.suffix)
	}
	if size < 1000 {
		return fmt.Sprintf("%d", size)
	}
	tenths, unit := size*10, 0
	for limit := int64(10000); tenths >= limit && unit < len("kMGTPE"); unit++ {
		tenths = (tenths + 999) / 1000
	}
	return fmt.Sprintf("%d.%d%c", tenths/10, tenths%10, "kMGTPE"[unit-1])
}

func (u lsUnit) given() bool { return u.decimal || u.size > 0 }
