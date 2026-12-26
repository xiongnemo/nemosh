package applets

import (
	"errors"
	"strings"
)

// splitNamer hands out split's file names in turn: PREFIX, a suffix of suffixLen characters,
// and GNU's --additional-suffix. With no alphabet the suffix is busybox's letters, counted by
// nextSplitName; GNU's -d and -x count through digits and hexadecimal digits instead, from 0 or
// from --numeric-suffixes=FROM, and when no -a fixed the length, widen as GNU's next_file_name
// does rather than run out: after x89 comes x9000, the 9 kept and one digit more after it.
type splitNamer struct {
	name      []byte
	suffixLen int
	alphabet  string
	auto      bool
	extra     string
	started   bool
}

func newSplitNamer(spec splitSpec) *splitNamer {
	first := "a"
	if spec.alphabet != "" {
		first = spec.alphabet[:1]
	}
	name := []byte(spec.prefix + strings.Repeat(first, spec.suffixLen))
	copy(name[len(name)-len(spec.start):], spec.start)
	return &splitNamer{name: name, suffixLen: spec.suffixLen, alphabet: spec.alphabet, auto: spec.auto, extra: spec.extra}
}

// next is the next name, or an error once there are none: busybox's words for its letters,
// GNU's for its digits.
func (n *splitNamer) next() (string, error) {
	if n.started {
		ok := false
		if n.alphabet == "" {
			ok = nextSplitName(n.name, n.suffixLen)
		} else {
			n.name, n.suffixLen, ok = nextSuffixName(n.name, n.suffixLen, n.alphabet, n.auto)
		}
		switch {
		case !ok && n.alphabet == "":
			return "", errors.New("suffixes exhausted")
		case !ok:
			return "", errors.New("output file suffixes exhausted")
		}
	}
	n.started = true
	return string(n.name) + n.extra, nil
}

// nextSuffixName is GNU's next_file_name: the last suffixLen bytes of name counted up through
// alphabet. When auto, a first character that reaches alphabet's last joins the prefix, and the
// suffix starts again one longer.
func nextSuffixName(name []byte, suffixLen int, alphabet string, auto bool) ([]byte, int, bool) {
	first := len(name) - suffixLen
	for at := len(name) - 1; at >= first; at-- {
		next := strings.IndexByte(alphabet, name[at]) + 1
		if auto && at == first && next == len(alphabet)-1 {
			name[at] = alphabet[next]
			return append(name[:at+1], strings.Repeat(alphabet[:1], suffixLen+1)...), suffixLen + 1, true
		}
		if next < len(alphabet) {
			name[at] = alphabet[next]
			return name, suffixLen, true
		}
		name[at] = alphabet[0]
	}
	return name, suffixLen, false
}

// nextSplitName is busybox's next_file: the suffix's last letter counted up, a z carrying into
// the letter before it, and false once every letter is z. With -a 0 it counts up PREFIX's last
// character, as busybox's does.
func nextSplitName(name []byte, suffixLen int) bool {
	for at := 1; ; at++ {
		if name[len(name)-at] < 'z' {
			name[len(name)-at]++
			return true
		}
		if at+1 > suffixLen {
			return false
		}
		name[len(name)-at] = 'a'
	}
}
