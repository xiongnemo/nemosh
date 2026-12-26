package applets

import (
	"strings"
)

// Inference rules: how a file with no commands of its own is made from one whose name differs in
// its suffix; see make.go.

// makeInference is a rule found for a name: the file it is made from, the commands, and the
// suffix taken off to find them, which $* is without.
type makeInference struct {
	from     *makeName
	commands []makeCommand
	suffix   string
}

// infer finds the inference rule that makes name, or none. A target's suffix may be any of the
// known ones, with a period in it or not, and a name with none of them is made by a rule of one
// suffix. In POSIX's mode, and for an archive's member, it is what follows the last period.
func (m *maker) infer(name *makeName) (*makeInference, error) {
	target, member, inArchive, err := m.splitArchive(name.name)
	if err != nil {
		return nil, err
	}
	if m.posix || inArchive {
		suffix := makeSuffix(target)
		base := target
		if inArchive {
			base = member
		}
		return m.inferFrom(strings.TrimSuffix(base, makeSuffix(base)), suffix)
	}
	known := false
	for _, suffix := range m.suffixes() {
		base, found := strings.CutSuffix(target, suffix)
		if !found || base == "" {
			continue
		}
		known = true
		if inference, err := m.inferFrom(base, suffix); inference != nil || err != nil {
			return inference, err
		}
	}
	if known {
		return nil, nil
	}
	return m.inferFrom(target, "")
}

// makeSuffix is name from its last period on, or nothing.
func makeSuffix(name string) string {
	if period := strings.LastIndexByte(name, '.'); period >= 0 {
		return name[period:]
	}
	return ""
}

// inferFrom looks for base with a suffix some rule turns into suffix: first a file that is there
// or has a rule, then, which POSIX has not, one that another inference rule can make.
func (m *maker) inferFrom(base, suffix string) (*makeInference, error) {
	for _, chained := range []bool{false, true} {
		if chained && m.posix {
			break
		}
		for _, from := range m.suffixes() {
			rule := m.names[from+suffix]
			if rule == nil || len(rule.rules) == 0 || rule.marked {
				continue
			}
			source, err := m.intern(base + from)
			if err != nil {
				return nil, err
			}
			if source.doing {
				continue
			}
			if !source.time.exists() {
				m.look(source)
			}
			usable := source.time.exists() || source.target
			if chained {
				rule.marked = true
				before, err := m.infer(source)
				rule.marked = false
				if err != nil {
					return nil, err
				}
				usable = before != nil
			}
			if usable {
				return &makeInference{from: source, commands: rule.rules[0].commands, suffix: suffix}, nil
			}
		}
	}
	return nil, nil
}

// stem is target without its suffix, for $*: the one its inference rule found, which a rule of one
// suffix has none of, or for a target rule's and .DEFAULT's any known one.
func (m *maker) stem(target string, inference *makeInference) string {
	if inference != nil && inference.from.name != target {
		return strings.TrimSuffix(target, inference.suffix)
	}
	for _, suffix := range m.suffixes() {
		if base, found := strings.CutSuffix(target, suffix); found && base != "" {
			return base
		}
	}
	return ""
}

// The macros and rules make begins with, as busybox's has them. POSIX's CC is its compiler's
// name, and its 2017 edition had Fortran.
const (
	makeMacros = "CFLAGS=-O1\nYACC=yacc\nYFLAGS=\nLEX=lex\nLFLAGS=\nAR=ar\nARFLAGS=-rv\nLDFLAGS=\n"

	makeMacrosPOSIX2017 = "CC=c99\nFC=fort77\nFFLAGS=-O1\n"
	makeMacrosPOSIX2024 = "CC=c17\n"
	makeMacrosOwn       = "CC=cc\n"

	makeSuffixes = ".SUFFIXES:.o .c .y .l .a .sh\n"
	makeFortran  = ".SUFFIXES:.o .c .y .l .a .sh .f\n" +
		".f.o:\n\t$(FC) $(FFLAGS) -c $<\n" +
		".f.a:\n\t$(FC) -c $(FFLAGS) $<\n\t$(AR) $(ARFLAGS) $@ $*.o\n\trm -f $*.o\n" +
		".f:\n\t$(FC) $(FFLAGS) $(LDFLAGS) -o $@ $<\n"
	makeRules = ".c.o:\n\t$(CC) $(CFLAGS) -c $<\n" +
		".y.o:\n\t$(YACC) $(YFLAGS) $<\n\t$(CC) $(CFLAGS) -c y.tab.c\n\trm -f y.tab.c\n\tmv y.tab.o $@\n" +
		".y.c:\n\t$(YACC) $(YFLAGS) $<\n\tmv y.tab.c $@\n" +
		".l.o:\n\t$(LEX) $(LFLAGS) $<\n\t$(CC) $(CFLAGS) -c lex.yy.c\n\trm -f lex.yy.c\n\tmv lex.yy.o $@\n" +
		".l.c:\n\t$(LEX) $(LFLAGS) $<\n\tmv lex.yy.c $@\n" +
		".c.a:\n\t$(CC) -c $(CFLAGS) $<\n\t$(AR) $(ARFLAGS) $@ $*.o\n\trm -f $*.o\n" +
		".c:\n\t$(CC) $(CFLAGS) $(LDFLAGS) -o $@ $<\n" +
		".sh:\n\tcp $< $@\n\tchmod a+x $@\n"
)

// builtinRules is the makefile make reads first, -r's without the rules.
func (m *maker) builtinRules() string {
	text := makeMacros
	switch {
	case m.posix2017():
		text += makeMacrosPOSIX2017
	case m.posix:
		text += makeMacrosPOSIX2024
	default:
		text += makeMacrosOwn
	}
	switch {
	case m.noRules:
	case m.posix2017():
		text += makeFortran + makeRules
	default:
		text += makeSuffixes + makeRules
	}
	return text
}
