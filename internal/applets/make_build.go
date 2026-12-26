package applets

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Making a target: its prerequisites first, then its commands if it is older than one of them;
// see make.go.

// makeResult is what making a target came to: nothing done, something, or a failure -k or -q
// went on after.
type makeResult struct{ failed, did bool }

func (r *makeResult) add(other makeResult) {
	r.failed, r.did = r.failed || other.failed, r.did || other.did
}

// makeNeeds are a target's prerequisites as its commands see them: $? those newer than it, $+
// all, and $^ each once. newest is the last of them changed.
type makeNeeds struct {
	newer, all, once []string
	newest           makeTime
}

// beginningOfTime is older than any file, and newer than one that is not there.
var beginningOfTime = makeTime{sec: 1}

// make makes name and everything it needs. level is 0 for a target asked for by name, which is
// told of when there is nothing to do.
func (m *maker) make(name *makeName, level int) (makeResult, error) {
	var result makeResult
	if name.done {
		return result, nil
	}
	if name.doing {
		return result, m.failf("circular dependency for %s", name.name)
	}
	name.doing = true
	defer func() { name.doing = false }()
	if !name.time.exists() {
		m.look(name)
	}
	commands, inference, err := m.howToMake(name)
	if err != nil || m.including && commands == nil && inference == nil && !name.target && !name.time.exists() {
		result.failed = true
		return result, err
	}
	needs := makeNeeds{newest: beginningOfTime}
	if !name.double {
		for _, rule := range name.rules {
			for _, need := range rule.needs {
				need.marked = false
			}
		}
	}
	for _, rule := range name.rules {
		// Each double-colon rule is a target's of its own, made by the inference rule when it
		// has no commands, and always when it has no prerequisites.
		wanted, from := rule.needs, inference
		if name.double {
			needs = makeNeeds{newest: beginningOfTime}
			commands = rule.commands
			switch {
			case len(commands) > 0:
				from = nil
			case inference != nil:
				wanted, commands = append([]*makeName{inference.from}, wanted...), inference.commands
			}
			if len(wanted) == 0 {
				needs.newest = name.time
			}
			for _, need := range wanted {
				need.marked = false
			}
		}
		if err := m.makeNeeds(name, wanted, &needs, &result, level); err != nil {
			return result, err
		}
		if name.double && (name.phony || name.time.notAfter(needs.newest)) && !result.failed {
			made, err := m.runFor(name, commands, needs, from)
			result.add(made)
			if err != nil {
				return result, err
			}
		}
	}
	name.done = true
	if !name.double && (name.phony || name.time.notAfter(needs.newest)) {
		switch {
		case result.failed && !m.including && !m.question:
			m.diagnose("'%s' not built due to errors", name.name)
		case result.failed:
		case len(commands) > 0:
			made, err := m.runFor(name, commands, needs, inference)
			result.add(made)
			if err != nil {
				return result, err
			}
		case !m.including && level == 0 && !result.did:
			m.warnf("nothing to be done for %s", name.name)
		}
	}
	if result.did {
		if m.look(name); !name.time.exists() {
			now := time.Now()
			name.time = makeTime{now.Unix(), int64(now.Nanosecond())}
		}
	} else if !m.question && level == 0 && !name.time.notAfter(needs.newest) {
		fmt.Fprintf(m.stdout, "%s: '%s' is up to date\n", m.name, name.name)
	}
	return result, nil
}

// makeNeeds makes each of a rule's prerequisites, and counts it into needs.
func (m *maker) makeNeeds(name *makeName, wanted []*makeName, needs *makeNeeds, result *makeResult, level int) error {
	for _, need := range wanted {
		made, err := m.make(need, level+1)
		if err != nil {
			return err
		}
		result.add(made)
		if name.time.notAfter(need.time) {
			if m.posix || !need.marked {
				needs.newer = append(needs.newer, need.name)
			}
		}
		needs.all = append(needs.all, need.name)
		if !need.marked {
			needs.once = append(needs.once, need.name)
		}
		need.marked = true
		if needs.newest.notAfter(need.time) {
			needs.newest = need.time
		}
	}
	return nil
}

// howToMake is a single-colon target's commands: its own, an inference rule's, or .DEFAULT's for
// a file that is not there and nothing names. For a double-colon one it is the inference rule
// those of its rules with no commands use. A phony target is no file, and is inferred from none.
func (m *maker) howToMake(name *makeName) ([]makeCommand, *makeInference, error) {
	inferable := m.posix || !name.phony
	unknown := m.failf("don't know how to make %s", name.name)
	if m.including {
		unknown = nil
	}
	if name.double {
		for _, rule := range name.rules {
			if len(rule.commands) > 0 || !inferable {
				continue
			}
			inference, err := m.infer(name)
			if inference == nil && err == nil {
				err = unknown
			}
			return nil, inference, err
		}
		return nil, nil, nil
	}
	commands := name.commands()
	var inference *makeInference
	if len(commands) == 0 && inferable {
		var err error
		if inference, err = m.infer(name); err != nil {
			return nil, nil, err
		}
		if inference != nil {
			commands = inference.commands
			if err := m.addRule(name, []*makeName{inference.from}, nil, false); err != nil {
				return nil, nil, err
			}
		}
	}
	if !name.target && !name.time.exists() {
		if commands = nil; inferable {
			commands = m.names[".DEFAULT"].commands()
		}
		if len(commands) == 0 {
			return nil, nil, unknown
		}
		inference = &makeInference{from: name}
	}
	return commands, inference, nil
}

// runFor runs name's commands with the macros that are about it set.
func (m *maker) runFor(name *makeName, commands []makeCommand, needs makeNeeds, inference *makeInference) (makeResult, error) {
	target, member, inArchive, err := m.splitArchive(name.name)
	if err != nil {
		return makeResult{}, err
	}
	m.setMacro("?", strings.Join(needs.newer, " "), makeInternal, false)
	if !m.posix2017() {
		m.setMacro("+", strings.Join(needs.all, " "), makeInternal, false)
		m.setMacro("^", strings.Join(needs.once, " "), makeInternal, false)
	}
	m.setMacro("%", member, makeInternal, false)
	m.setMacro("@", target, makeInternal, false)
	from, stem := "", ""
	if inference != nil {
		from = inference.from.name
	} else if !m.posix && len(needs.newer) > 0 {
		// Of a target rule, which POSIX gives neither: the first prerequisite newer than it.
		from = needs.newer[0]
	}
	if inference != nil || !m.posix {
		base := target
		if inArchive {
			base = member
		}
		switch suffix := makeSuffix(base); {
		case !m.posix && !inArchive:
			stem = m.stem(target, inference)
		case inference != nil || slices.Contains(m.suffixes(), suffix):
			stem = strings.TrimSuffix(base, suffix)
		}
	}
	m.setMacro("<", from, makeInternal, false)
	m.setMacro("*", stem, makeInternal, false)
	return m.runCommands(name, commands)
}
