package capability

import "strings"

// About is one line about a command, its help's first, or "" for one this shell has none for.
func About(name string) string { return strings.TrimSuffix(summaryOf(name), ".") }

// AboutOption is what a command's help says of an option, given with its dashes, or "". One that is `the same
// as -a` is said as -a is: beside a list of them, that is what is asked.
func AboutOption(name, option string) string {
	about := glossOf(name, strings.TrimLeft(option, "-"))
	if row, _ := Lookup(name); about == "" {
		if letter := row.letterNamed(strings.TrimPrefix(option, "--")); letter != 0 {
			about = glossOf(name, string(rune(letter)))
		}
	}
	// -R is `the same as -r` in its turn; what says more than that, `as -L, -lN`, is left as it is.
	for range 3 {
		other, same := strings.CutPrefix(strings.TrimPrefix(about, "the same "), "as -")
		if !same {
			break
		}
		said := glossOf(name, strings.TrimLeft(other, "-"))
		if said == "" {
			break
		}
		about = said
	}
	return about
}
