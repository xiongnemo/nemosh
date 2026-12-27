package applets_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// makeLiteral makes a file under a name Win32 reads as another, as Git's bash and WSL make one, and
// has it gone however the test ends: neither Explorer nor t.TempDir can remove what is left.
func makeLiteral(t *testing.T, path string) string {
	t.Helper()
	literal := `\\?\` + path
	if err := os.WriteFile(literal, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(literal) })
	return literal
}

func isThere(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// Windows reads nul.sh as the null device in every directory, so what Git's bash made with
// `> nul.sh` could be removed by nothing: rm said Permission denied, and rm -r of a directory with
// one in it failed.
func TestRm_removesAFileNamedAsADevice(t *testing.T) {
	directory := t.TempDir()
	for _, name := range []string{"nul", "nul.sh", "AUX.txt", "com1", "dot.", "space "} {
		literal := makeLiteral(t, filepath.Join(directory, name))
		stdout, stderr, err := runApplet(t, "rm", "-v", filepath.Join(directory, name))
		if err != nil || stderr != "" || !strings.HasPrefix(stdout, "removed '") {
			t.Errorf("rm %q: stdout %q, stderr %q, %v", name, stdout, stderr, err)
		}
		if isThere(literal) {
			t.Errorf("rm %q left it there", name)
		}
	}

	tree := filepath.Join(directory, "tree")
	if err := os.Mkdir(tree, 0o755); err != nil {
		t.Fatal(err)
	}
	makeLiteral(t, filepath.Join(tree, "nul.sh"))
	makeLiteral(t, filepath.Join(tree, "dot."))
	if _, stderr, err := runApplet(t, "rm", "-r", tree); err != nil || stderr != "" || isThere(tree) {
		t.Errorf("rm -r of a directory with nul.sh in it: %q, %v, still there: %v", stderr, err, isThere(tree))
	}
}

// Win32 drops a dot or a space a name ends in, so `rm dot.` removed the dot beside it and said it had
// removed 'dot.'.
func TestRm_leavesTheFileANameIsReadAs(t *testing.T) {
	directory := t.TempDir()
	plain := filepath.Join(directory, "dot")
	for _, name := range []string{"dot.", "dot "} {
		for _, command := range [][]string{{"rm", plain + name[3:]}, {"find", directory, "-name", name, "-delete"}} {
			if err := os.WriteFile(plain, nil, 0o644); err != nil {
				t.Fatal(err)
			}
			literal := makeLiteral(t, filepath.Join(directory, name))
			if _, stderr, err := runApplet(t, command[0], command[1:]...); err != nil || stderr != "" {
				t.Errorf("%q: stderr %q, %v", command, stderr, err)
			}
			if isThere(literal) || !isThere(plain) {
				t.Errorf("%q: %q there: %v, dot there: %v", command, name, isThere(literal), isThere(plain))
			}
		}
	}
	// With no such file the name is what it always was: `> dot.` here makes dot, and rm takes it back.
	if _, stderr, err := runApplet(t, "rm", plain+"."); err != nil || stderr != "" || isThere(plain) {
		t.Errorf("rm dot. with only dot there: %q, %v, still there: %v", stderr, err, isThere(plain))
	}
}

// A device's name with no file under it is not there, which -f passes over.
func TestRm_saysADeviceNameIsNotThere(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nul.sh")
	if _, stderr, err := runApplet(t, "rm", missing); err == nil || !strings.Contains(stderr, "No such file or directory") {
		t.Errorf("rm: stderr %q, %v", stderr, err)
	}
	if _, stderr, err := runApplet(t, "rm", "-f", missing); err != nil || stderr != "" {
		t.Errorf("rm -f: stderr %q, %v", stderr, err)
	}
}

// find -delete removes one too, where it said Permission denied.
func TestFindDelete_removesAFileNamedAsADevice(t *testing.T) {
	directory := t.TempDir()
	literal := makeLiteral(t, filepath.Join(directory, "nul.sh"))
	if _, stderr, err := runApplet(t, "find", directory, "-name", "nul*", "-delete"); err != nil || stderr != "" || isThere(literal) {
		t.Errorf("find -delete: stderr %q, %v, still there: %v", stderr, err, isThere(literal))
	}
}

// unlink, rmdir and mv take the file named too, and not the one Win32 reads the name as.
func TestLiteralNames_ofUnlinkRmdirAndMv(t *testing.T) {
	directory := t.TempDir()
	plain, named := filepath.Join(directory, "dot"), filepath.Join(directory, "dot.")
	if err := os.WriteFile(plain, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, command := range [][]string{{"unlink", named}, {"mv", named, filepath.Join(directory, "moved")}, {"mv", filepath.Join(directory, "nul.sh"), filepath.Join(directory, "moved")}} {
		literal := makeLiteral(t, command[1])
		if _, stderr, err := runApplet(t, command[0], command[1:]...); err != nil || stderr != "" || isThere(literal) || !isThere(plain) {
			t.Errorf("%q: stderr %q, %v, still there: %v, dot there: %v", command, stderr, err, isThere(literal), isThere(plain))
		}
	}
	if !isThere(filepath.Join(directory, "moved")) {
		t.Error("mv left nothing at its destination")
	}

	folder := filepath.Join(directory, "folder")
	literal := `\\?\` + folder + "."
	for _, made := range []string{folder, literal} {
		if err := os.Mkdir(made, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { os.Remove(literal) })
	if _, stderr, err := runApplet(t, "rmdir", folder+"."); err != nil || stderr != "" || isThere(literal) || !isThere(folder) {
		t.Errorf("rmdir folder.: stderr %q, %v, still there: %v, folder there: %v", stderr, err, isThere(literal), isThere(folder))
	}
}
