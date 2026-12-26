package applets

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// sedParser reads a script. seen is whether a pattern has been read, before which `//` has none to
// be the same as.
type sedParser struct {
	extended bool
	// sandbox refuses the commands that touch a file.
	sandbox bool
	seen    bool
}

// address reads the address in front of a command, returning what is
// left of the script. Blanks may stand around a comma and a `!`, as GNU's sed lets them.
func (p *sedParser) address(script string) (sedAddress, string, error) {
	var address sedAddress
	start, rest, found, err := p.endpoint(script)
	if err != nil || !found {
		return address, rest, err
	}
	address.start = start
	rest = strings.TrimLeft(rest, " \t")
	if strings.HasPrefix(rest, ",") {
		address.ranged = true
		if rest, err = p.rangeEnd(&address, strings.TrimLeft(rest[1:], " \t")); err != nil {
			return address, "", err
		}
		// A third comma is left alone deliberately, so it reaches the command
		// check and is reported as `unsupported command ,` -- which is what
		// busybox says for `1,2,3p`.
	}
	// 0 is no line. GNU says so, and busybox instead lets it parse as no address at all, so
	// `sed -n '0p'` prints *every* line -- measured, and a quirk rather than a rule worth copying.
	// GNU's one use of it is `0,/re/`: a range open before the first line, so that line can
	// end it, where `1,/re/` opens on it and looks for the next match.
	if start.zero && (!address.ranged || !address.end.matching) {
		return address, "", errors.New("invalid usage of line address 0")
	}
	rest = strings.TrimLeft(rest, " \t")
	if strings.HasPrefix(rest, "!") {
		address.negated = true
		rest = strings.TrimLeft(rest[1:], " \t")
	}
	if address.negated && strings.HasPrefix(rest, "!") {
		return address, "", errors.New("multiple `!'s")
	}
	return address, rest, nil
}

// rangeEnd reads what follows a range's comma: `+N` and `~N`, as busybox reads the first and GNU
// both, digits after the sign, or an address.
func (p *sedParser) rangeEnd(address *sedAddress, rest string) (string, error) {
	if len(rest) > 1 && (rest[0] == '+' || rest[0] == '~') && isDecimalDigit(rest[1]) {
		following, remainder, err := sedNumber(rest[1:])
		address.relative, address.following, address.multiple = true, following, rest[0] == '~'
		return remainder, err
	}
	end, remainder, found, err := p.endpoint(rest)
	if err != nil {
		return "", err
	}
	if !found {
		// busybox's wording, measured: `sed -n '2,p'` answers
		// `sed: no address after comma`.
		return "", errors.New("no address after comma")
	}
	address.end = end
	if end.zero {
		// A line already passed when the range opens, which makes it one line long.
		address.end = sedEndpoint{}
	}
	return remainder, nil
}

// sedNumber reads the digits text begins with.
func sedNumber(text string) (int, string, error) {
	end := 0
	for end < len(text) && isDecimalDigit(text[end]) {
		end++
	}
	value, err := strconv.Atoi(text[:end])
	if err != nil {
		return 0, "", fmt.Errorf("invalid address: %s", text[:end])
	}
	return value, text[end:], nil
}

// endpoint reads one line number, `first~step`, `$`, `/pattern/`, or `\cpatternc`, whose delimiter
// is whatever follows the backslash. A pattern may have I after it, for any case, and M, for ^ and
// $ at each line of the pattern space.
func (p *sedParser) endpoint(script string) (sedEndpoint, string, bool, error) {
	var endpoint sedEndpoint
	if script == "" {
		return endpoint, script, false, nil
	}
	switch char := script[0]; {
	case char == '$':
		endpoint.last = true
		return endpoint, script[1:], true, nil
	case isDecimalDigit(char):
		value, rest, err := sedNumber(script)
		if err != nil {
			return endpoint, "", false, err
		}
		endpoint.line, endpoint.zero = value, value == 0
		if len(rest) > 1 && rest[0] == '~' && isDecimalDigit(rest[1]) {
			endpoint.stepped = true
			if endpoint.step, rest, err = sedNumber(rest[1:]); err != nil {
				return endpoint, "", false, err
			}
			endpoint.zero = value == 0 && endpoint.step == 0
		}
		return endpoint, rest, true, nil
	case char == '/', char == '\\' && len(script) > 1:
		if char == '\\' {
			script = script[1:]
		}
		pattern, rest, err := readSedRegex(script[1:], script[0])
		if err != nil {
			return endpoint, "", false, err
		}
		var options rxOptions
		for ; rest != "" && (rest[0] == 'I' || rest[0] == 'M'); rest = rest[1:] {
			options.fold = options.fold || rest[0] == 'I'
			options.multiline = options.multiline || rest[0] == 'M'
		}
		endpoint.matching = true
		endpoint.pattern, err = p.pattern(pattern, options)
		return endpoint, rest, err == nil, err
	}
	return endpoint, script, false, nil
}

// pattern compiles one, or is nil for the empty one, which is the last one used.
func (p *sedParser) pattern(pattern string, options rxOptions) (*posixRegex, error) {
	if pattern == "" {
		if !p.seen {
			return nil, errors.New("no previous regular expression")
		}
		return nil, nil
	}
	p.seen = true
	return compileSedPattern(pattern, p.extended, options)
}

// readSedDelimited reads an s replacement or a y string up to its closing delimiter, and
// requires that the delimiter is actually there -- an unterminated `/a` is an error rather
// than text running to the end of the script.
//
// The end is found as busybox's index_of_next_unescaped_regexp_delim finds it: a backslash
// escapes the character after it, whatever it is, so `\\` is a pair and the `/` after it ends
// `s/$/\\/`. That was read as a backslash and an escaped delimiter, and refused as unmatched.
// What is kept is copy_parsing_escapes': `\n`, `\t` and `\r` are the characters, and the
// delimiter escaped is the delimiter, but for `&`, where `\&` stays escaped and so a literal
// ampersand in a replacement, busybox's and GNU's `s&8&\&&`. Any other escape is kept whole.
func readSedDelimited(script string, delimiter byte) (string, string, error) {
	var text strings.Builder
	for index := 0; index < len(script); index++ {
		char := script[index]
		switch {
		case char == delimiter:
			return text.String(), script[index+1:], nil
		case char == '\\' && index+1 < len(script):
			index++
			if control, ok := sedControlEscapes(script[index]); ok {
				text.WriteString(control)
			} else if script[index] == delimiter && delimiter != '&' {
				text.WriteByte(delimiter)
			} else {
				text.WriteString(script[index-1 : index+1])
			}
		default:
			text.WriteByte(char)
		}
	}
	// busybox's wording, measured: `sed -n '/a'` answers `sed: unmatched '/'`.
	return "", "", fmt.Errorf("unmatched '%c'", delimiter)
}

// readSedRegex is readSedDelimited for a regular expression, scanned as busybox's
// index_of_next_unescaped_regexp_delim scans one: a bracket expression is opaque, so the
// delimiter inside one is a member of it, and `s/[/]/_/` replaces a slash where it ended the
// pattern at the bracket's slash. A `]` just after the `[` or `[^` is a member, not the end, and
// the delimiter escaped is the delimiter, in a bracket or out, as busybox's copy_parsing_escapes
// has it.
func readSedRegex(script string, delimiter byte) (string, string, error) {
	var text strings.Builder
	bracket := -1
	for index := 0; index < len(script); index++ {
		char := script[index]
		if char == '\\' && index+1 < len(script) && script[index+1] == delimiter {
			text.WriteByte(delimiter)
			index++
			continue
		}
		switch {
		case bracket >= 0:
			if char == ']' && index != bracket+1 && !(index == bracket+2 && script[index-1] == '^') {
				bracket = -1
			}
		case char == '\\' && index+1 < len(script):
			// An escape outside a bracket is two characters of the pattern, whatever the second.
			text.WriteByte(char)
			index++
			char = script[index]
		case char == '[':
			bracket = index
		case char == delimiter:
			return text.String(), script[index+1:], nil
		}
		text.WriteByte(char)
	}
	return "", "", fmt.Errorf("unmatched '%c'", delimiter)
}

// compileSedPattern compiles a pattern of sed's, an extended one under -E, with sed's own escapes,
// \n and \x41, read in a bracket as outside one.
func compileSedPattern(pattern string, extended bool, options rxOptions) (*posixRegex, error) {
	return compilePosix(pattern, rxSyntax{extended: extended, controls: true}, options)
}
