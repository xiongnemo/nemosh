package applets

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cp -r onto a disk that has no hard links, a stick formatted exFAT, copies a file with two names
// twice, as it did before it kept them; asked to keep them by -a or --preserve=links it says it
// cannot. The copy is the source's bytes and its own file, not a link to the source.
func TestCp_recursiveCopiesWhereNoLinkCanBeMade(t *testing.T) {
	refused := errors.New("Incorrect function.")
	saved := makeHardLink
	t.Cleanup(func() { makeHardLink = saved })
	for _, test := range []struct {
		name string
		keep cpKeep
		can  bool
		ok   bool
		same bool
	}{
		{"-r", cpKeep{}, true, true, true},
		{"-r, no links there", cpKeep{}, false, true, false},
		{"-r --preserve=links, no links there", cpKeep{links: true}, false, false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			source := filepath.Join(dir, "tree")
			if err := os.Mkdir(source, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(source, "a"), []byte("both\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Link(filepath.Join(source, "a"), filepath.Join(source, "b")); err != nil {
				t.Fatal(err)
			}
			makeHardLink = func(old, new string) error {
				if !test.can {
					return &os.LinkError{Op: "link", Old: old, New: new, Err: refused}
				}
				return os.Link(old, new)
			}
			var stdout, stderr bytes.Buffer
			run := &cpRun{flags: cpFlags{recurse: true, dereference: true, keep: test.keep, linksIfCan: true}, stdout: &stdout, stderr: &stderr}
			out := filepath.Join(dir, "out")
			got := run.copy(pathOperand{host: source, operand: "tree"}, pathOperand{host: out, operand: "out"}, true)
			if got != test.ok || run.failed == test.ok {
				t.Fatalf("copy = %v, failed %v, want %v; stderr %q", got, run.failed, test.ok, stderr.String())
			}
			if !test.ok {
				if want := "cp: cannot create hard link 'out/b': Incorrect function.\n"; stderr.String() != want {
					t.Errorf("stderr = %q, want %q", stderr.String(), want)
				}
				return
			}
			if stderr.Len() != 0 {
				t.Errorf("stderr = %q, want nothing", stderr.String())
			}
			first, errFirst := os.Stat(filepath.Join(out, "a"))
			second, errSecond := os.Stat(filepath.Join(out, "b"))
			original, errOriginal := os.Stat(filepath.Join(source, "a"))
			if err := errors.Join(errFirst, errSecond, errOriginal); err != nil {
				t.Fatal(err)
			}
			if os.SameFile(first, second) != test.same {
				t.Errorf("out/a and out/b are one file: %v, want %v", !test.same, test.same)
			}
			if os.SameFile(first, original) || os.SameFile(second, original) {
				t.Error("the copy is a link to its source")
			}
			if text, err := os.ReadFile(filepath.Join(out, "b")); err != nil || string(text) != "both\n" {
				t.Errorf("out/b holds %q, %v", text, err)
			}
		})
	}
}

// A copy that a later SOURCE of the same name replaced is not linked to: `cp -a d1/x d2/x d1/y out`
// left out/y holding d2/x's bytes, and answered 0. Measured against GNU's, whose y is d1's too.
func TestCp_linksOnlyToACopyThatIsStillThere(t *testing.T) {
	for _, option := range []string{"-a", "-r"} {
		dir := t.TempDir()
		for _, name := range []string{"d1", "d2", "out"} {
			if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		for name, text := range map[string]string{"d1/x": "one\n", "d2/x": "two\n"} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for _, name := range []string{"y", "z"} {
			if err := os.Link(filepath.Join(dir, "d1", "x"), filepath.Join(dir, "d1", name)); err != nil {
				t.Fatal(err)
			}
		}
		at := func(name string) string { return filepath.ToSlash(filepath.Join(dir, name)) }
		var stdout, stderr bytes.Buffer
		err := newCpApplet().Run(t.Context(), []string{option, at("d1/x"), at("d2/x"), at("d1/y"), at("d1/z"), at("out")}, nil, &stdout, &stderr)
		if err != nil {
			t.Fatalf("cp %s: %v (%s)", option, err, stderr.String())
		}
		for name, want := range map[string]string{"x": "two\n", "y": "one\n", "z": "one\n"} {
			if text, err := os.ReadFile(filepath.Join(dir, "out", name)); err != nil || string(text) != want {
				t.Errorf("cp %s: out/%s holds %q, %v, want %q", option, name, text, err, want)
			}
		}
		y, errY := os.Stat(filepath.Join(dir, "out", "y"))
		z, errZ := os.Stat(filepath.Join(dir, "out", "z"))
		if errY != nil || errZ != nil || !os.SameFile(y, z) {
			t.Errorf("cp %s: out/y and out/z are not one file (%v, %v)", option, errY, errZ)
		}
	}
}

// A name -i was answered no for keeps the file that was there, which is no copy: the next name was
// linked to it, and held the old file's bytes.
func TestCp_declinedNameIsNoCopyToLinkTo(t *testing.T) {
	for _, option := range []string{"-ai", "-ri"} {
		dir := t.TempDir()
		for _, name := range []string{"tree", "out"} {
			if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		for name, text := range map[string]string{"tree/a": "new\n", "out/a": "old a\n", "out/b": "old b\n"} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Link(filepath.Join(dir, "tree", "a"), filepath.Join(dir, "tree", "b")); err != nil {
			t.Fatal(err)
		}
		at := func(name string) string { return filepath.ToSlash(filepath.Join(dir, name)) }
		var stdout, stderr bytes.Buffer
		err := newCpApplet().Run(t.Context(), []string{option, "-T", at("tree"), at("out")}, strings.NewReader("n\ny\n"), &stdout, &stderr)
		if err != nil {
			t.Fatalf("cp %s: %v (%s)", option, err, stderr.String())
		}
		for name, want := range map[string]string{"a": "old a\n", "b": "new\n"} {
			if text, err := os.ReadFile(filepath.Join(dir, "out", name)); err != nil || string(text) != want {
				t.Errorf("cp %s: out/%s holds %q, %v, want %q", option, name, text, err, want)
			}
		}
	}
}
