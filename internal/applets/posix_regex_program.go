package applets

// A parsed pattern as the instructions posix_regex_match.go runs.

type rxOp uint8

const (
	rxOpMatch rxOp = iota
	rxOpChar
	rxOpAny
	rxOpClass
	rxOpEdge
	rxOpBackref
	rxOpSave
	// rxOpSplit goes on at x, and then, for another way, at y; rxOpJump only at x.
	rxOpSplit
	rxOpJump
)

type rxInstruction struct {
	op   rxOp
	x, y int
	char rune
	set  *rxSet
	edge byte
}

type rxProgram struct {
	code   []rxInstruction
	groups int
	// read is the groups a back-reference reads, which are part of a state.
	read            []int
	fold, multiline bool
}

// maxProgram is how long a program may be: a{1000}{1000} is a million of the instructions in a.
const maxProgram = 100_000

func compileProgram(tree *rxNode, groups int, options rxOptions) (*rxProgram, error) {
	program := &rxProgram{groups: groups, fold: options.fold, multiline: options.multiline}
	program.compile(tree)
	program.add(rxInstruction{op: rxOpMatch})
	if len(program.code) >= maxProgram {
		return nil, badRegex{reason: "Regular expression too big"}
	}
	return program, nil
}

func (p *rxProgram) add(instruction rxInstruction) int {
	p.code = append(p.code, instruction)
	return len(p.code) - 1
}

func (p *rxProgram) compile(n *rxNode) {
	if len(p.code) >= maxProgram {
		return
	}
	switch n.kind {
	case rxLiteral:
		p.add(rxInstruction{op: rxOpChar, char: n.char})
	case rxAny:
		p.add(rxInstruction{op: rxOpAny})
	case rxClass:
		p.add(rxInstruction{op: rxOpClass, set: n.set})
	case rxEdge:
		p.add(rxInstruction{op: rxOpEdge, edge: n.edge})
	case rxBackref:
		p.read = append(p.read, n.group)
		p.add(rxInstruction{op: rxOpBackref, x: n.group})
	case rxGroup:
		p.add(rxInstruction{op: rxOpSave, x: 2 * n.group})
		p.compile(n.subs[0])
		p.add(rxInstruction{op: rxOpSave, x: 2*n.group + 1})
	case rxConcat:
		for _, sub := range n.subs {
			p.compile(sub)
		}
	case rxAlternate:
		var ends []int
		for index, sub := range n.subs {
			if index == len(n.subs)-1 {
				p.compile(sub)
				break
			}
			split := p.add(rxInstruction{op: rxOpSplit})
			p.code[split].x = len(p.code)
			p.compile(sub)
			ends = append(ends, p.add(rxInstruction{op: rxOpJump}))
			p.code[split].y = len(p.code)
		}
		for _, end := range ends {
			p.code[end].x = len(p.code)
		}
	case rxRepeat:
		p.compileRepeat(n)
	}
}

func (p *rxProgram) compileRepeat(n *rxNode) {
	for range n.min {
		p.compile(n.subs[0])
	}
	if n.max < 0 {
		split := p.add(rxInstruction{op: rxOpSplit})
		p.code[split].x = len(p.code)
		p.compile(n.subs[0])
		p.add(rxInstruction{op: rxOpJump, x: split})
		p.code[split].y = len(p.code)
		return
	}
	var splits []int
	for range n.max - n.min {
		split := p.add(rxInstruction{op: rxOpSplit})
		p.code[split].x = len(p.code)
		splits = append(splits, split)
		p.compile(n.subs[0])
	}
	for _, split := range splits {
		p.code[split].y = len(p.code)
	}
}
