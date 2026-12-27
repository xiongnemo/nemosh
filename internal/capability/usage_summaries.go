package capability

import (
	"sort"
	"strings"
)

// Summary is a command's name and the line that says what it does, which man -k and whatis list.
type Summary struct{ Name, Line string }

// Summaries is every command with help, the applets' and the builtins', in name order, each line
// as man-db's descriptions read: lower case to begin and no full stop.
func Summaries() []Summary {
	var summaries []Summary
	for name := range usageTables().entries {
		line := About(name)
		if line != "" {
			line = strings.ToLower(line[:1]) + line[1:]
		}
		summaries = append(summaries, Summary{Name: name, Line: line})
	}
	sort.Slice(summaries, func(a, b int) bool { return summaries[a].Name < summaries[b].Name })
	return summaries
}
