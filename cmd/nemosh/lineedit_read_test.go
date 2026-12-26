package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The line read -e edits: -i's text is there with the cursor after it, nothing is coloured, and Tab
// completes a file's name as it is spelled, not a command's and not quoted.
func TestReadEditor_editsAPlainLine(t *testing.T) {
	directory := t.TempDir()
	for _, name := range []string{"a file.txt", "echoes", "sub/deep"} {
		path := filepath.Join(directory, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct{ start, keys, want string }{
		{"old", "er\r", "older"},
		{"old", "\x7f\x7f\x7fnew\r", "new"},
		{"one two", "\x01zero \r", "zero one two"},
		{"", "ech\t\r", "echoes "},
		{"", "a\t\r", "a file.txt "},
		{"see ", "su\t\t\r", "see sub/deep "},
		{"", "git\t\r", "git"},
	} {
		var screen bytes.Buffer
		editor := newLineEditor(strings.NewReader(test.keys), &screen, directory)
		editor.plain, editor.styling, editor.start = true, theme{}, test.start
		got, err := editor.readLine(context.Background(), "P: ")
		if err != nil || got != test.want {
			t.Errorf("%q and %q made %q (%v), want %q", test.start, test.keys, got, err, test.want)
		}
		if regexp.MustCompile(`\x1b\[[0-9;]*m`).MatchString(screen.String()) {
			t.Errorf("the line was coloured: %q", screen.String())
		}
	}
}
