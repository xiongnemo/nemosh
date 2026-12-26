package applets

import (
	"os"
	"path/filepath"
	"testing"
)

// ln -sr holds the way from the link's directory to its target, whether either is there or not. Making
// the link needs a privilege this machine may not give, so the way alone is asked for.
func TestRelativeTarget(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ link, target, want string }{
		{"a/b/link", "a/file", "../file"},
		{"link", "a/b", "a/b"},
		{"a/link", "a/b/missing", "b/missing"},
		{"a/b/link", "nowhere/x", "../../nowhere/x"},
		{"a/link", "a", "."},
	} {
		got, err := relativeTarget(filepath.Join(root, test.link), filepath.Join(root, test.target))
		if err != nil || got != test.want {
			t.Errorf("from %s to %s: %q, %v; want %q", test.link, test.target, got, err, test.want)
		}
	}
}
