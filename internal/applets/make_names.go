package applets

import (
	"strings"
)

// What a makefile is read into: names, each with the rules that make it; see make.go.

// makeName is a file, to be made or there already, or a target that is no file.
type makeName struct {
	name  string
	rules []*makeRule
	time  makeTime

	doing, done bool // being made, or looked at
	target      bool // a rule names it on the left of its colon
	double      bool // by a double-colon rule
	special     bool // .PHONY and the like
	inference   bool // an inference rule, .c.o
	marked      bool // already in $^, or already in this chain of inference rules

	precious, silent, ignore, phony bool
}

// makeRule is one rule of a name's.
type makeRule struct {
	needs    []*makeName
	commands []makeCommand
}

// makeCommand is a command line and where it is, for what is said of it.
type makeCommand struct {
	text, makefile string
	line           int
}

// makeTime is a file's modification time, the zero one being no file's.
type makeTime struct{ sec, nsec int64 }

func (t makeTime) exists() bool { return t.sec != 0 }

// notAfter is whether t is no later than other. A time with no fraction is taken to be a file
// system's that keeps whole seconds, and only the seconds are compared.
func (t makeTime) notAfter(other makeTime) bool {
	if t.nsec == 0 || other.nsec == 0 || t.sec != other.sec {
		return t.sec <= other.sec
	}
	return t.nsec <= other.nsec
}

// commands is the first of name's rules' that has any.
func (n *makeName) commands() []makeCommand {
	if n == nil {
		return nil
	}
	for _, rule := range n.rules {
		if len(rule.commands) > 0 {
			return rule.commands
		}
	}
	return nil
}

// intern is the name called name, made if it is new.
func (m *maker) intern(name string) (*makeName, error) {
	if found := m.names[name]; found != nil {
		return found, nil
	}
	valid, err := m.validTarget(name)
	if err != nil {
		return nil, err
	}
	if !valid {
		hint := ""
		if !m.pragma.targetName {
			m.pragma.targetName = true
			if allowed, err := m.validTarget(name); err == nil && allowed {
				hint = ": allow with pragma target_name"
			}
			m.pragma.targetName = false
		}
		return nil, m.failf("invalid target name '%s'%s", name, hint)
	}
	made := &makeName{name: name}
	m.names[name] = made
	m.nameOrder = append(m.nameOrder, made)
	return made, nil
}

// validTarget is whether name can be a target's: anything with no `=`, or POSIX's characters in
// its mode. Each half of `lib(member)` is asked separately.
func (m *maker) validTarget(name string) (bool, error) {
	archive, member, inArchive, err := m.splitArchive(name)
	if err != nil {
		return false, err
	}
	return m.validName(archive) && (!inArchive || m.validName(member)), nil
}

func (m *maker) validName(name string) bool {
	if (!m.posix || m.pragma.windows) && len(name) > 2 && makeLetter(name[0]) && name[1] == ':' && name[2] == '/' {
		name = name[3:]
	}
	if !m.posix {
		return !strings.Contains(name, "=")
	}
	for index := 0; index < len(name); index++ {
		c := name[index]
		if m.pragma.targetName || !m.posix2017() {
			if !makeNameByte(c) && c != '-' && c != '/' {
				return false
			}
		} else if !makeNameByte(c) {
			return false
		}
	}
	return true
}

func makeLetter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }

// makeNameByte is a character POSIX 2017 allows in a macro's or a target's name.
func makeNameByte(c byte) bool {
	return makeLetter(c) || c >= '0' && c <= '9' || c == '.' || c == '_'
}

// splitArchive takes `lib(member)` apart, inArchive saying it was that.
func (m *maker) splitArchive(name string) (archive, member string, inArchive bool, err error) {
	open := strings.IndexByte(name, '(')
	if open < 0 {
		return name, "", false, nil
	}
	rest := name[open+1:]
	if open == 0 || len(rest) <= 1 || !strings.HasSuffix(rest, ")") {
		return "", "", false, m.failf("invalid name '%s'", name)
	}
	return name[:open], rest[:len(rest)-1], true, nil
}

// addRule gives name another rule. A special target given nothing loses the rules it had, which
// is how `.SUFFIXES:` empties the list. Commands for a name that has some replace them, with a
// warning, except an inference rule's, which a makefile is expected to redefine; a double-colon
// rule keeps its own.
func (m *maker) addRule(name *makeName, needs []*makeName, commands []makeCommand, double bool) error {
	if !m.posix && name.target && name.double != double {
		return m.failf("inconsistent rules for target %s", name.name)
	}
	if name.special && len(needs) == 0 && len(commands) == 0 {
		if name.name != ".PHONY" {
			name.rules = nil
		}
		return nil
	}
	if old := name.commands(); len(commands) > 0 && !name.double && len(old) > 0 {
		if name.inference && !(m.posix && name.special) {
			name.rules = nil
		} else {
			m.warnf("overriding rule for target %s", name.name)
			m.command = &old[0]
			m.warnf("previous rule for target %s", name.name)
			m.command = nil
			for _, rule := range name.rules {
				rule.commands = nil
			}
		}
	}
	name.rules = append(name.rules, &makeRule{needs: needs, commands: commands})
	name.target = true
	name.double = name.double || double
	if name.name == ".PRAGMA" {
		for _, need := range needs {
			m.setPragma(need.name)
		}
		m.exportPragmas()
	}
	return nil
}

// suffixes are the known ones, in the order .SUFFIXES gives them.
func (m *maker) suffixes() []string {
	var known []string
	if list := m.names[".SUFFIXES"]; list != nil {
		for _, rule := range list.rules {
			for _, need := range rule.needs {
				known = append(known, need.name)
			}
		}
	}
	return known
}

// makeTargetKind is what a target is besides a file's name.
type makeTargetKind struct{ special, inference, noNeeds, commands bool }

// targetKind reads name as one of the special targets, or as an inference rule's: one suffix, or
// two run together.
func (m *maker) targetKind(name string) makeTargetKind {
	switch name {
	case ".DEFAULT":
		return makeTargetKind{special: true, noNeeds: true, commands: true}
	case ".POSIX", ".NOTPARALLEL", ".WAIT":
		return makeTargetKind{special: true, noNeeds: true}
	case ".IGNORE", ".PRECIOUS", ".SILENT", ".SUFFIXES", ".PHONY", ".PRAGMA":
		return makeTargetKind{special: true}
	}
	known := m.suffixes()
	for _, first := range known {
		rest, found := strings.CutPrefix(name, first)
		if !found || m.posix && name[0] != '.' {
			continue
		}
		if rest == "" {
			return makeTargetKind{inference: true, noNeeds: true, commands: true}
		}
		for _, second := range known {
			if rest == second {
				return makeTargetKind{inference: true, noNeeds: true, commands: true}
			}
		}
	}
	return makeTargetKind{}
}
