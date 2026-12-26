package applets

import (
	"context"
	"fmt"
	"io"
	"path"
	"regexp"
	"strings"
)

// grep's long options: GNU's, which busybox's grep does not have.
//
// `grep -rn --include='*.go' foo .` is the line people type after years of GNU grep, and it was
// `unknown option -- include=*.go`. busybox-w32 refuses it too, so these are an extension past the
// reference rather than a correction to match it, measured against GNU grep: --include,
// --exclude and --exclude-dir, which name what a search reads; -a and -I, which say what to do
// with a binary file (grep_binary.go); and --color, which now colours (grep_color.go) where it
// was accepted and did nothing.

// grepNameFilters are the globs that choose what -r reads, each matched against a base name as
// GNU matches them: --include and --exclude against a file's, --exclude-dir against a
// directory's. Several of one are any of them.
type grepNameFilters struct {
	include    []string
	exclude    []string
	excludeDir []string
}

// takesFile reports whether a file of this base name is read: not excluded, and included when
// any --include was given.
func (f grepNameFilters) takesFile(base string) bool {
	if matchesAnyGlob(f.exclude, base) {
		return false
	}
	return len(f.include) == 0 || matchesAnyGlob(f.include, base)
}

// takesDirectory reports whether -r goes into a directory of this base name.
func (f grepNameFilters) takesDirectory(base string) bool {
	return !matchesAnyGlob(f.excludeDir, base)
}

func matchesAnyGlob(globs []string, base string) bool {
	for _, glob := range globs {
		if matched, err := path.Match(glob, base); err == nil && matched {
			return true
		}
	}
	return false
}

// perlPatternRefusal is -P's pattern compiled as RE2 reads Perl's syntax, which takes \d, \w, \s,
// \b, lazy quantifiers, (?i) and named groups as Perl does. What it refuses is said by name where
// it is the Perl a -P pattern leans on most: lookaround and backreferences, which RE2 has not got
// by design, since matching with them can take exponential time. Refused, status 2, rather than
// matched some other way.
func perlPatternRefusal(pattern string) error {
	_, err := regexp.Compile(pattern)
	switch {
	case err == nil:
		return nil
	case strings.Contains(pattern, "(?=") || strings.Contains(pattern, "(?!") ||
		strings.Contains(pattern, "(?<=") || strings.Contains(pattern, "(?<!"):
		return fmt.Errorf("-P: %s: lookaround is Perl's, and this grep matches with RE2, which has none", pattern)
	case hasBackreference(pattern):
		return fmt.Errorf("-P: %s: a backreference is Perl's, and this grep matches with RE2, which has none", pattern)
	}
	return asBadRegex(pattern, err)
}

// hasBackreference is whether pattern holds a \1 to \9 that no backslash escapes. A scan rather
// than a regular expression, which would be compiled before main on every start.
func hasBackreference(pattern string) bool {
	for index := 0; index+1 < len(pattern); index++ {
		if pattern[index] != '\\' {
			continue
		}
		if next := pattern[index+1]; next >= '1' && next <= '9' {
			return true
		}
		index++
	}
	return false
}

// grepLongNames are GNU's, those with a letter given it by grepLongLetter.
var grepLongNames = []string{"after-context", "basic-regexp", "before-context", "binary-files", "byte-offset", "color",
	"context", "count", "dereference-recursive", "exclude", "exclude-dir", "extended-regexp", "file", "files-with-matches",
	"files-without-match", "fixed-strings", "ignore-case", "include", "invert-match", "line-buffered", "line-number",
	"line-regexp", "max-count", "no-filename", "no-messages", "null-data", "only-matching", "perl-regexp", "quiet",
	"recursive", "regexp", "silent", "text", "with-filename", "word-regexp"}

func grepLongLetter(name string) byte {
	switch name {
	case "after-context", "before-context", "context":
		return name[0] &^ 0x20
	case "basic-regexp":
		return 'G'
	case "extended-regexp", "perl-regexp":
		return name[0] &^ 0x20
	case "fixed-strings":
		return 'F'
	case "regexp":
		return 'e'
	case "dereference-recursive":
		return 'R'
	case "files-with-matches":
		return 'l'
	case "files-without-match":
		return 'L'
	case "invert-match":
		return 'v'
	case "line-regexp":
		return 'x'
	case "no-filename":
		return 'h'
	case "no-messages":
		return 's'
	case "silent", "quiet":
		return 'q'
	case "null-data":
		return 'z'
	case "text":
		return 'a'
	case "with-filename":
		return 'H'
	case "line-number":
		return 'n'
	case "byte-offset", "count", "file", "ignore-case", "max-count", "only-matching", "recursive", "word-regexp":
		return name[0]
	}
	return 0
}

// parseGrepLongOption reads one long option, and the next argument when it is the option's
// value and was not joined to it with `=`, as getopt_long takes either, the name by any beginning
// no other shares. It answers how many arguments it used.
func parseGrepLongOption(ctx context.Context, args []string, index int, flags *grepFlags, stdin io.Reader) (int, error) {
	arg := args[index]
	given, value, present := strings.Cut(arg[2:], "=")
	if given == "colour" {
		// GNU's other spelling, accepted and not offered: offered, --col and Tab stopped at --colo.
		given = "color"
	}
	name, err := uniqueLongName(grepLongNames, given)
	if err != nil {
		return 0, err
	}
	letter := grepLongLetter(name)
	valued := letter != 0 && strings.IndexByte(grepValuedLetters, letter) >= 0
	switch name {
	case "":
		return 0, unknownLongOption(arg)
	case "color":
		// An absent value is always, as GNU and busybox read it; a separate word is not its
		// value, since --color takes an optional argument.
		flags.color, err = parseColorWhen(value, present)
		return 1, err
	case "include", "exclude", "exclude-dir", "binary-files":
		valued = true
	}
	used := 1
	switch {
	case valued && !present:
		if index+1 >= len(args) {
			return 0, missingOptionArgument(name)
		}
		value, used = args[index+1], 2
	case !valued && present:
		return 0, optionTakesNoArgument(name)
	}
	switch {
	case letter != 0 && valued:
		return used, applyGrepValue(ctx, letter, value, flags, stdin)
	case letter != 0:
		return used, parseGrepFlags(string(letter), flags)
	}
	switch name {
	case "include":
		flags.names.include = append(flags.names.include, value)
	case "exclude":
		flags.names.exclude = append(flags.names.exclude, value)
	case "exclude-dir":
		flags.names.excludeDir = append(flags.names.excludeDir, value)
	case "binary-files":
		switch value {
		case "text":
			return used, parseGrepFlags("a", flags)
		case "without-match":
			return used, parseGrepFlags("I", flags)
		case "binary":
			return used, nil
		}
		return 0, fmt.Errorf("unknown binary-files type")
	}
	// --line-buffered: each line is written as it is found, to whatever stdout is, so `tail -f log |
	// grep --line-buffered x | ...` shows a line while the log is still open: asked for, and done.
	return used, nil
}
