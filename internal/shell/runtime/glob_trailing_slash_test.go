package runtime_test

import (
	"os"
	"path/filepath"
	"testing"
)

// A pattern ending in a slash matches directories, and a link to one, as in busybox and bash:
// `for d in */` is the way to walk the subdirectories. It matched files too, `t.csv/`, since
// Windows looks a file up with a slash after it as the file. The answers are busybox-w32's and
// bash's, measured on the same tree, which agree.
func TestGlob_aTrailingSlashMatchesOnlyDirectories(t *testing.T) {
	root := linkedDirectory(t)
	for _, name := range []string{"real/sub"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"r.csv", "real/f"} {
		if err := os.WriteFile(filepath.Join(root, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct{ script, want string }{
		{"echo *\n", "link r.csv real\n"},
		{"echo r*/\n", "real/\n"},
		{"echo */\n", "link/ real/\n"},
		{"for d in */; do echo \"[$d]\"; done\n", "[link/]\n[real/]\n"},
		{"echo *.csv/\n", "*.csv/\n"},
		{"echo */*/\n", "link/sub/ real/sub/\n"},
		{"echo */*\n", "link/f link/sub real/f real/sub\n"},
	} {
		t.Run(test.script, func(t *testing.T) {
			if stdout, status := runScriptCapturing("cd '" + root + "' && " + test.script); stdout != test.want || status != 0 {
				t.Errorf("got %q/%d, want %q/0", stdout, status, test.want)
			}
		})
	}
}
