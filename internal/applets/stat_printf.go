package applets

import (
	"fmt"
	"io"
	"strings"
)

// GNU's long options for stat, which busybox's has not (coreutils' stat.c): --printf=FORMAT is
// -c FORMAT with its backslash escapes read and no newline after it, and --format, --terse,
// --dereference and --file-system the letters they stand for. The escapes are GNU's print_it's:
// \a \b \e \f \n \r \t \v \" \\, \NNN in octal and \xHH in hex; any other is the character after
// the backslash, with GNU's warning.

// statStyle is how a FORMAT's text is written: as it is, with a newline after, or --printf's.
type statStyle struct {
	printf   bool
	warnings io.Writer
}

// statLongOptions reads GNU's long options into stat's letters, and answers whether --printf was
// one of them.
func statLongOptions(args []string) ([]string, bool, error) {
	words := make([]string, 0, len(args))
	printf := false
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			return append(words, args[index:]...), printf, nil
		}
		if !strings.HasPrefix(arg, "--") {
			words = append(words, arg)
			continue
		}
		name, value, attached := strings.Cut(arg[2:], "=")
		switch letter := map[string]string{"terse": "-t", "dereference": "-L", "file-system": "-f"}[name]; {
		case letter != "" && !attached:
			words = append(words, letter)
		case name == "format" || name == "printf":
			if !attached {
				if index+1 >= len(args) {
					return nil, false, missingOptionArgument(name)
				}
				index++
				value = args[index]
			}
			words, printf = append(words, "-c", value), name == "printf"
		default:
			return nil, false, unknownLongOption(arg)
		}
	}
	return words, printf, nil
}

// literal writes text from FORMAT as the style has it.
func (s statStyle) literal(out *strings.Builder, text string) {
	if !s.printf {
		out.WriteString(text)
		return
	}
	for index := 0; index < len(text); index++ {
		if text[index] != '\\' {
			out.WriteByte(text[index])
			continue
		}
		index++
		switch {
		case index == len(text):
			fmt.Fprintln(s.warnings, "stat: warning: backslash at end of format")
			out.WriteByte('\\')
		case text[index] >= '0' && text[index] <= '7':
			value, end := 0, index
			for end < len(text) && end < index+3 && text[end] >= '0' && text[end] <= '7' {
				value, end = value*8+int(text[end]-'0'), end+1
			}
			out.WriteByte(byte(value))
			index = end - 1
		case text[index] == 'x' && index+1 < len(text) && isHexDigit(text[index+1]):
			value, end := byte(0), index+1
			for end < len(text) && end < index+3 && isHexDigit(text[end]) {
				digit, _ := hexValue(text[end])
				value, end = value*16+digit, end+1
			}
			out.WriteByte(value)
			index = end - 1
		default:
			if at := strings.IndexByte(`abefnrtv"\`, text[index]); at >= 0 {
				out.WriteByte("\a\b\x1b\f\n\r\t\v\"\\"[at])
				continue
			}
			fmt.Fprintf(s.warnings, "stat: warning: unrecognized escape '\\%c'\n", text[index])
			out.WriteByte(text[index])
		}
	}
}
