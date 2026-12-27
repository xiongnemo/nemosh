package runtime

import (
	"maps"
	"math/rand"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// An array holds what a map of its elements would, whatever is stored and unset and in whatever
// order, and gives them in the order of their indices; and so does each copy of it, which neither
// changes the other.
func TestIndexedArray_holdsWhatAMapWould(t *testing.T) {
	random := rand.New(rand.NewSource(4))
	type held struct {
		array *shellArrays
		model map[int64]string
	}
	check := func(h held) {
		t.Helper()
		indices := slices.Sorted(maps.Keys(h.model))
		var values []string
		for _, index := range indices {
			values = append(values, h.model[index])
			if value, set := h.array.valueAt("a", index); !set || value != h.model[index] {
				t.Fatalf("at %d is %q, %v, want %q", index, value, set, h.model[index])
			}
		}
		if got := h.array.liveIndices("a"); !slices.Equal(got, indices) {
			t.Fatalf("the indices are %v, want %v", got, indices)
		}
		if got := h.array.liveValues("a"); !slices.Equal(got, values) || h.array.count("a") != len(values) {
			t.Fatalf("the values are %v, %d of them, want %v", got, h.array.count("a"), values)
		}
		if _, set := h.array.valueAt("a", 99); set {
			t.Fatal("99 is set")
		}
		array := h.array.indexed["a"]
		dense := len(indices) == 0 || indices[len(indices)-1] == int64(len(indices)-1)
		if array.at == nil != dense {
			t.Fatalf("it lists its indices, %v, where they are %v", array.at, indices)
		}
	}
	for range 200 {
		all := []held{{array: newShellArrays(), model: map[int64]string{}}}
		all[0].array.set("a", nil)
		for step := range 60 {
			h := all[random.Intn(len(all))]
			index := int64(random.Intn(12))
			value := strconv.Itoa(step)
			switch random.Intn(8) {
			case 0, 1:
				h.array.unsetElement("a", index)
				delete(h.model, index)
			case 2, 3, 4:
				h.array.setElement("a", index, value)
				h.model[index] = value
			case 5, 6:
				next := h.array.span("a")
				h.array.append("a", []string{value, "more"})
				h.model[next], h.model[next+1] = value, "more"
			case 7:
				if len(all) < 4 {
					all = append(all, held{array: h.array.clone(), model: maps.Clone(h.model)})
				}
			}
			for _, h := range all {
				check(h)
			}
		}
	}
}

// Adding an element to a long array costs what adding one to a short array does, and a subshell
// beside it copies nothing.
func TestIndexedArray_aLongOneCostsNoMore(t *testing.T) {
	arrays := newShellArrays()
	arrays.set("a", slices.Repeat([]string{"x"}, 100000))
	if count := testing.AllocsPerRun(1000, func() {
		arrays.append("a", []string{"y"})
		arrays.setElement("a", 5, "z")
		arrays.unsetElement("a", arrays.span("a")-1)
	}); count > 1 {
		t.Errorf("%v allocations to add one, set one and take one away", count)
	}
	if count := testing.AllocsPerRun(100, func() { arrays.clone() }); count > 6 {
		t.Errorf("%v allocations to copy it for a subshell", count)
	}
}

func TestIndexedArray_scriptsOverLongOnes(t *testing.T) {
	for _, test := range []struct{ script, want string }{
		{`a=(); for ((i=0;i<20000;i++)); do a+=($i); done; echo ${#a[@]} ${a[19999]} ${a[-1]}`, "20000 19999 19999\n"},
		{`a=({1..20000}); for i in "${!a[@]}"; do unset "a[i]"; done; echo ${#a[@]}; a+=(x); echo ${!a[@]}`, "0\n0\n"},
		{`a=({1..5}); (a[1]=in; unset 'a[0]'; echo ${a[@]} / ${!a[@]}); echo ${a[@]}`, "in 3 4 5 / 1 2 3 4\n1 2 3 4 5\n"},
		{`a=(1 2); x=$(a+=(3); echo ${#a[@]}); a+=(4 5); echo $x ${#a[@]} ${a[2]}`, "3 4 4\n"},
		{`declare -A m=([k]=1 [j]=2); (m[k]=9; unset 'm[j]'; m[n]=3; echo ${m[k]} ${#m[@]}); echo ${m[k]} ${#m[@]} ${m[n]-none}`, "9 2\n1 2 none\n"},
		{`a[3]=d; a[1]=b; a[0]=a; a[2]=c; echo ${a[@]} ${!a[@]}; unset 'a[1]'; a+=(e); echo ${!a[@]}`, "a b c d 0 1 2 3\n0 2 3 4\n"},
	} {
		stdout, stderr, status := runBashMode(t, test.script+"\n")
		if stdout != test.want || status != 0 {
			t.Errorf("%s: %q, %q, status %d, want %q", strings.TrimSpace(test.script), stdout, stderr, status, test.want)
		}
	}
}
