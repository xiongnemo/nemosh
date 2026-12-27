package applets

import (
	"math/rand"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// The table answers what Go's regexp answers, on patterns made up of every kind of piece it takes and
// text with characters of several bytes, and bytes that are none, among it: whether there is a match,
// where the first is and where all are, with their groups and without.
func TestPosixRegexTable_answersAsGo(t *testing.T) {
	random := rand.New(rand.NewSource(2))
	pieces := []string{"a", "b", ".", "[ab]", "[^a]", "(a|ab)", "(b*)", "(a|)", "a*", "b+", "a?", "(ab|b){1,2}", "^", "$", "\\w+", "(a*b)*", " ", "é", "[é-ü]+", "(^a|b)", "(b|$)", "abc", ".*", "[0-9][0-9]*"}
	letters := []string{"a", "a", "b", "b", " ", "c", "é", "ü", "\xff", "0", "1", "\n"}
	said := 0
	for round := range 6000 {
		var pattern strings.Builder
		for range 1 + random.Intn(4) {
			pattern.WriteString(pieces[random.Intn(len(pieces))])
		}
		compiled, err := compilePosix(pattern.String(), rxSyntax{extended: true}, rxOptions{fold: round%5 == 0})
		if err != nil {
			t.Fatalf("%s: %v", pattern.String(), err)
		}
		if compiled.table == nil {
			continue
		}
		compiled.table.asked = rxTableAfter
		for range 6 {
			var text strings.Builder
			for range random.Intn(12) {
				text.WriteString(letters[random.Intn(len(letters))])
			}
			line, limit := text.String(), random.Intn(4)-1
			for _, test := range []struct {
				what      string
				got, want any
			}{
				{"MatchString", compiled.MatchString(line), compiled.re.MatchString(line)},
				{"Match", compiled.Match([]byte(line)), compiled.re.MatchString(line)},
				{"FindStringIndex", compiled.FindStringIndex(line), compiled.re.FindStringIndex(line)},
				{"FindStringSubmatchIndex", compiled.FindStringSubmatchIndex(line), compiled.re.FindStringSubmatchIndex(line)},
				{"FindAllStringIndex", compiled.FindAllStringIndex(line, limit), compiled.re.FindAllStringIndex(line, limit)},
				{"FindAllStringSubmatchIndex", compiled.FindAllStringSubmatchIndex(line, limit), compiled.re.FindAllStringSubmatchIndex(line, limit)},
				{"split", compiled.split(line), compiled.re.Split(line, -1)},
			} {
				if !reflect.DeepEqual(test.got, test.want) {
					t.Fatalf("%s of %q in %q, %d: %v, and Go says %v", test.what, pattern.String(), line, limit, test.got, test.want)
				}
			}
			if _, ok := compiled.tableAll(line, -1, false); ok {
				said++
			}
		}
	}
	if said < 20000 {
		t.Errorf("the table answered only %d times", said)
	}
}

// A pattern that keeps wanting new states is left to Go's, one whose tries come to nothing over a long
// text is Go's for that text, and both are answered all the same.
func TestPosixRegexTable_givesUp(t *testing.T) {
	compiled, err := compilePosix("(a|b)*a(a|b){12}", rxSyntax{extended: true, braces: true}, rxOptions{})
	if err != nil {
		t.Fatal(err)
	}
	random := rand.New(rand.NewSource(3))
	var text strings.Builder
	for range 20000 {
		text.WriteByte("ab"[random.Intn(2)])
	}
	if got, want := compiled.FindStringIndex(text.String()), compiled.re.FindStringIndex(text.String()); !reflect.DeepEqual(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	if !compiled.table.refused || compiled.table.states != nil {
		t.Error("the table was kept")
	}
	if compiled, err = compilePosix("a.*b|c", rxSyntax{extended: true}, rxOptions{}); err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("a", 100000) + "c"
	if _, said := compiled.tableFirst(long, false); said {
		t.Error("it went over the text again for every a")
	}
	if got := compiled.FindStringIndex(long); !reflect.DeepEqual(got, []int{100000, 100001}) {
		t.Errorf("%v", got)
	}
}

// Two at once is one with the table and one without.
func TestPosixRegexTable_isUsedByOneAtATime(t *testing.T) {
	compiled, err := compilePosix("[0-9]+x", rxSyntax{extended: true}, rxOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	for range 4 {
		group.Go(func() {
			for range 2000 {
				if !compiled.MatchString("ab 123x") || compiled.MatchString("ab 123y") {
					t.Error("wrong")
					return
				}
			}
		})
	}
	group.Wait()
}
