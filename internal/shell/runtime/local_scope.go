package runtime

// localScope remembers what each name was before a function call made it its own. One per
// call; a nested call gets its own, so restoring unwinds in the order the calls did.
type localScope struct {
	saved map[string]savedVariable
	// outer is the scope of the call this one's was made from, nil for a call from the top; see
	// dynamic_unset.go.
	outer *localScope
	// tempenv marks a layer of prefix assignments over a call's scope, bash mode's for eval, `.`,
	// source and unset; see tempenv_scope.go.
	tempenv bool
	// options are the `set` options as they stood at `local -`, and target is where
	// they go back to when the call returns. nil when the call did not ask.
	options []bool
	target  *shellOptions
}

// savedVariable is all of a name before a call shadowed it: its value, an array of either
// kind, its attributes, and whether it was read-only or in the environment. Only the value
// was kept, so a local array wrote into the caller's -- `local a; a[0]=x` changed the
// global `a` -- and a local's attributes and export outlived the call.
type savedVariable struct {
	value, env string
	set, inEnv bool
	array      *indexedArray
	indexed    bool
	keys       *associativeArray
	attributes variableAttributes
	readonly   bool
	// temporary is a name bound above this by a prefix assignment, in bash mode, and not yet made
	// local; see tempenv_scope.go.
	temporary bool
}

// callRecord is what a function call has of its own: the frame FUNCNAME and caller read, its
// positional parameters, and its local scope, made in one allocation where they were three, and
// a fourth for the scope's map, which is now made only when something is made local. Each is
// still reached through its own pointer, and the record lives as long as any of them is held.
type callRecord struct {
	frame  callFrame
	params parameters
	scope  localScope
}

// copyLocals is the chain of call scopes a subshell takes in bash mode, where a subshell in a
// function is still in it, as bash's is: `local` works there, and an unset there of a caller's
// local takes it away, in the copy alone. Each scope's saved names are copied, an array among
// them too, so nothing the subshell does reaches the caller's; the options target is dropped,
// a subshell's `local -` having no call of the caller's to give options back to. nil outside a
// function, and outside bash mode, where busybox's subshell is in no function.
func (r *Runtime) copyLocals() *localScope {
	if !r.BashMode() || r.locals == nil {
		return nil
	}
	var head, tail *localScope
	for scope := r.locals; scope != nil; scope = scope.outer {
		copied := &localScope{tempenv: scope.tempenv}
		for name, saved := range scope.saved {
			if saved.array != nil {
				saved.array = saved.array.clone()
			}
			if saved.keys != nil {
				saved.keys = saved.keys.clone()
			}
			copied.save(name, saved)
		}
		if head == nil {
			head = copied
		} else {
			tail.outer = copied
		}
		tail = copied
	}
	return head
}

// save keeps what name was before the call made it its own, making the map the first time.
func (s *localScope) save(name string, saved savedVariable) {
	if s.saved == nil {
		s.saved = map[string]savedVariable{}
	}
	s.saved[name] = saved
}

// makeLocal gives the call a name of its own. The first time, what the name was is saved
// and the name is cleared: no value, no array, no attributes. The export flag stays, the
// rule in both references, so the local reaches a child once it has a value -- and until
// then nothing does. A name the call has already made local is left as it is, as both
// references leave it: `local x=1; local x` keeps 1. The call's own scope is the one, under any
// layer of prefix assignments, and in bash mode such a binding counts; see bashLocal.
func (r *Runtime) makeLocal(name string) {
	call := r.callScope()
	if r.BashMode() && r.bashLocal(call, name) {
		return
	}
	if _, already := call.saved[name]; already {
		return
	}
	r.newLocal(call, name)
}

// newLocal saves what name is in the call's scope and clears it.
func (r *Runtime) newLocal(call *localScope, name string) {
	saved := r.variableAsItIs(name)
	call.save(name, saved)
	exported := r.isExported(name)
	delete(r.vars, name)
	r.arrays.unset(name)
	r.env.Unset(name)
	delete(r.attributes, name)
	if exported {
		r.markExported(name)
	}
	if r.options.localVarInherit {
		r.inheritLocal(name, saved)
	}
	r.markVarMutation(name)
}

// variableAsItIs is all of a name as it stands, for a scope to put back.
func (r *Runtime) variableAsItIs(name string) savedVariable {
	saved := savedVariable{attributes: r.attributes[name]}
	saved.value, saved.set = r.vars[name]
	saved.env, saved.inEnv = r.env.LookupEnv(name)
	saved.array, saved.indexed = r.arrays.take(name)
	saved.keys = r.arrays.associative[name]
	_, saved.readonly = r.readonly[name]
	return saved
}

// restore puts back every name the call made local, and the options if it asked.
func (s *localScope) restore(r Runtime) {
	for name, saved := range s.saved {
		r.restoreVariable(name, saved)
	}
	if s.target != nil {
		for index, spec := range shellOptionSpecs {
			*spec.field(s.target) = s.options[index]
		}
	}
}

func (r *Runtime) restoreVariable(name string, saved savedVariable) {
	delete(r.vars, name)
	if saved.set {
		r.vars[name] = saved.value
	}
	r.env.Unset(name)
	if saved.inEnv {
		r.env.Set(name, saved.env)
	}
	r.arrays.unset(name)
	if saved.indexed {
		r.arrays.put(name, saved.array)
	}
	if saved.keys != nil {
		if r.arrays.associative == nil {
			r.arrays.associative = map[string]*associativeArray{}
		}
		r.arrays.associative[name] = saved.keys
	}
	delete(r.attributes, name)
	if saved.attributes != (variableAttributes{}) {
		r.attributes[name] = saved.attributes
	}
	delete(r.readonly, name)
	if saved.readonly {
		r.readonly[name] = struct{}{}
	}
	r.markVarMutation(name)
}

// saveOptions is `local -`: the `set` options -- `-e`, `-u`, pipefail and the rest --
// belong to the call from here on, so a function can `set -e` for its own body without
// leaving it set for its caller. busybox has it and so does bash; here it was `bad
// variable name`. Only the options `set` reaches, as in both: a `shopt` setting is not
// saved. Asked twice, the first answer stands, as it does for a variable.
func (s *localScope) saveOptions(options *shellOptions) {
	if s.target != nil {
		return
	}
	s.target = options
	for _, spec := range shellOptionSpecs {
		s.options = append(s.options, *spec.field(options))
	}
}
