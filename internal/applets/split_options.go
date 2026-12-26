package applets

import (
	"errors"
	"fmt"
	"strings"
)

// splitLongNames is GNU split's long options that are a letter's.
const splitLongNames = "lines=l bytes=b suffix-length=a number=n elide-empty-files=e"

// splitLongOptionNames is every long option split takes, which a prefix is matched against as
// getopt_long matches it: --num is ambiguous, --numb is --number and --nume --numeric-suffixes.
var splitLongOptionNames = [...]string{"lines", "bytes", "suffix-length", "number", "elide-empty-files", "numeric-suffixes", "hex-suffixes", "additional-suffix"}

// splitGNU is what GNU's long options say that no letter can: --numeric-suffixes=FROM and
// --hex-suffixes=FROM, whose value is optional, so the next word is never taken for it, and
// --additional-suffix=SUFFIX, which has no letter.
type splitGNU struct {
	start, extra string
}

// splitLongOptions takes those three out of args, leaving -d or -x where a suffix option was so
// that of -d and -x the last still wins, and writes any other long option out whole for the
// option parser, which reports one it does not know.
func splitLongOptions(args []string) ([]string, splitGNU, error) {
	var gnu splitGNU
	words := make([]string, 0, len(args))
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			return append(words, args[index:]...), gnu, nil
		}
		if !strings.HasPrefix(arg, "--") {
			words = append(words, arg)
			continue
		}
		given, value, attached := strings.Cut(arg[2:], "=")
		name, err := splitLongName(given)
		switch {
		case err != nil:
			return nil, gnu, err
		case name == "numeric-suffixes" || name == "hex-suffixes":
			decimal := name == "numeric-suffixes"
			words = append(words, "-x")
			if decimal {
				words[len(words)-1] = "-d"
			}
			if attached {
				if gnu.start, err = splitStart(value, decimal); err != nil {
					return nil, gnu, err
				}
			}
		case name == "additional-suffix":
			if !attached {
				if index+1 >= len(args) {
					return nil, gnu, missingOptionArgument(name)
				}
				index++
				value = args[index]
			}
			if strings.ContainsAny(value, `/\`) {
				return nil, gnu, fmt.Errorf("invalid suffix '%s', contains directory separator", value)
			}
			gnu.extra = value
		case name != "":
			words = append(words, "--"+name+strings.TrimPrefix(arg, "--"+given))
		default:
			words = append(words, arg)
		}
	}
	return words, gnu, nil
}

func splitLongName(given string) (string, error) {
	found := ""
	for _, name := range splitLongOptionNames {
		switch {
		case name == given:
			return name, nil
		case given != "" && strings.HasPrefix(name, given) && found != "":
			return "", ambiguousOption(given)
		case given != "" && strings.HasPrefix(name, given):
			found = name
		}
	}
	return found, nil
}

// splitStart is FROM, which must be digits of the suffix's own, without its leading zeros.
func splitStart(value string, decimal bool) (string, error) {
	digits, kind := "0123456789abcdef", "hexadecimal"
	if decimal {
		digits, kind = "0123456789", "numerical"
	}
	if value == "" || strings.Trim(value, digits) != "" {
		return "", fmt.Errorf("'%s': invalid start value for %s suffix", value, kind)
	}
	for len(value) > 1 && value[0] == '0' {
		value = value[1:]
	}
	return value, nil
}

// gnuSuffix settles what GNU's options do to the names: -d or -x, the last given, chooses the
// digits; -n needs as many characters as its N files take, -a refused if it gives fewer; and
// with neither -a, nor -n, nor a FROM, digits widen rather than run out. busybox's -a 0, which
// counts up PREFIX itself, is GNU's no -a at all once a GNU option is given.
func (spec *splitSpec) gnuSuffix(options appletOptions, suffixGiven bool) error {
	switch options.last("dx") {
	case 'd':
		spec.alphabet = "0123456789"
	case 'x':
		spec.alphabet = "0123456789abcdef"
	}
	if spec.suffixLen == 0 && (spec.alphabet != "" || spec.chunks != nil) {
		spec.suffixLen, suffixGiven = 2, false
	}
	spec.auto = spec.alphabet != "" && !suffixGiven && spec.start == "" && spec.chunks == nil
	if spec.chunks != nil {
		base := len(spec.alphabet)
		if base == 0 {
			base = 26
		}
		needed := spec.chunks.suffixNeeded(base, spec.start)
		if suffixGiven && spec.suffixLen < needed {
			return fmt.Errorf("the suffix length needs to be at least %d", needed)
		}
		if !suffixGiven {
			spec.suffixLen = max(2, needed)
		}
	}
	if len(spec.start) > spec.suffixLen {
		return errors.New("numerical suffix start value is too large for the suffix length")
	}
	return nil
}
