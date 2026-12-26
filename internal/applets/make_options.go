package applets

import (
	"strings"
)

// make's options and the macros that come from outside a makefile: the command line's, those
// MAKEFLAGS brings from the make above, and the environment's; see make.go.

const (
	makeFlagLetters = "eiknqrsSt" // and j, those MAKEFLAGS may have
	makeFlagValued  = "j"
)

type makeOptions struct {
	environmentWins, ignoring, goingOn, dryRun, printing bool
	question, noRules, silent, touching, precious        bool

	jobs      string
	makefiles []string

	posix  bool
	pragma makePragma
}

// makePragma is what .PRAGMA, -x and PDPMAKE_PRAGMAS allow in POSIX's mode, and the edition of
// POSIX it keeps to.
type makePragma struct {
	macroName, targetName, commandComment, emptySuffix, windows, year2017, chosen bool
}

// readOptions reads args and what the environment has of a make above this one, defines the
// macros either brings, and gives back the arguments, macros and targets.
func (m *maker) readOptions(args []string) ([]string, error) {
	if len(args) > 0 && args[0] == "--posix" {
		args = args[1:]
		m.environ["PDPMAKE_POSIXLY_CORRECT"] = ""
		m.posix = true
	} else {
		_, m.posix = m.view.LookupEnv("PDPMAKE_POSIXLY_CORRECT")
	}
	if pragmas, set := m.view.LookupEnv("PDPMAKE_PRAGMAS"); set {
		for _, pragma := range makeWords(pragmas) {
			m.setPragma(pragma)
		}
	}
	inherited, err := m.splitMakeflags()
	if err != nil {
		return nil, err
	}
	above, brought, err := parseAppletOptionsInOrder(inherited, makeFlagLetters, makeFlagValued)
	if err != nil {
		return nil, m.failf("invalid MAKEFLAGS")
	}
	m.setFlags(above)
	options, arguments, err := parseAppletOptions(m.ctx, args, makeFlagLetters+"p", makeFlagValued+"fCx")
	if err != nil {
		return nil, err
	}
	m.setFlags(options)
	m.printing, m.makefiles = options.has('p'), options.all('f')
	if m.posix && options.has('C') {
		return nil, m.failf("-C not allowed")
	}
	if options.has('j') {
		if _, err := xatouRange(options.value('j'), 0, 1<<31-1); err != nil {
			return nil, err
		}
	}
	for _, directory := range options.all('C') {
		if err := m.changeDirectory(directory); err != nil {
			return nil, err
		}
	}
	for _, pragma := range options.all('x') {
		m.setPragma(pragma)
	}
	m.exportPragmas()

	m.setMacro("$", "$", makeInternal, false)
	if err := m.outerMacros(arguments, makeFromCommandLine); err != nil {
		return nil, err
	}
	if err := m.outerMacros(brought, makeFromMakeflags); err != nil {
		return nil, err
	}
	m.environmentMacros()
	m.passFlagsOn()
	return arguments, nil
}

// setFlags adds options to those MAKEFLAGS set. The later of -k and -S counts.
func (m *maker) setFlags(options appletOptions) {
	m.environmentWins = m.environmentWins || options.has('e')
	m.ignoring = m.ignoring || options.has('i')
	m.dryRun = m.dryRun || options.has('n')
	m.question = m.question || options.has('q')
	m.noRules = m.noRules || options.has('r')
	m.silent = m.silent || options.has('s')
	m.touching = m.touching || options.has('t')
	if last := options.last("kS"); last != 0 {
		m.goingOn = last == 'k'
	}
	if options.has('j') {
		m.jobs = options.value('j')
	}
}

// splitMakeflags is $MAKEFLAGS as arguments: letters alone, or words, a blank in one escaped.
func (m *maker) splitMakeflags() ([]string, error) {
	flags, _ := m.view.LookupEnv("MAKEFLAGS")
	flags = strings.TrimLeft(flags, " \t")
	if flags == "" {
		return nil, nil
	}
	if flags[0] != '-' && !strings.Contains(flags, "=") {
		if strings.Trim(flags, makeFlagLetters+makeFlagValued) != "" {
			return nil, m.failf("invalid MAKEFLAGS")
		}
		return []string{"-" + flags}, nil
	}
	var words []string
	var word strings.Builder
	for at := 0; at < len(flags); at++ {
		switch c := flags[at]; {
		case c == '\\' && at+1 < len(flags):
			at++
			word.WriteByte(flags[at])
		case c == ' ' || c == '\t':
			if word.Len() > 0 {
				words = append(words, word.String())
				word.Reset()
			}
		default:
			word.WriteByte(c)
		}
	}
	if word.Len() > 0 {
		words = append(words, word.String())
	}
	return words, nil
}

// outerMacros defines the macros among arguments, `A=1` and `A:=1`, passing over the targets.
func (m *maker) outerMacros(arguments []string, level int) error {
	for _, argument := range arguments {
		name, value, found := strings.Cut(argument, "=")
		if !found {
			continue
		}
		immediate := false
		if rest, colon := strings.CutSuffix(name, ":"); colon && rest != "" {
			delayed := strings.HasSuffix(rest, "::")
			name = strings.TrimSuffix(strings.TrimSuffix(rest, ":"), ":")
			if m.posix && name == rest || m.posix2017() || name == "" {
				return m.failf("invalid macro assignment")
			}
			var err error
			if value, err = m.expand(value, delayed); err != nil {
				return err
			}
			immediate = !delayed
		}
		if err := m.defineMacro(name, value, level, immediate); err != nil {
			return err
		}
	}
	return nil
}

// environmentMacros makes a macro of each variable, but MAKEFLAGS, SHELL, which is a person's
// and not the makefile's, and CURDIR, which is another make's.
func (m *maker) environmentMacros() {
	for _, item := range m.view.Environ() {
		name, value, _ := strings.Cut(item, "=")
		switch {
		case name == "" || name == "MAKEFLAGS" || name == "SHELL":
		case name == "CURDIR" && !m.environmentWins && !m.posix2017():
		case m.validMacro(name):
			m.setMacro(name, value, makeFromFile, false)
		}
	}
}

// passFlagsOn puts the options, and the macros of the command line and of MAKEFLAGS, in MAKEFLAGS
// for the makes below, and the command line's macros in their environment too.
func (m *maker) passFlagsOn() {
	var words []string
	for _, flag := range []struct {
		letter string
		set    bool
	}{{"e", m.environmentWins}, {"i", m.ignoring}, {"j " + m.jobs, m.jobs != ""}, {"k", m.goingOn}, {"n", m.dryRun},
		{"q", m.question}, {"r", m.noRules}, {"s", m.silent}, {"t", m.touching}} {
		if flag.set {
			words = append(words, "-"+flag.letter)
		}
	}
	escape := strings.NewReplacer(`\`, `\\`, " ", `\ `, "\t", "\\\t")
	for _, macro := range m.macroOrder {
		if macro.name == "MAKEFLAGS" || macro.level != makeFromCommandLine && macro.level != makeFromMakeflags {
			continue
		}
		words = append(words, macro.name+"="+escape.Replace(macro.value))
		if macro.level == makeFromCommandLine && macro.name != "SHELL" {
			m.environ[macro.name] = macro.value
		}
	}
	if len(words) > 0 {
		flags := strings.Join(words, " ")
		m.setMacro("MAKEFLAGS", flags, makeInternal, false)
		m.environ["MAKEFLAGS"] = flags
	}
}

// setPragma allows one more thing in POSIX's mode.
func (m *maker) setPragma(name string) {
	switch name {
	case "macro_name":
		m.pragma.macroName = true
	case "target_name":
		m.pragma.targetName = true
	case "command_comment":
		m.pragma.commandComment = true
	case "empty_suffix":
		m.pragma.emptySuffix = true
	case "windows":
		m.pragma.windows = true
	case "posix_2017", "posix_2024", "posix_202x":
		if m.pragma.chosen && m.pragma.year2017 != (name == "posix_2017") {
			m.warnf("unable to change POSIX level")
			return
		}
		m.pragma.year2017, m.pragma.chosen = name == "posix_2017", name == "posix_2017"
	default:
		m.warnf("invalid pragma '%s'", name)
	}
}

// exportPragmas hands the pragmas to the makes below.
func (m *maker) exportPragmas() {
	var set []string
	for _, pragma := range []struct {
		name string
		on   bool
	}{{"macro_name", m.pragma.macroName}, {"target_name", m.pragma.targetName}, {"command_comment", m.pragma.commandComment},
		{"empty_suffix", m.pragma.emptySuffix}, {"windows", m.pragma.windows}, {"posix_2017", m.pragma.year2017}} {
		if pragma.on {
			set = append(set, pragma.name)
		}
	}
	if len(set) > 0 {
		m.environ["PDPMAKE_PRAGMAS"] = strings.Join(set, " ")
	}
}
