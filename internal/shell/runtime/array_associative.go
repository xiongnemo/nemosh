package runtime

import (
	"maps"
	"sort"
	"sync/atomic"
)

// Associative arrays: `declare -A m`, `m[key]=value`, `${m[key]}`, `${!m[@]}`.
//
// A different data structure from the indexed kind rather than the same one with
// string keys, because the two answer different questions. An indexed array has an
// order and gaps -- `a[5]=x` on a three-element array leaves two empty slots, which
// is bash's behaviour and something a map cannot express. An associative array has
// keys and no order of its own.
//
// The keys come out in bash's order, busybox having no associative arrays: its hash
// table's, which is the same on every run and so can be kept to. See bashHashTable. They
// came out in the order they were first set, on the belief that bash's changed from one
// run to the next, and every `declare -p` and `${!m[@]}` of more than one key disagreed.

// associativeArray is one `declare -A` name.
type associativeArray struct {
	entries map[string]string
	// table is where the keys sit, and so the order they come out in. A key overwritten
	// keeps its place, as in bash.
	table bashHashTable
	// shared says another array may hold the same entries; see indexedArray.
	shared atomic.Bool
	// unassigned is an array declared and never given anything; see declareUnassigned.
	unassigned bool
}

func newAssociativeArray() *associativeArray {
	return &associativeArray{entries: map[string]string{}}
}

func (a *associativeArray) set(key, value string) {
	a.own()
	if _, existing := a.entries[key]; !existing {
		a.table.insert(key)
	}
	a.entries[key] = value
	a.unassigned = false
}

// remove takes a key out, keeping the order of the ones that remain.
func (a *associativeArray) remove(key string) {
	if _, present := a.entries[key]; !present {
		return
	}
	a.own()
	delete(a.entries, key)
	a.table.remove(key)
}

// keys is the keys in the order they come out in.
func (a *associativeArray) keys() []string {
	return a.table.order()
}

// clone is the array for a subshell, copied when one of the two is changed, as indexedArray's is.
func (a *associativeArray) clone() *associativeArray {
	a.shared.Store(true)
	copied := &associativeArray{entries: a.entries, table: a.table, unassigned: a.unassigned}
	copied.shared.Store(true)
	return copied
}

// own makes the entries this array's alone.
func (a *associativeArray) own() {
	if !a.shared.Load() {
		return
	}
	keys := a.keys()
	a.entries = maps.Clone(a.entries)
	size := a.table.size
	a.table = bashHashTable{}
	a.table.rebuild(size, keys)
	a.shared.Store(false)
}

// declareAssociative marks a name as associative, which is what `declare -A` is for.
// Declaring it twice is not an error and does not empty it, matching bash.
func (a *shellArrays) declareAssociative(name string) {
	if a.associative == nil {
		a.associative = map[string]*associativeArray{}
	}
	if _, exists := a.associative[name]; !exists {
		a.associative[name] = newAssociativeArray()
	}
}

// clearAssociative empties an associative array and keeps it declared, which is what
// `m=(...)` does to one before it writes the new keys.
func (a *shellArrays) clearAssociative(name string) {
	a.declareAssociative(name)
	a.associative[name] = newAssociativeArray()
}

func (a *shellArrays) isAssociative(name string) bool {
	_, ok := a.associative[name]
	return ok
}

func (a *shellArrays) setKey(name, key, value string) {
	a.declareAssociative(name)
	a.associative[name].set(key, value)
}

// keysOf is `${!m[@]}`.
func (a *shellArrays) keysOf(name string) []string {
	array, ok := a.associative[name]
	if !ok {
		return nil
	}
	return append([]string(nil), array.keys()...)
}

// valuesOf is `${m[@]}`, in the same order the keys come out in, so a script can walk
// the two together.
func (a *shellArrays) valuesOf(name string) []string {
	array, ok := a.associative[name]
	if !ok {
		return nil
	}
	keys := array.keys()
	values := make([]string, 0, len(keys))
	for _, key := range keys {
		values = append(values, array.entries[key])
	}
	return values
}

func (a *shellArrays) lookupKey(name, key string) (string, bool) {
	array, ok := a.associative[name]
	if !ok {
		return "", false
	}
	value, present := array.entries[key]
	return value, present
}

// associativeNames lists the declared names, sorted, for `declare -p`.
func (a *shellArrays) associativeNames() []string {
	names := make([]string, 0, len(a.associative))
	for name := range a.associative {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
