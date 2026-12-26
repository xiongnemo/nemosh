package applets

import (
	"maps"
	"os"
	"slices"
	"testing"
)

// pidof -o takes %PPID, pidof's parent: the shell, which here runs pidof in its own process, so
// this one, as busybox's leaves out the shell that ran it. More than one -o leaves out each, and
// a list in one too. What is no pid matches none, as busybox compares it as text. %PPID was no
// number and passed over, and only the last -o counted.
func TestPidof_omitsTheParentAndEveryPidGiven(t *testing.T) {
	for _, test := range []struct {
		values []string
		want   []int
	}{
		{[]string{"%PPID"}, []int{os.Getpid()}},
		{[]string{"1", "2"}, []int{1, 2}},
		{[]string{"1,2", "%PPID"}, []int{1, 2, os.Getpid()}},
		{[]string{"abc"}, nil},
	} {
		got := slices.Sorted(maps.Keys(pidofOmissions(test.values)))
		if want := slices.Sorted(slices.Values(test.want)); !slices.Equal(got, want) {
			t.Errorf("-o %v leaves out %v, want %v", test.values, got, want)
		}
	}
}
