package runtime

import (
	"context"
	"sort"
	"strings"
	"time"
)

// jobState is what a background job inherits from the shell, in a form that crosses a
// process boundary; job_state_codec.go is how it crosses.
//
// The job's program and the functions it can call travel as text, printed from what was
// parsed (script_print.go), and are parsed again on the other side. The environment and
// the working directory are not here: a process is started with both, and the child
// builds its runtime from them the way any nemosh does. What is here is everything else
// clone() copies; job_state_test.go keeps the two from drifting apart.
type jobState struct {
	Program       string
	Line          int
	Functions     string
	FunctionFiles map[string]string
	// Traced is the functions with the trace attribute; see declare_trace.go. Exported is
	// those `export -f` passes on; see export_function.go.
	Traced, Exported []string
	Vars             map[string]string
	Indexed          map[string]jobIndexedArray
	Associative      map[string]jobAssociativeArray
	Attributes       map[string]jobAttributes
	Readonly         []string
	Aliases          map[string]string
	Options          map[string]bool
	Invocation       string
	Name             string
	Positional       []string
	Function         string
	Frames           []jobFrame
	ScriptFile       string
	Traps            map[string]string
	// ListedTraps are the shell's traps the job lists without running them; see jobTraps.
	ListedTraps map[string]string
	Umask       uint16
	DirStack    []string
	// AliasChain is the aliases whose text the job is part of, which it does not substitute
	// again: `alias x='x &'` starts one job, not one after another; see alias_expand.go.
	AliasChain []string
	// AliasView is the aliases the job's line was read with, which it is substituted from, and
	// null for the ones in Aliases; see alias_view.go. {} is none at all.
	AliasView map[string]string
	// Getopts is where getopts is in Positional: the next word and the letter in the one
	// before it; see getoptsState.
	Getopts [2]int
	// Seconds is what $SECONDS says now, so the child's count carries on from it.
	Seconds int
	// ShellPID and ShellPPID are the shell's `$$` and `$PPID`, which a job keeps.
	ShellPID      int
	ShellPPID     int
	FunctionDepth int
	SourceDepth   int
	// SubshellDepth is the shell's $BASH_SUBSHELL; the job, a subshell, is one deeper.
	SubshellDepth     int
	ErrExitSuppressed bool
	// Descriptors is the job's descriptor table past what the child's standard handles
	// carry, filled by the launcher rather than captured; see job_descriptors.go.
	Descriptors []jobDescriptor
	// Control is the handle of the pipe `kill` sends the job its signals on; see
	// job_process_signal.go.
	Control string
}

// jobIndexedArray is an indexed array's elements, each value at the index beside it.
type jobIndexedArray struct {
	Values []string
	Live   []int64
	// Unassigned is an array declared and never assigned; see declareUnassigned.
	Unassigned bool
}

type jobAssociativeArray struct {
	Keys   []string
	Values []string
	// Buckets is the size of its hash table, which with the keys' order is where they sit;
	// see bashHashTable.
	Buckets    uint32
	Unassigned bool
}

type jobAttributes struct {
	Integer, Lower, Upper, Exported, Nameref, Declared, Trace bool
}

type jobFrame struct {
	Name, File string
	Line       int
}

// captureJobState is the state a job running program would start with.
func (r *Runtime) captureJobState(program programNode) jobState {
	var printer scriptPrinter
	printer.statement(program)
	state := jobState{
		Program: printer.out.String(), Line: r.currentLine(),
		FunctionFiles: map[string]string{}, Vars: cloneMap(r.vars), Aliases: cloneMap(r.aliases), AliasChain: r.aliasChain,
		AliasView: r.aliasView,
		Indexed:   map[string]jobIndexedArray{}, Associative: map[string]jobAssociativeArray{},
		Attributes: map[string]jobAttributes{}, Options: map[string]bool{}, Traps: map[string]string{},
		Invocation: r.options.invocation, Name: r.params.name, Positional: append([]string(nil), r.params.values...),
		Function: r.params.function, Getopts: [2]int{r.params.getopts.next, r.params.getopts.sub},
		ScriptFile: r.scriptFile, Umask: r.mask.value,
		DirStack: append([]string(nil), r.dirStack.below...), FunctionDepth: r.functionDepth,
		SourceDepth: r.sourceDepth, ErrExitSuppressed: r.errExitSuppressed, SubshellDepth: r.subshellDepth,
	}
	var functions strings.Builder
	for _, name := range r.sortedFunctionNames() {
		definition := r.functions[functionName{value: name}]
		functions.WriteString(printFunction(definition))
		state.FunctionFiles[name] = definition.file
		if definition.exported {
			state.Exported = append(state.Exported, name)
		}
	}
	state.Functions, state.Traced = functions.String(), r.tracedFunctionNames()
	for _, name := range r.arrays.indexedNames() {
		state.Indexed[name] = jobIndexedArray{Values: r.arrays.liveValues(name), Live: r.arrays.liveIndices(name), Unassigned: r.arrays.unassigned(name)}
	}
	for name, array := range r.arrays.associative {
		entry := jobAssociativeArray{Keys: append([]string(nil), array.keys()...), Buckets: array.table.size, Unassigned: array.unassigned}
		for _, key := range entry.Keys {
			entry.Values = append(entry.Values, array.entries[key])
		}
		state.Associative[name] = entry
	}
	for name, attributes := range r.attributes {
		state.Attributes[name] = jobAttributes{attributes.integer, attributes.lower, attributes.upper, attributes.exported, attributes.nameref, attributes.declared, attributes.trace}
	}
	for name := range r.readonly {
		state.Readonly = append(state.Readonly, name)
	}
	sort.Strings(state.Readonly)
	for name, flag := range shellOptionFields(r.options) {
		state.Options[name] = *flag
	}
	for name, action := range r.traps {
		state.Traps[string(name)] = action
	}
	for frame := r.frames; frame != nil; frame = frame.outer {
		state.Frames = append(state.Frames, jobFrame{Name: frame.name, File: frame.file, Line: frame.line})
	}
	if seconds, ok := r.dynamicParameter("SECONDS"); ok {
		state.Seconds = atoiOrZero(seconds)
	}
	if r.special != nil {
		state.ShellPID, state.ShellPPID = r.special.pid, r.special.ppid
	}
	return state
}

// restoreJobState puts the state on a runtime the child has just made, and answers with the
// job's program, parsed.
func (r *Runtime) restoreJobState(ctx context.Context, state jobState) (Script, error) {
	definitions, err := parseScriptAtMode(state.Functions, 1, state.Options["bashMode"])
	if err != nil {
		return Script{}, err
	}
	for _, node := range definitions.program {
		if definition, ok := node.(functionDefinition); ok {
			definition.file = state.FunctionFiles[definition.name.value]
			r.functions[definition.name] = definition
		}
	}
	r.traceFunctions(state.Traced, true)
	for _, name := range state.Exported {
		r.exportFunction(name, true)
	}
	for name, value := range state.Vars {
		r.vars[name] = value
	}
	for name, array := range state.Indexed {
		r.arrays.set(name, nil)
		for position, index := range array.Live {
			r.arrays.setElement(name, index, array.Values[position])
		}
		r.arrays.indexed[name].unassigned = array.Unassigned
	}
	for name, array := range state.Associative {
		r.arrays.declareAssociative(name)
		restored := r.arrays.associative[name]
		for index, key := range array.Keys {
			restored.entries[key] = array.Values[index]
		}
		// Rebuilt as it walks, so the job's keys come out as the shell's do.
		restored.table.rebuild(array.Buckets, array.Keys)
		restored.unassigned = array.Unassigned
	}
	for name, attributes := range state.Attributes {
		r.attributes[name] = variableAttributes{integer: attributes.Integer, lower: attributes.Lower, upper: attributes.Upper, exported: attributes.Exported, nameref: attributes.Nameref, declared: attributes.Declared, trace: attributes.Trace}
	}
	for _, name := range state.Readonly {
		r.readonly[name] = struct{}{}
	}
	r.aliases = cloneMap(state.Aliases)
	r.aliasChain, r.aliasView = state.AliasChain, state.AliasView
	for name, flag := range shellOptionFields(r.options) {
		*flag = state.Options[name]
	}
	r.options.invocation = state.Invocation
	r.params = &parameters{name: state.Name, values: append([]string(nil), state.Positional...), function: state.Function}
	r.params.getopts = getoptsState{next: state.Getopts[0], sub: state.Getopts[1]}
	for name, action := range state.Traps {
		r.setTrap(trapName(name), action)
	}
	if len(state.ListedTraps) > 0 {
		r.listedTraps = map[trapName]string{}
		for name, action := range state.ListedTraps {
			r.listedTraps[trapName(name)] = action
		}
	}
	for index := len(state.Frames) - 1; index >= 0; index-- {
		frame := state.Frames[index]
		r.frames = &callFrame{name: frame.Name, file: frame.File, line: frame.Line, outer: r.frames}
	}
	// Through set, so a job that is a process of its own has the shell's umask for its process.
	r.scriptFile = state.ScriptFile
	r.mask.set(state.Umask)
	r.dirStack.below = append([]string(nil), state.DirStack...)
	r.special.started = time.Now().Add(-time.Duration(state.Seconds) * time.Second)
	if state.ShellPID != 0 {
		r.special.pid, r.special.ppid = state.ShellPID, state.ShellPPID
	}
	r.functionDepth, r.sourceDepth, r.errExitSuppressed = state.FunctionDepth, state.SourceDepth, state.ErrExitSuppressed
	r.subshellDepth = state.SubshellDepth + 1
	return parseScriptAtMode(state.Program, max(state.Line, 1), state.Options["bashMode"])
}

// shellOptionFields names every flag in shellOptions, for a codec that has to carry each
// one. A test holds it to the struct: a bool added there and not here fails.
func shellOptionFields(o *shellOptions) map[string]*bool {
	return map[string]*bool{
		"allExport": &o.allExport, "notify": &o.notify, "noClobber": &o.noClobber,
		"errExit": &o.errExit, "noGlob": &o.noGlob, "noExec": &o.noExec, "noUnset": &o.noUnset,
		"verbose": &o.verbose, "xtrace": &o.xtrace, "pipefail": &o.pipefail,
		"errTrace": &o.errTrace, "funcTrace": &o.funcTrace, "noCaseGlob": &o.noCaseGlob,
		"globStar": &o.globStar, "nullGlob": &o.nullGlob, "dotGlob": &o.dotGlob,
		"noCaseMatch": &o.noCaseMatch, "noHiddenGlob": &o.noHiddenGlob,
		"noHidSysGlob": &o.noHidSysGlob, "ignoreEOF": &o.ignoreEOF, "monitor": &o.monitor,
		"vi": &o.vi, "autoCD": &o.autoCD, "inheritErrExit": &o.inheritErrExit, "login": &o.login,
		"lastPipe": &o.lastPipe, "expandAliases": &o.expandAliases,
		"shiftVerbose": &o.shiftVerbose, "xpgEcho": &o.xpgEcho,
		"localVarInherit": &o.localVarInherit, "localVarUnset": &o.localVarUnset, "patsubReplacement": &o.patsubReplacement, "extQuote": &o.extQuote, "execFail": &o.execFail, "cdableVars": &o.cdableVars, "extDebug": &o.extDebug, "varRedirClose": &o.varRedirClose, "sourcePath": &o.sourcePath, "failGlob": &o.failGlob,
		"braceExpand": &o.braceExpand, "hashAll": &o.hashAll, "histExpand": &o.histExpand, "emacs": &o.emacs,
		"history": &o.history, "noLog": &o.noLog, "posix": &o.posix, "physical": &o.physical,
		"cdSpell": &o.cdSpell, "checkHash": &o.checkHash, "checkJobs": &o.checkJobs,
		"checkWinSize": &o.checkWinSize, "cmdHist": &o.cmdHist, "completionStripExe": &o.completionStripExe,
		"completeFullQuote": &o.completeFullQuote, "dirExpand": &o.dirExpand, "dirSpell": &o.dirSpell,
		"forceFignore": &o.forceFignore, "histAppend": &o.histAppend, "histReedit": &o.histReedit,
		"histVerify": &o.histVerify, "hostComplete": &o.hostComplete, "hupOnExit": &o.hupOnExit,
		"interactiveComments": &o.interactiveComments, "litHist": &o.litHist, "mailWarn": &o.mailWarn,
		"noEmptyCmdCompletion": &o.noEmptyCmdCompletion, "progComp": &o.progComp,
		"progCompAlias": &o.progCompAlias, "promptVars": &o.promptVars, "bashMode": &o.bashMode,
	}
}

func atoiOrZero(text string) int {
	value := 0
	for _, char := range text {
		if char < '0' || char > '9' {
			return value
		}
		value = value*10 + int(char-'0')
	}
	return value
}
