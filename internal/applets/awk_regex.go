package applets

import (
	"fmt"
	"sync"
)

// Compiling awk's regular expressions: POSIX's extended ones, leftmost and longest, read by
// posix_regex_parse.go with awk's escapes, which are escapes in a bracket too. They were given to
// Go's CompilePOSIX, which has the longest match and none of `\<`, `\>`, `\y`, `\B`, `\w` or `\s`:
// `/\<abc\>/` looked for the text <abc>.
// awkRegexCache keeps compiled patterns, because a dynamic regex -- `$0 ~ x` -- is
// recompiled on every record otherwise, and that is the inner loop of most programs.
var awkRegexCache sync.Map

func compileAwkRegex(pattern string) (*posixRegex, error) {
	if cached, ok := awkRegexCache.Load(pattern); ok {
		switch value := cached.(type) {
		case *posixRegex:
			return value, nil
		case error:
			return nil, value
		}
	}
	compiled, err := compilePosix(pattern, rxSyntax{extended: true, awk: true}, rxOptions{})
	if err != nil {
		// The failure is cached too: a bad dynamic pattern in a loop would otherwise
		// pay for the parse on every record just to fail again.
		wrapped := fmt.Errorf("bad regular expression /%s/: %v", pattern, err)
		awkRegexCache.Store(pattern, wrapped)
		return nil, wrapped
	}
	awkRegexCache.Store(pattern, compiled)
	return compiled, nil
}

// awkMatches reports whether a pattern matches, which is what `~` and a regex pattern ask.
func awkMatches(text, pattern string) (bool, error) {
	compiled, err := compileAwkRegex(pattern)
	if err != nil {
		return false, err
	}
	return compiled.MatchString(text), nil
}
