package runtime

import (
	"math"
	"slices"
	"sync/atomic"
)

// An indexed array's storage, split from array.go to stay under the 250-line ceiling.
//
// bash's indexed arrays are sparse, to the largest index an int64 holds: `a=(p); a[3]=z` has
// two elements and `${!a[@]}` is `0 3`, and `a[0x7FFFFFFFFFFFFFFF]=x` is one element more.
// An array here was a slice grown to its largest index, with a map beside it saying which
// slots were set. So `a[10000000]=x` took 160 MB, and that last assignment grew a slice
// without end. Now an array is the elements it has, by index, and nothing else.
//
// An index is an int64 on every build, as bash's arrayind_t is an intmax_t: an int is 32 bits on
// windows/386, where `a[0x7FFFFFFFFFFFFFFF]=x` went to a[-1] and `d[1000000000000]=x` failed.

// indexedArray is one indexed array: its elements in the order of their indices, and beside them
// those indices, which are left out while they are 0, 1, 2 and on with no gap, as nearly every
// array's are. The end is where most are written, and an element there costs the same however
// many come before it.
//
// It was a map and a sorted list of its keys, made again for every index added, so filling an
// array with `a+=($i)` or `a[i]=$i` took a time that grew with the square of its length: 13
// seconds for 20,000 elements, where bash takes a tenth of one.
type indexedArray struct {
	values []string
	at     []int64
	// shared says another array may hold the same elements, a subshell's or the shell's it came
	// from, so they are copied before the first change.
	shared atomic.Bool
	// unassigned is an array declared and never given anything; see declareUnassigned.
	unassigned bool
}

func newIndexedArray() *indexedArray { return &indexedArray{} }

// clone is the array as it stands, for a subshell to change without changing this one. Nothing is
// copied until one of the two is changed: `x=$(...)` beside an array of 20,000 copied them all.
func (array *indexedArray) clone() *indexedArray {
	array.shared.Store(true)
	copied := &indexedArray{values: array.values, at: array.at, unassigned: array.unassigned}
	copied.shared.Store(true)
	return copied
}

// own makes the elements this array's alone.
func (array *indexedArray) own() {
	if array.shared.Load() {
		array.values, array.at = slices.Clone(array.values), slices.Clone(array.at)
		array.shared.Store(false)
	}
}

// makeRoom is for a number of elements about to be stored.
func (array *indexedArray) makeRoom(count int) {
	array.own()
	if count > 1 {
		array.values = slices.Grow(array.values, count)
	}
}

// find is where the element of an index is, or would go.
func (array *indexedArray) find(index int64) (int, bool) {
	count := len(array.values)
	if array.at == nil {
		if index < 0 {
			return 0, false
		}
		if index < int64(count) {
			return int(index), true
		}
		return count, false
	}
	if index > array.at[count-1] {
		return count, false
	}
	return slices.BinarySearch(array.at, index)
}

// indexAt is the index of the element at a place.
func (array *indexedArray) indexAt(place int) int64 {
	if array.at == nil {
		return int64(place)
	}
	return array.at[place]
}

func (array *indexedArray) store(index int64, value string) {
	array.own()
	array.unassigned = false
	place, exists := array.find(index)
	if exists {
		array.values[place] = value
		return
	}
	if array.at != nil || index != int64(len(array.values)) {
		array.listIndices()
		array.at = slices.Insert(array.at, place, index)
	}
	array.values = slices.Insert(array.values, place, value)
	array.closeGaps()
}

func (array *indexedArray) remove(index int64) {
	place, exists := array.find(index)
	if !exists {
		return
	}
	array.own()
	last := len(array.values) - 1
	if array.at != nil || place != last {
		array.listIndices()
		if place == 0 {
			array.at = array.at[1:]
		} else {
			array.at = slices.Delete(array.at, place, place+1)
		}
	}
	if place == 0 {
		// The first goes without the rest being moved, so an array can be emptied from its front.
		array.values[0], array.values = "", array.values[1:]
	} else {
		array.values = slices.Delete(array.values, place, place+1)
	}
	array.closeGaps()
}

// listIndices writes out the indices of an array that has no gap, which is about to have one.
func (array *indexedArray) listIndices() {
	if array.at == nil {
		array.at = make([]int64, len(array.values), len(array.values)+1)
		for place := range array.at {
			array.at[place] = int64(place)
		}
	}
}

// closeGaps leaves the indices out again once they are 0 and on.
func (array *indexedArray) closeGaps() {
	if count := len(array.at); count == 0 || array.at[0] == 0 && array.at[count-1] == int64(count-1) {
		array.at = nil
	}
}

// has reports an indexed array of this name, empty or not.
func (a *shellArrays) has(name string) bool {
	_, ok := a.indexed[name]
	return ok
}

// valueAt is one element, and whether that index is set.
func (a *shellArrays) valueAt(name string, index int64) (string, bool) {
	array, ok := a.indexed[name]
	if !ok {
		return "", false
	}
	if place, set := array.find(index); set {
		return array.values[place], true
	}
	return "", false
}

// indexedFor is the array of this name, made empty if there was none.
func (a *shellArrays) indexedFor(name string) *indexedArray {
	if a.indexed == nil {
		a.indexed = map[string]*indexedArray{}
	}
	array, ok := a.indexed[name]
	if !ok {
		array = newIndexedArray()
		a.indexed[name] = array
	}
	return array
}

// unsetElement removes one subscript, leaving a gap, as bash does: `unset a[1]` on `(x y z)`
// leaves indices 0 and 2 holding x and z.
func (a *shellArrays) unsetElement(name string, index int64) {
	if array, ok := a.indexed[name]; ok {
		array.remove(index)
	}
}

// span is one past the highest index set, which is what a negative subscript counts back
// from and where `a+=(x)` begins, as bash counts.
func (a *shellArrays) span(name string) int64 {
	array, ok := a.indexed[name]
	if !ok || len(array.values) == 0 {
		return 0
	}
	if last := array.indexAt(len(array.values) - 1); last < math.MaxInt64 {
		return last + 1
	}
	return math.MaxInt64
}

// isLive reports whether one index of a name is set.
func (a *shellArrays) isLive(name string, index int64) bool {
	_, set := a.valueAt(name, index)
	return set
}

// liveIndices is the set subscripts of a name, in order: what `${!a[@]}` answers and what
// the `[@]` and `[*]` forms are built from.
func (a *shellArrays) liveIndices(name string) []int64 {
	array, ok := a.indexed[name]
	if !ok {
		return nil
	}
	indices := make([]int64, len(array.values))
	for place := range indices {
		indices[place] = array.indexAt(place)
	}
	return indices
}

// liveValues is `${a[@]}`: the elements that are set, in index order.
func (a *shellArrays) liveValues(name string) []string {
	array, ok := a.indexed[name]
	if !ok {
		return nil
	}
	return append(make([]string, 0, len(array.values)), array.values...)
}

// count is `${#a[@]}`: how many elements are set.
func (a *shellArrays) count(name string) int {
	if array, ok := a.indexed[name]; ok {
		return len(array.values)
	}
	return 0
}

// indexedNames is every indexed array's name.
func (a *shellArrays) indexedNames() []string {
	names := make([]string, 0, len(a.indexed))
	for name := range a.indexed {
		names = append(names, name)
	}
	return names
}

// take is the array of this name as it stands, for `local` to put back with put.
func (a *shellArrays) take(name string) (*indexedArray, bool) {
	array, ok := a.indexed[name]
	return array, ok
}

func (a *shellArrays) put(name string, array *indexedArray) {
	if a.indexed == nil {
		a.indexed = map[string]*indexedArray{}
	}
	a.indexed[name] = array
}
