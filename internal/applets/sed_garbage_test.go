package applets

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

// A line sed has nothing to do with is made a string, once, and nothing else: it also made a state
// for each line, a function for each address asked of it and a copy of the line to put its newline
// on, and was a fifth slower than v1.9.0 for it.
//
// Not under -race, for grep_garbage_test.go's reason.
func TestSed_aLineAllocatesItsTextAlone(t *testing.T) {
	if raceDetector {
		t.Skip("-race has sync.Pool drop what a pattern puts back, which this would count")
	}
	const lines = 10000
	text := strings.Repeat("a line that does not hold the pattern\n", lines)
	for _, script := range []string{"p", "/zzz/d", "s/zzz/y/", "5,7s/zzz/y/;/zzz/,/yyy/d", "$d"} {
		allocations := testing.AllocsPerRun(3, func() {
			var out, errs bytes.Buffer
			if err := newSedApplet().Run(context.Background(), []string{script}, strings.NewReader(text), &out, &errs); err != nil {
				t.Fatal(err)
			}
		})
		if allocations > lines+1000 {
			t.Errorf("sed %q over %d lines made %.0f allocations, want one a line and a thousand at most", script, lines, allocations)
		}
	}
}

// The state sed keeps is one for the whole run, so what belongs to a line has to go with it: a
// substitution t asks about, and the text a queued.
func TestSed_aLinesStateGoesWithIt(t *testing.T) {
	for _, test := range []struct{ script, input, want string }{
		// The first line's s made one, and the second's t is not to see it.
		{"1s/a/b/;2{t;s/$/!/}", "a\na\n", "b\na!\n"},
		{"1a\\\nq", "a\nb\n", "a\nq\nb\n"},
		{"1h;2G", "a\nb\n", "a\nb\na\n"},
		{"N;=", "a\nb\nc\nd\n", "2\na\nb\n4\nc\nd\n"},
		{"$!N;P;D", "a\nb\nc", "a\nb\nc\n"},
	} {
		var out, errs bytes.Buffer
		err := newSedApplet().Run(context.Background(), []string{test.script}, strings.NewReader(test.input), &out, &errs)
		if err != nil || out.String() != test.want {
			t.Errorf("sed %q: %q, %q, %v; want %q", test.script, out.String(), errs.String(), err, test.want)
		}
	}
}
