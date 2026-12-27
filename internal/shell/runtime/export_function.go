package runtime

import (
	"fmt"
	"io"
	"strings"
)

// Exported functions, bash's, in bash mode: `export -f name` passes the function on to the
// programs the shell starts, as BASH_FUNC_name%% in the environment, which a bash, or a nemosh
// in bash mode, takes back as a function when it starts. `xargs bash -c fn` and GNU parallel are
// what need it. busybox has none, and calls -f an illegal option, which nemosh and sh keep.

const (
	exportedFunctionPrefix = "BASH_FUNC_"
	exportedFunctionSuffix = "%%"
)

// exportFunctions is `export -f name...`, and `export -fn`: each function named given the
// attribute, or with -n has it taken away. A name that is no function is said, status 1, as
// bash says it. With no names the exported functions are listed.
func (r *Runtime) exportFunctions(names []string, unexport bool) int {
	if len(names) == 0 {
		for _, name := range r.sortedFunctionNames() {
			if definition := r.functions[functionName{value: name}]; definition.exported {
				io.WriteString(r.streams.Stdout, printFunction(definition)+"declare -fx "+name+"\n")
			}
		}
		return 0
	}
	status := 0
	for _, name := range names {
		if r.exportFunction(name, !unexport) != 0 {
			fmt.Fprintf(r.streams.Stderr, "%sexport: %s: not a function\n", r.diagnosticPrefix(), name)
			status = 1
		}
	}
	return status
}

// exportFunction gives a function the attribute or takes it away, which `declare -fx` and
// `declare -f +x` do too, saying nothing of a name that is no function, as bash's declare does.
func (r *Runtime) exportFunction(name string, exported bool) int {
	parsed, ok := newFunctionName(name)
	definition, found := r.functions[parsed]
	if !ok || !found {
		return 1
	}
	definition.exported = exported
	r.functions[parsed] = definition
	return 0
}

// withExportedFunctions is environment with each exported function in it, written from the
// definition as it is when a program starts, so one defined again is passed on as it is now.
func (r *Runtime) withExportedFunctions(environment []string) []string {
	for _, name := range r.sortedFunctionNames() {
		if definition := r.functions[functionName{value: name}]; definition.exported {
			environment = append(environment, exportedFunctionPrefix+name+exportedFunctionSuffix+"="+exportedFunctionText(definition))
		}
	}
	return environment
}

// exportedFunctionText is what follows the name: `() {`, which bash insists an imported one
// starts with, and the body, as declare -f prints it. A body that is no brace group, `f() (
// ... )`, goes into one, as bash puts it.
func exportedFunctionText(definition functionDefinition) string {
	_, body, _ := strings.Cut(printFunction(definition), "\n")
	body = strings.TrimSuffix(body, "\n")
	if !strings.HasPrefix(body, "{") {
		body = "{ \n" + body + "\n}"
	}
	return "() " + body
}

// importFunctions takes the functions passed on to the shell, as bash takes them when it
// starts: each BASH_FUNC_name%% whose value starts `() {` and reads as that one function and
// nothing more. One that reads as anything else -- a command after the brace was shellshock --
// is said and left out, and stays in the environment as it came, as bash leaves it. One taken
// is exported, and passed on from the function rather than from the variable.
func (r *Runtime) importFunctions() {
	for _, entry := range r.env.Environ() {
		key, value, _ := strings.Cut(entry, "=")
		name, prefixed := strings.CutPrefix(key, exportedFunctionPrefix)
		name, suffixed := strings.CutSuffix(name, exportedFunctionSuffix)
		if !prefixed || !suffixed || !strings.HasPrefix(value, "() {") {
			continue
		}
		parsed, err := parseScriptAtMode(name+" "+value, 1, true)
		definition, isFunction := functionDefinition{}, false
		if err == nil && len(parsed.program) == 1 {
			definition, isFunction = parsed.program[0].(functionDefinition)
		}
		if !isFunction || definition.name.value != name || definition.refused {
			fmt.Fprintf(r.streams.Stderr, "%serror importing function definition for `%s'\n", r.diagnosticPrefix(), name)
			continue
		}
		definition.exported, definition.file = true, "environment"
		r.functions[definition.name] = definition
		r.env.Unset(key)
		delete(r.vars, key)
	}
}
