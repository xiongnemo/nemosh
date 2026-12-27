package applets

import "testing"

// %S is what GNU's find makes of the blocks and the size.
func TestFindSparseness(t *testing.T) {
	for _, test := range []struct {
		allocated, size int64
		want            string
	}{{0, 0, "1"}, {512, 0, "inf"}, {0, 1 << 20, "0"}, {16384, 10000, "1.6384"}, {4096, 3, "1365.33"}, {512, 100000000, "5.12e-06"}} {
		if got := findSparseness(test.allocated, test.size); got != test.want {
			t.Errorf("%d of %d: %s, want %s", test.allocated, test.size, got, test.want)
		}
	}
}
