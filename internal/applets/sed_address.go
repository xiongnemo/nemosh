package applets

// Addresses: which lines a command applies to.
//
// sed was an `s///` filter and nothing else, so `sed -n '5,10p'` and
// `sed '/x/d'` -- the two things people actually type -- did not run.
//
//	5        line five
//	$        the last line
//	/re/     every line matching; \|re| with a delimiter of its own; /re/I, any case
//	2,4      lines two to four
//	2,$      line two to the end
//	/a/,/b/  from a match on a to the next match on b
//	/a/,+2   a match on a and the two lines after it, busybox's and GNU's
//	1~2      every second line from the first, GNU's, and 2,~4 to the next multiple of four
//	5!       every line except five

// sedAddress selects lines. A zero value selects all of them, which is what an
// address-less command means.
type sedAddress struct {
	start sedEndpoint
	// end is the second half of a range, present only for `a,b`.
	end    sedEndpoint
	ranged bool
	// negated is the trailing `!`.
	negated bool
	// active tracks an open range between lines, which is why a program is
	// executed through a pointer: a range's state is per run, not per command.
	active bool
	// following is the N of `,+N`, which ends the range N lines after the line that
	// opened it, the line until; it was refused as no address after the comma. Under multiple it
	// is `,~N`'s, and the range ends at the next line whose number N divides.
	following, until   int
	relative, multiple bool
}

// sedEndpoint is one side of an address: a line number, the last line, or a
// pattern.
type sedEndpoint struct {
	line int
	last bool
	// matching is a pattern, and pattern nil the empty one, `//`, which is the last pattern used.
	matching bool
	pattern  *posixRegex
	// zero is the 0 of GNU's `0,/re/`, before the first line, which no line matches.
	zero bool
	// stepped is `first~step`, whose first is line.
	stepped bool
	step    int
}

// sedLine is a line an address is asked of. Whether it is the last is asked of the stream, since
// answering reads the line after; see sedStream.AtLast.
type sedLine struct {
	text   string
	number int
	stream *sedStream
	last   *sedLastPattern
}

// sedLastPattern is the pattern last matched against, which `//` and `s//x/` use again, whether or
// not it matched: `/foo/s//bar/`.
type sedLastPattern struct{ re *posixRegex }

// use is re, noted as the last, or for the empty pattern the last itself.
func (l *sedLastPattern) use(re *posixRegex) *posixRegex {
	if re != nil {
		l.re = re
	}
	return l.re
}

func (e sedEndpoint) empty() bool {
	return e.line == 0 && !e.last && !e.matching && !e.zero && !e.stepped
}

// matches reports whether an endpoint selects this line.
func (e sedEndpoint) matches(at sedLine) bool {
	switch {
	case e.matching:
		re := at.last.use(e.pattern)
		return re != nil && re.MatchString(at.text)
	case e.last:
		return at.stream.AtLast()
	case e.stepped && e.step > 0:
		return at.number >= e.line && (at.number-e.line)%e.step == 0
	}
	return e.line == at.number
}

// numbered is whether the endpoint is a plain line number, which a range may have passed already.
func (e sedEndpoint) numbered() bool { return !e.matching && !e.last && !e.stepped }

// selects reports whether the command runs on this line, advancing any open
// range as it goes.
//
// A range that never sees its closing address runs to the end of the input,
// which is what both references do: `sed -n '/c/,/nosuch/p'` prints from the
// first c onward rather than nothing.
func (a *sedAddress) selects(at sedLine) bool {
	return a.selectsBeforeNegation(at) != a.negated
}

func (a *sedAddress) selectsBeforeNegation(at sedLine) bool {
	if a.start.empty() {
		// No address at all: every line.
		return true
	}
	if !a.ranged {
		return a.start.matches(at)
	}
	if a.start.zero && at.number == 1 {
		// Open before the first line, so the first can close it.
		a.active = true
	}
	if a.active && a.relative {
		a.active = at.number < a.until
		return true
	}
	if a.active {
		// The closing address is tested on a *later* line than the opening one,
		// so a one-line range like `2,2` still spans one line rather than
		// closing on itself immediately. A numeric end already passed means the
		// range closes here too, which is what keeps `4,2p` to one line.
		if a.end.matches(at) || a.end.numbered() && a.end.line <= at.number {
			a.active = false
		}
		return true
	}
	if !a.start.matches(at) {
		return false
	}
	if a.relative {
		a.until = at.number + a.following
		if a.multiple && a.following > 0 {
			a.until -= at.number % a.following
		}
		a.active = a.until > at.number
		return true
	}
	// A numeric end at or before the start makes the range one line long,
	// so it is closed at once rather than left open to the end of the input.
	a.active = !a.end.numbered() || a.end.line > at.number
	return true
}

// atRangeEnd reports whether the line just selected is the last of a consecutive
// run this address will select.
//
// Only `c` needs it, and it needs it for a real reason: on a range, `c` prints its
// text once as the range closes rather than once per line, so
// `sed '1,2c\once'` answers a single `once`. A non-ranged address selects one
// line at a time, so every selection is its own end.
//
// Called after selects(), which is what leaves `active` describing the range's
// state *after* this line.
func (a *sedAddress) atRangeEnd() bool { return !a.ranged || !a.active }
