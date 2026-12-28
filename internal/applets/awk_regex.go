package applets

import "fmt"

// Compiling awk's regular expressions: POSIX's extended ones, leftmost and longest, read by
// posix_regex_parse.go with awk's escapes, which are escapes in a bracket too. They were given to
// Go's CompilePOSIX, which has the longest match and none of `\<`, `\>`, `\y`, `\B`, `\w` or `\s`:
// `/\<abc\>/` looked for the text <abc>.
// awkRegexCache keeps compiled patterns, because a dynamic regex -- `$0 ~ x` -- is
// recompiled on every record otherwise, and that is the inner loop of most programs.
var awkRegexCache = regexCache{most: 64}

func compileAwkRegex(pattern string) (*posixRegex, error) {
	return awkRegexCache.compile(pattern, func() (*posixRegex, error) {
		compiled, err := compilePosix(pattern, rxSyntax{extended: true, awk: true}, rxOptions{})
		if err != nil {
			return nil, fmt.Errorf("bad regular expression /%s/: %v", pattern, err)
		}
		return compiled, nil
	})
}

// awkMatches reports whether a pattern matches, which is what `~` and a regex pattern ask.
func awkMatches(text, pattern string) (bool, error) {
	compiled, err := compileAwkRegex(pattern)
	if err != nil {
		return false, err
	}
	return compiled.MatchString(text), nil
}
