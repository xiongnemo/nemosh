package applets

import "fmt"

// sortLongOnly is GNU's sort options that no letter spells: --parallel, taken and ignored as the
// buffer size and the temporary directory are, and --sort=WORD.
const sortLongOnly = " parallel=\x01 sort=\x02"

// sortLongLetters gives options the letters that --sort=WORD, --check[=WHEN] and GNU's -C are, and
// answers whether a check says nothing: -C, --check=quiet and --check=silent.
func sortLongLetters(options appletOptions) (quiet bool, err error) {
	if word := options.value(2); options.has(2) {
		letter := byte(0)
		switch word {
		case "general-numeric":
			letter = 'g'
		case "human-numeric":
			letter = 'h'
		case "month":
			letter = 'M'
		case "numeric":
			letter = 'n'
		case "random":
			letter = 'R'
		case "version":
			letter = 'V'
		default:
			return false, fmt.Errorf("invalid argument '%s' for '--sort'", word)
		}
		options.given[letter] = true
	}
	if options.has('C') {
		options.given['c'], quiet = true, true
	}
	if options.last("cC") == 'c' {
		switch when := options.value('c'); when {
		case "quiet", "silent":
			quiet = true
		case "", "diagnose-first":
			quiet = false
		default:
			return false, fmt.Errorf("invalid argument '%s' for '--check'", when)
		}
	}
	return quiet, nil
}
