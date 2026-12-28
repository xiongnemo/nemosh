package applets

import (
	"context"
	"io"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// Lines ordered by their ranks are in the order comparing them whole puts them in, whatever orders
// them and however they tie.
func TestSort_ranksOrderAsComparingDoes(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 5))
	pieces := []string{"a", "b", "B", "10", "9", "-9", "0", "-0", "1.5", "1.25", "1e3", "0x1f", "inf", "-inf", "nan", "2K", "1M", "3k",
		"jan", "Feb", "dec", "v1.10", "v1.9", "v1.010", " ", "  ", "\t", ",", ",", "abcdefgh", "abcdefghi", "abcdefgh\x00", "\x00", "é", "\xff", ".", "+5", ""}
	lines := make([]string, 400)
	for index := range lines {
		var line strings.Builder
		for range random.IntN(5) {
			line.WriteString(pieces[random.IntN(len(pieces))])
		}
		lines[index] = line.String()
	}
	// Many that tie, in one key and in several, and texts that part long after they begin.
	for range 1200 {
		long := strings.Repeat("abcdefgh", random.IntN(4)) + pieces[random.IntN(6)] + strings.Repeat("\x00", random.IntN(2))
		lines = append(lines, long+","+pieces[random.IntN(8)]+","+pieces[random.IntN(3)]+" "+long)
	}
	for _, args := range [][]string{
		{}, {"-r"}, {"-n"}, {"-nr"}, {"-g"}, {"-gr"}, {"-h"}, {"-hr"}, {"-M"}, {"-Mr"}, {"-V"}, {"-f"}, {"-fr"}, {"-d"}, {"-i"}, {"-b"}, {"-s"}, {"-sr"}, {"-R"},
		{"-t,", "-k2"}, {"-t,", "-k2,2n"}, {"-t,", "-k2,2nr", "-k1,1"}, {"-t,", "-k2,2", "-k1,1n"}, {"-t,", "-k1,1", "-k2,2r"}, {"-k2,2"}, {"-k1.2,1.3"},
		{"-s", "-t,", "-k2,2n"}, {"-s", "-t,", "-k2,2r"}, {"-s", "-f"}, {"-s", "-k1,1M"}, {"-t,", "-k2,2M", "-k1,1f"}, {"-r", "-k2,2n"}, {"-n", "-k2,2"}, {"-k2b,2"},
	} {
		spec, _, err := parseSortArgs(context.Background(), args)
		if err != nil {
			t.Fatalf("sort %q: %v", args, err)
		}
		want := slices.Clone(lines)
		slices.SortStableFunc(want, func(left, right string) int { return spec.compare(left, right, true) })
		entries := make([]sortEntry, len(lines))
		for index, line := range lines {
			entries[index].line = line
		}
		spec.sortLines(entries)
		for index, entry := range entries {
			if entry.line != want[index] {
				t.Errorf("sort %q: line %d is %q, want %q", args, index, entry.line, want[index])
				break
			}
		}
		var kept []string
		for _, line := range want {
			if len(kept) == 0 || spec.compare(kept[len(kept)-1], line, false) != 0 {
				kept = append(kept, line)
			}
		}
		if got := spec.unique(entries); len(got) != len(kept) {
			t.Errorf("sort -u %q keeps %d lines, want %d", args, len(got), len(kept))
		}
	}
}

func TestFloatRank_isInOrder(t *testing.T) {
	values := []float64{math.Inf(-1), -math.MaxFloat64, -2, -1, -math.SmallestNonzeroFloat64, 0, math.SmallestNonzeroFloat64, 0.5, 1, 2, math.MaxFloat64, math.Inf(1)}
	for index := 1; index < len(values); index++ {
		if floatRank(values[index-1]) >= floatRank(values[index]) {
			t.Errorf("%v does not come before %v", values[index-1], values[index])
		}
	}
	if floatRank(math.Copysign(0, -1)) != floatRank(0) {
		t.Error("-0 and 0 are not one")
	}
	if floatRank(math.Inf(-1)) <= 1 {
		t.Error("-inf is not after nan, which is 1")
	}
}

// A number is read from each line once, not once for every line it is compared with.
func BenchmarkSort(b *testing.B) {
	random := rand.New(rand.NewPCG(1, 2))
	var text strings.Builder
	for range 50000 {
		for range 3 {
			for range 6 {
				text.WriteByte(byte('a' + random.IntN(26)))
			}
			text.WriteByte(',')
		}
		text.WriteString([]string{"-1.5", "20", "3.25", "1000"}[random.IntN(4)] + string(rune('0'+random.IntN(10))) + "\n")
	}
	applet, _ := DefaultRegistry.Lookup("sort")
	for _, args := range [][]string{{}, {"-t,", "-k4,4n"}, {"-t,", "-k2,2"}, {"-f"}, {"-s"}} {
		b.Run(strings.Join(append([]string{"sort"}, args...), "_"), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := applet.Run(context.Background(), args, strings.NewReader(text.String()), io.Discard, io.Discard); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
