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

// The spec's examples, as a measure: CommonMark 0.31.2's 652, and the 24 of GitHub's spec that
// show its extensions, each parsed and written as HTML and compared with what the spec says.
// CommonMark's are read without GitHub's extensions and GitHub's with them, as cmark-gfm's own
// tests read them: eleven of CommonMark's say what an extension changes, that a bare
// https://example.com is text and a <style> block raw.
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
	known := loadKnownFailures(t)
	passed := 0
	for id, example := range examples {
		gfm := strings.HasPrefix(id, "gfm-")
		got := renderHTML(parse(example.Markdown, gfm), gfm)
		_, listed := known[id]
		switch {
		case got == example.HTML:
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
