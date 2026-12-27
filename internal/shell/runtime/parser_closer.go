package runtime

import "strings"

// Recognising a compound closer that carries a redirection. Split from parser.go to stay
// under the 250-line ceiling.

// splitCompoundCloser reads a closer with a suffix: `done < file` gives `done` and
// `< file`.
//
// The suffix has to begin with a redirection or a pipe. `done extra` is not a closer
// with a suffix, it is a syntax error, and calling it one here would hide the mistake.
func splitCompoundCloser(line string) (string, string, bool) {
	for _, closer := range [...]string{"fi", "done", "esac"} {
		rest, ok := strings.CutPrefix(line, closer)
		if !ok || rest == "" {
			continue
		}
		if rest[0] != ' ' && rest[0] != '	' && rest[0] != '<' && rest[0] != '>' && rest[0] != '|' && rest[0] != '&' {
			continue
		}
		suffix := strings.TrimSpace(rest)
		if suffix == "" {
			continue
		}
		// A redirection may name its descriptor: `done 2>/dev/null`. Skipping the
		// digits is what lets the check below see the `>`.
		digits := 0
		for digits < len(suffix) && suffix[digits] >= '0' && suffix[digits] <= '9' {
			digits++
		}
		if digits > 0 && digits < len(suffix) && strings.ContainsAny(suffix[digits:digits+1], "<>") {
			return closer, suffix, true
		}
		// Or a variable to put one in, `done {fd}>log`, bash's.
		if name, after, ok := strings.Cut(suffix, "}"); ok && isDescriptorName(name+"}") && after != "" && strings.ContainsAny(after[:1], "<>") {
			return closer, suffix, true
		}
		// A redirection, a pipe, an and-or operator, or an `&` with a command after it, as in
		// `done & echo x` and `done &> log`, which both references run. They were "missing
		// done". A bare `&` is not here: that is a background compound, which
		// trailingBackground already handles.
		if !strings.ContainsAny(suffix[:1], "<>|&") || suffix == "&" {
			continue
		}
		return closer, suffix, true
	}
	return "", "", false
}
