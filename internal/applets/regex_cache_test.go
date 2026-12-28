package applets

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
)

// The patterns a program makes as it runs are kept only so far: awk kept every one, 560 MB of them
// after 200,000 lines of `$0 ~ ("^" $1 "$")`, where busybox takes 2.
func TestRegexCache_keepsNoMoreThanItSays(t *testing.T) {
	cache := regexCache{most: 8}
	compiled := 0
	ask := func(pattern string) *posixRegex {
		regex, err := cache.compile(pattern, func() (*posixRegex, error) {
			compiled++
			return compilePosix(pattern, rxSyntax{extended: true}, rxOptions{})
		})
		if err != nil {
			t.Fatal(err)
		}
		return regex
	}
	for index := range 100 {
		pattern := fmt.Sprintf("^a%d$", index)
		if first := ask(pattern); first != ask(pattern) || !first.MatchString(fmt.Sprintf("a%d", index)) {
			t.Fatalf("%s is not kept, or is another", pattern)
		}
		if len(cache.held) > cache.most {
			t.Fatalf("%d are kept, want %d at most", len(cache.held), cache.most)
		}
	}
	if compiled != 100 {
		t.Errorf("100 patterns were compiled %d times", compiled)
	}
	for range 3 {
		if _, err := cache.compile("(", func() (*posixRegex, error) { compiled++; return nil, fmt.Errorf("bad") }); err == nil {
			t.Fatal("a refusal is forgotten")
		}
	}
	if compiled != 101 {
		t.Errorf("a refusal was asked for again: %d", compiled)
	}
}

func TestAwkRegexCache_isBounded(t *testing.T) {
	var out, errs bytes.Buffer
	program := `BEGIN { for (i = 0; i < 5000; i++) if (("x" i) ~ ("^x" i "$")) n++; print n }`
	if err := newAwkApplet().Run(context.Background(), []string{program}, strings.NewReader(""), &out, &errs); err != nil || out.String() != "5000\n" {
		t.Fatalf("%q, %q, %v", out.String(), errs.String(), err)
	}
	if held := len(awkRegexCache.held); held > awkRegexCache.most {
		t.Errorf("%d patterns are kept, want %d at most", held, awkRegexCache.most)
	}
}

// [[ $x =~ PATTERN ]] in a loop compiled PATTERN every time round.
func TestCompileExtendedRegex_keepsThePattern(t *testing.T) {
	first, err := CompileExtendedRegex("^a(b+)$", false)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := CompileExtendedRegex("^a(b+)$", false)
	folded, _ := CompileExtendedRegex("^a(b+)$", true)
	if first != again || first == folded {
		t.Error("the same pattern is another expression, or -i's is the same one")
	}
	if folded.FindStringSubmatch("ABB") == nil || again.FindStringSubmatch("ABB") != nil {
		t.Error("the two are taken for each other")
	}
}

// split fills the array it is given again and again, and threw its storage away each time.
func TestAwkSplit_reusesItsArray(t *testing.T) {
	const lines = 5000
	text := strings.Repeat("one two three four five six\n", lines)
	allocations := testing.AllocsPerRun(3, func() {
		var out, errs bytes.Buffer
		if err := newAwkApplet().Run(context.Background(), []string{`{ n += split($0, a, " ") } END { print n, a[6], length(a) }`}, strings.NewReader(text), &out, &errs); err != nil || out.String() != "30000 six 6\n" {
			t.Fatalf("%q, %q, %v", out.String(), errs.String(), err)
		}
	})
	if allocations > 3*lines {
		t.Errorf("split over %d lines made %.0f allocations, want three a line at most", lines, allocations)
	}
}

// An array emptied and filled again holds what it was filled with, whatever it held before.
func TestAwkArray_clearLeavesNothing(t *testing.T) {
	var out, errs bytes.Buffer
	program := `BEGIN {
		split("a b c d", x); split("e", x); print length(x), x[1], (2 in x)
		split("1:2", x, ":"); for (k in x) printf "%s=%s ", k, x[k]; print ""
		for (i = 0; i < 5000; i++) y[i] = i; split("p q", y); print length(y), y[2], (4999 in y)
		delete y; print length(y); y["z"] = 1; for (k in y) print k
		s = "u v"; split(s, x); split(x[2] " w", x); print x[1] x[2]
	}`
	want := "1 e 0\n1=1 2=2 \n2 q 0\n0\nz\nvw\n"
	if err := newAwkApplet().Run(context.Background(), []string{program}, strings.NewReader(""), &out, &errs); err != nil || out.String() != want {
		t.Errorf("%q, %q, %v; want %q", out.String(), errs.String(), err, want)
	}
}
