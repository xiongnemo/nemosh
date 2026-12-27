package applets

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// Each thing is asked once, whatever the count and however many ask.
func TestAskInParts_asksEachOnce(t *testing.T) {
	for _, count := range []int{0, 1, 3, 4, 7, 100, 1000} {
		asked := make([]atomic.Int32, count)
		askInParts(count, func(index int) { asked[index].Add(1) })
		for index := range asked {
			if got := asked[index].Load(); got != 1 {
				t.Fatalf("%d of %d was asked %d times", index, count, got)
			}
		}
	}
}

// A directory of many files is listed as each of them is alone: a script and a program run, a text
// does not, and each has its own size.
func TestLs_aLongListingOfManyIsEachOfThem(t *testing.T) {
	dir := t.TempDir()
	for index := range 60 {
		name, text := fmt.Sprintf("f%02d", index), strings.Repeat("x", index)
		if index%3 == 0 {
			text = "#!/bin/sh\n" + text
		}
		if index%7 == 0 {
			name += ".bat"
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	stdout, stderr, status := runApplet(t, "ls", []string{"-l"}, "")
	lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	if status != 0 || len(lines) != 61 {
		t.Fatalf("status %d, %q, %d lines", status, stderr, len(lines))
	}
	for index, line := range lines[1:] {
		fields := strings.Fields(line)
		alone, _, _ := runApplet(t, "ls", []string{"-l", fields[len(fields)-1]}, "")
		if strings.TrimSuffix(alone, "\n") != line {
			t.Errorf("%q in the listing, and %q alone", line, alone)
		}
		if runs := line[3] == 'x'; runs != (index%3 == 0 || index%7 == 0) {
			t.Errorf("%q", line)
		}
	}
}
