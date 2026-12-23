package markdown

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The spec's examples, as a measure: CommonMark 0.31.2's 652, the 24 of GitHub's spec that show
// its extensions, and the 30 of cmark-gfm's own extension tests, which have its footnotes, each
// parsed and written as HTML and compared with what they say. CommonMark's are read without
// GitHub's extensions and the others with them, as cmark-gfm's own tests read them: eleven of
// CommonMark's say what an extension changes, that a bare https://example.com is text and a
// <style> block raw.
//
// tests/commonmark/known-failures.txt lists the examples this parser renders otherwise, each
// with why. An example off the list that fails is a regression, and one on it that passes is a
// list that is out of date: both fail this test, so that the count in the README is the count.

type specExample struct {
	Markdown  string `json:"markdown"`
	HTML      string `json:"html"`
	Example   int    `json:"example"`
	Section   string `json:"section"`
	Extension string `json:"extension"`
}

func loadExamples(t *testing.T, name, prefix string) map[string]specExample {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "tests", "commonmark", name))
	if err != nil {
		t.Fatal(err)
	}
	var examples []specExample
	if err := json.Unmarshal(data, &examples); err != nil {
		t.Fatal(err)
	}
	byID := make(map[string]specExample, len(examples))
	for _, example := range examples {
		byID[prefix+strconv.Itoa(example.Example)] = example
	}
	return byID
}

func loadKnownFailures(t *testing.T) map[string]string {
	t.Helper()
	file, err := os.Open(filepath.Join("..", "..", "tests", "commonmark", "known-failures.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	known := map[string]string{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		id, why, _ := strings.Cut(line, " ")
		known[id] = why
	}
	return known
}

func TestSpecExamples(t *testing.T) {
	t.Parallel()
	examples := loadExamples(t, "spec.json", "commonmark-")
	for id, example := range loadExamples(t, "gfm-extensions.json", "gfm-") {
		examples[id] = example
	}
	for id, example := range loadExamples(t, "cmark-gfm-extensions.json", "cmark-gfm-") {
		examples[id] = example
	}
	known := loadKnownFailures(t)
	// cmark-gfm's extension tests write a checkbox as its own HTML writer does, and the GitHub
	// spec as commonmark.js would, which is how renderHTML writes one: the same element, its
	// attributes in another order. <IGNORE> is cmark-gfm's runner's mark for an example that
	// is only not to crash.
	checkboxes := strings.NewReplacer(
		`<input type="checkbox" disabled="" />`, `<input disabled="" type="checkbox">`,
		`<input type="checkbox" checked="" disabled="" />`, `<input checked="" disabled="" type="checkbox">`)
	passed := 0
	for id, example := range examples {
		gfm := !strings.HasPrefix(id, "commonmark-")
		got := renderHTML(parse(example.Markdown, gfm), gfm)
		want := example.HTML
		if strings.HasPrefix(id, "cmark-gfm-") {
			want = checkboxes.Replace(want)
		}
		_, listed := known[id]
		switch {
		case got == want || want == "<IGNORE>\n":
			passed++
			if listed {
				t.Errorf("%s (%s) passes now: take it off known-failures.txt", id, example.Section)
			}
		case !listed:
			t.Errorf("%s (%s)\n--- markdown\n%s--- want\n%s--- got\n%s", id, example.Section, example.Markdown, example.HTML, got)
		}
	}
	for id := range known {
		if _, ok := examples[id]; !ok {
			t.Errorf("known-failures.txt names %s, which is no example", id)
		}
	}
	t.Logf("%d of %d examples render as the spec says", passed, len(examples))
}
