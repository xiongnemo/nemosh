package applets

import (
	"regexp"
	"regexp/syntax"
	"sync"
	"unicode/utf8"
)

// rxTable finds what a pattern matches by a table: a state is every place in the pattern a match
// could have got to, and a character takes it to one other. Go's regexp goes over a line once for
// each place a match could begin, with a mark for each step, and `grep '[0-9][0-9]*x'`, `sed` and
// awk's gsub took two to four times as long as busybox's over the same 20 MB; with this they take
// less. It says where a match is and not where its groups are, which are Go's to say, of the match
// alone.
//
// A state is made when text first leads to it, and there are at most rxTableStates before all are
// dropped and made again: a pattern that keeps wanting new ones is left to Go's. So is one that asks
// what is beside a place, \b or ^ at a line inside the text, and one that is plain text, which Go
// looks for with bytes.Index. Nothing is made at all until a pattern has been asked rxTableAfter
// times, or of a long text: most are asked once.
//
// One that is in use answers to nobody else: a second caller takes Go's.
type rxTable struct {
	busy  sync.Mutex
	asked int
	// prog is the pattern's program, nil until it is wanted; refused says it never will be.
	prog    *syntax.Prog
	refused bool
	// prefix is text every match starts with, and begins and ends say the pattern asks where the
	// text begins or ends.
	prefix       string
	begins, ends bool

	states  map[string]*rxSpot
	starts  [4]*rxSpot
	dropped int
	// marks and mark say which instructions the closure being made has been through, and set is
	// the instructions it holds, a bit each.
	marks []uint32
	mark  uint32
	set   []byte
	// wide is where characters outside ASCII lead, the last few met.
	wide []rxWide
}

const (
	rxTableStates  = 128
	rxTableDrops   = 8
	rxTableAfter   = 8
	rxTableLong    = 1024
	rxTableProgram = 2000
	rxTableWide    = 256
)

// rxSpot is a state. An unanchored one, search, begins a match at every character as well.
type rxSpot struct {
	set           string
	search, begin bool
	// matched is a match that ends here, and atEnd one that does if the text does.
	matched, atEnd bool
	// dead has nowhere to go, and settled is that or matched.
	dead, settled bool
	number        uint32
	next          [utf8.RuneSelf]*rxSpot
}

type rxWide struct {
	from *rxSpot
	char rune
	to   *rxSpot
}

// newRxTable is the table for re, or nil where Go's own search is as quick.
func newRxTable(re *regexp.Regexp) *rxTable {
	prefix, whole := re.LiteralPrefix()
	if whole {
		return nil
	}
	return &rxTable{prefix: prefix}
}

// ready says the table may answer for text, and takes it: the caller unlocks busy.
func (t *rxTable) ready(re *regexp.Regexp, text string) bool {
	if t == nil || !t.busy.TryLock() {
		return false
	}
	t.asked++
	if !t.refused && (t.prog != nil || t.asked > rxTableAfter || len(text) >= rxTableLong) {
		if t.prog == nil {
			t.compile(re)
		}
		if !t.refused {
			return true
		}
	}
	t.busy.Unlock()
	return false
}

// compile is the program of re's own source, as regexp compiles it.
func (t *rxTable) compile(re *regexp.Regexp) {
	t.refused = true
	tree, err := syntax.Parse(re.String(), syntax.Perl)
	if err != nil {
		return
	}
	prog, err := syntax.Compile(tree.Simplify())
	if err != nil || len(prog.Inst) > rxTableProgram {
		return
	}
	for index := range prog.Inst {
		if instruction := &prog.Inst[index]; instruction.Op == syntax.InstEmptyWidth {
			switch syntax.EmptyOp(instruction.Arg) {
			case syntax.EmptyBeginText:
				t.begins = true
			case syntax.EmptyEndText:
				t.ends = true
			default:
				return
			}
		}
	}
	if t.begins {
		t.prefix = ""
	}
	t.prog, t.refused = prog, false
	t.states = map[string]*rxSpot{}
	t.marks = make([]uint32, len(prog.Inst))
	t.set = make([]byte, (len(prog.Inst)+7)/8)
}

// start is the state a match begins in, or a search for one, at the text's beginning or not.
func (t *rxTable) start(search, begin bool) *rxSpot {
	begin = begin && t.begins
	at := 0
	if search {
		at++
	}
	if begin {
		at += 2
	}
	if t.starts[at] == nil {
		t.clear()
		t.follow(uint32(t.prog.Start), begin, false)
		t.starts[at] = t.spot(search, begin)
	}
	return t.starts[at]
}

func (t *rxTable) clear() {
	clear(t.set)
	t.mark++
}

// follow adds what can be reached from an instruction with no character read. What waits for the
// text's end is held until there is one, and gone through then.
func (t *rxTable) follow(at uint32, begin, end bool) {
	for t.marks[at] != t.mark {
		t.marks[at] = t.mark
		instruction := &t.prog.Inst[at]
		switch instruction.Op {
		case syntax.InstAlt, syntax.InstAltMatch:
			t.follow(instruction.Out, begin, end)
			at = instruction.Arg
			continue
		case syntax.InstCapture, syntax.InstNop:
			at = instruction.Out
			continue
		case syntax.InstEmptyWidth:
			if syntax.EmptyOp(instruction.Arg) == syntax.EmptyBeginText {
				if !begin {
					return
				}
				at = instruction.Out
				continue
			}
			if end {
				at = instruction.Out
				continue
			}
		case syntax.InstFail:
			return
		}
		t.set[at/8] |= 1 << (at % 8)
		return
	}
}

// each is every instruction in a set.
func (s *rxSpot) each(do func(at uint32)) {
	for index := range len(s.set) {
		for bits, at := s.set[index], uint32(index)*8; bits != 0; bits, at = bits>>1, at+1 {
			if bits&1 != 0 {
				do(at)
			}
		}
	}
}

// spot is the state holding what set holds, made if it is new.
func (t *rxTable) spot(search, begin bool) *rxSpot {
	kind := byte('0')
	if search {
		kind++
	}
	if begin {
		kind += 2
	}
	key := string(t.set) + string(kind)
	if known := t.states[key]; known != nil {
		return known
	}
	if len(t.states) >= rxTableStates {
		clear(t.states)
		t.starts = [4]*rxSpot{}
		t.wide = nil
		t.dropped++
		if t.dropped > rxTableDrops {
			t.refused, t.prog, t.states = true, nil, nil
			return nil
		}
	}
	made := &rxSpot{set: key[:len(t.set)], search: search, begin: begin, dead: true, number: uint32(len(t.states))}
	ending := false
	made.each(func(at uint32) {
		made.dead = false
		switch t.prog.Inst[at].Op {
		case syntax.InstMatch:
			made.matched, made.atEnd = true, true
		case syntax.InstEmptyWidth:
			ending = true
		}
	})
	if ending && !made.atEnd {
		t.clear()
		made.each(func(at uint32) { t.follow(at, begin, true) })
		for index := range t.set {
			for at := index * 8; at < min(index*8+8, len(t.prog.Inst)); at++ {
				if t.set[index]&(1<<(at%8)) != 0 && t.prog.Inst[at].Op == syntax.InstMatch {
					made.atEnd = true
				}
			}
		}
	}
	made.settled = made.matched || made.dead
	t.states[key] = made
	return made
}
