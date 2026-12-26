package applets

import (
	"fmt"
	"strings"
)

// GNU's long options for the checksum family, which busybox's has not, taken out of the words
// before busybox's letters are read: --check, --status, --warn, --binary and --text are -c, -s,
// -w, -b and -t, and --quiet, --ignore-missing and --strict have no letter. Each by any
// beginning no other shares, so --st is ambiguous, as in GNU's.
//
// --quiet leaves out the OK lines, and --ignore-missing passes over a file that is not there,
// a list in which nothing was verified failing with `no file was verified`, as GNU's does.
// --strict is what busybox's -c does anyway: a line it cannot read fails the list. GNU's --tag
// and -z are not here.

var checksumLongNames = []string{"binary", "check", "ignore-missing", "quiet", "status", "strict", "text", "warn"}

// checksumGNU is what the long options with no letter asked for; first is the first of them
// given, which without -c is refused by name, as GNU refuses it.
type checksumGNU struct {
	quiet, ignoreMissing bool
	first                string
}

// checksumLongOptions takes the long options out of args, up to a `--`, and gives back the words
// left for busybox's letters, the long names that have one put back as it.
func checksumLongOptions(args []string) ([]string, checksumGNU, error) {
	var gnu checksumGNU
	rest := make([]string, 0, len(args))
	for index, arg := range args {
		if arg == "--" {
			rest = append(rest, args[index:]...)
			break
		}
		if !strings.HasPrefix(arg, "--") {
			rest = append(rest, arg)
			continue
		}
		given, _, attached := strings.Cut(arg[2:], "=")
		name, err := uniqueLongName(checksumLongNames, given)
		if err != nil {
			return nil, gnu, err
		}
		if name == "" {
			return nil, gnu, unknownLongOption(arg)
		}
		if attached {
			return nil, gnu, optionTakesNoArgument(name)
		}
		switch name {
		case "quiet", "ignore-missing", "strict":
			gnu.quiet = gnu.quiet || name == "quiet"
			gnu.ignoreMissing = gnu.ignoreMissing || name == "ignore-missing"
			if gnu.first == "" {
				gnu.first = name
			}
		default:
			rest = append(rest, "-"+name[:1])
		}
	}
	return rest, gnu, nil
}

// withoutCheck is the refusal of a long option that says how -c reports, given without -c.
func (gnu checksumGNU) withoutCheck() error {
	if gnu.first == "" {
		return nil
	}
	return fmt.Errorf("the --%s option is meaningful only when verifying checksums", gnu.first)
}
