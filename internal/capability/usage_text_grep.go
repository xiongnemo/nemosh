package capability

import "strings"

// grepLong is GNU's long names for grep, in this order: those about a search with -r, which zgrep
// has not, then the others that take a value, then the rest.
var grepLong = []string{"include", "exclude", "exclude-dir",
	"regexp", "file", "max-count", "after-context", "before-context", "context", "binary-files",
	"color", "text", "line-buffered", "null-data", "byte-offset", "ignore-case", "invert-match", "word-regexp", "line-regexp",
	"extended-regexp", "fixed-strings", "basic-regexp", "perl-regexp", "count", "line-number", "only-matching",
	"files-with-matches", "files-without-match", "with-filename", "no-filename", "no-messages", "quiet", "silent", "recursive", "dereference-recursive"}

const (
	grepLongSearch = 3
	grepLongValued = 10
)

// grepUsage is the help of grep under one of its names, and of zgrep under one of its own: one
// table of what the options are, of which each has those its row declares.
func grepUsage(name, summary string) Usage {
	all := map[string]string{
		"i":             "match without regard to case",
		"n":             "prefix each line with its line number",
		"v":             "print the lines that do not match",
		"r":             "search directories, following no symlinks",
		"R":             "the same as -r",
		"l":             "print only the names of the files that match",
		"L":             "print only the names of the files that do not",
		"c":             "print only how many lines matched",
		"q":             "print nothing; report through the exit status",
		"w":             "match whole words only",
		"x":             "match whole lines only",
		"e":             "look for this pattern; more than one are looked for together",
		"f":             "look for the patterns in this file, one a line; - is stdin",
		"F":             "take the pattern as a literal string, not a regular expression",
		"E":             "take the pattern as an extended regular expression",
		"G":             "take the pattern as a basic regular expression",
		"P":             "take the pattern as Perl's syntax, lookaround, \\K and back-references with it; recursion and verbs are refused",
		"A":             "print this many lines after each that matches",
		"B":             "print this many lines before each that matches",
		"C":             "print this many lines on either side of each that matches",
		"o":             "print only the matching part of each line",
		"s":             "do not report unreadable files",
		"h":             "never prefix a line with its file name",
		"H":             "always prefix a line with its file name",
		"m":             "stop after this many matching lines",
		"a":             "read a binary file as text",
		"I":             "read a binary file as though it held no match",
		"z":             "read and write lines ended by a NUL rather than a newline",
		"b":             "print the byte offset of each line, or with -o of each match, before it",
		"color":         "colour the matching part when the output is a terminal",
		"text":          "the same as -a",
		"include":       "with -r, read only the files whose name matches this glob",
		"exclude":       "with -r, leave out the files whose name matches this glob",
		"exclude-dir":   "with -r, go into no directory whose name matches this glob",
		"line-buffered": "write each line as it is found, which is done anyway",
		"null-data":     "the same as -z",
		"byte-offset":   "the same as -b",
	}
	for long, letter := range map[string]string{"regexp": "e", "file": "f", "max-count": "m", "after-context": "A",
		"before-context": "B", "context": "C", "ignore-case": "i", "invert-match": "v", "word-regexp": "w", "line-regexp": "x",
		"extended-regexp": "E", "fixed-strings": "F", "basic-regexp": "G", "perl-regexp": "P", "count": "c", "line-number": "n",
		"only-matching": "o", "files-with-matches": "l", "files-without-match": "L", "with-filename": "H", "no-filename": "h",
		"no-messages": "s", "quiet": "q", "silent": "q", "recursive": "r", "dereference-recursive": "R"} {
		all[long] = "the same as -" + letter
	}
	all["binary-files"] = "text is -a, without-match is -I, and binary what is done anyway"
	usage := Usage{Summary: summary, Operands: "[PATTERN] [FILE]...", Options: map[string]string{}}
	row, _ := Lookup(name)
	for option, gloss := range all {
		if len(option) == 1 && strings.Contains(row.Short, option) || row.AcceptsLong(option) {
			usage.Options[option] = gloss
		}
	}
	if name[0] == 'z' {
		usage.Notes = []string{
			"Data that begins with gzip's, bzip2's or xz's magic is read through its decompressor, as zcat reads it; any other as it is, as gzip -cdf passes it.",
			"-r is refused, as gzip's zgrep refuses it.",
		}
	}
	return usage
}

// sedOptions is the help for sed's options, which it had none of.
func sedOptions() map[string]string {
	return map[string]string{
		"n":               "print only what p and the like ask for",
		"e":               "run this script; more than one, and -f's, run in order",
		"f":               "run the script in this file; - is stdin",
		"E":               "read the patterns as extended regular expressions",
		"r":               "the same as -E",
		"i":               "write each FILE back in its place, keeping the old one under the suffix attached to it, -i.bak",
		"z":               "end a line with a NUL rather than a newline",
		"b":               "read and write a CR before a newline as it is",
		"s":               "read each FILE by itself, its lines numbered from 1 and its last line $",
		"u":               "read no more than is used, and write each line as it is done: (sed -u 1q; sort)",
		"l":               "break l's lines at this length; 0 breaks none",
		"separate":        "the same as -s",
		"unbuffered":      "the same as -u",
		"line-length":     "the same as -l",
		"posix":           "taken, and changes nothing",
		"sandbox":         "refuse a script that reads or writes a file: r, R, w and W",
		"follow-symlinks": "write through a link with -i, as this sed always does",
		"version":         "say that this is not GNU sed, in busybox's words",
		"quiet":           "the same as -n",
		"silent":          "the same as -n",
		"expression":      "the same as -e",
		"file":            "the same as -f",
		"regexp-extended": "the same as -E",
		"in-place":        "the same as -i, its suffix after an =",
		"null-data":       "the same as -z",
		"zero-terminated": "the same as -z",
	}
}
