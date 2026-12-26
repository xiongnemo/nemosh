package applets

// `sed` matched a literal string. `s/[0-9]*//` replaced nothing and said nothing, because the
// substitution was a strings.Index search and every metacharacter stood for itself. It has POSIX
// *basic* regular expressions and GNU's extensions of them since, read by posix_regex_parse.go,
// where grep's, ed's, vi's and expr's are too:
//
//	\(a\+\)   a group, repeated
//	(a+)      three literal characters and a literal plus
//	a|b       a literal pipe; BRE has no alternation without the GNU \|
//	o\{2\}    an interval
//	\(a\)\1   a group and the same again

// sedControlEscapes are the escapes busybox's sed turns into the characters they name before
// it compiles a pattern (copy_parsing_escapes), outside a bracket and inside one.
func sedControlEscapes(key byte) (string, bool) {
	switch key {
	case 'n':
		return "\n", true
	case 't':
		return "\t", true
	case 'r':
		return "\r", true
	}
	var zero string
	return zero, false
}
