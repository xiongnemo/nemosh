package applets

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stripRunner is a ProgramRunner that has strip, which writes stripped into the file it is given, or
// fails on one that holds no program.
type stripRunner struct{ dir string }

func (r stripRunner) Program(_ context.Context, name string) (Applet, bool) {
	return simpleApplet{name: name, run: func(args []string, _ io.Reader, _, stderr io.Writer) error {
		path := filepath.Join(r.dir, args[0])
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !strings.HasPrefix(string(data), "MZ") {
			_, _ = io.WriteString(stderr, "strip: "+args[0]+": file format not recognized\n")
			return ExitStatus(1)
		}
		return os.WriteFile(path, []byte("stripped"), 0o666)
	}}, name == "strip"
}

// install -s runs the strip on PATH, as busybox-w32's does, which said it had none whatever PATH held.
// One that fails leaves the copy, and install fails.
func TestInstall_stripsWithTheProgram(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string]string{"tool": "MZ...", "text": "hi"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	install, _ := DefaultRegistry.Lookup("install")
	for _, test := range []struct{ source, holds, says string }{
		{"tool", "stripped", ""},
		{"text", "hi", "strip: copy: file format not recognized\ninstall: strip\n"},
	} {
		var stderr bytes.Buffer
		ctx := WithProgramRunner(WithProcessView(context.Background(), hostProcessView{cwd: dir}), stripRunner{dir})
		err := install.Run(ctx, []string{"-s", test.source, "copy"}, strings.NewReader(""), io.Discard, &stderr)
		data, _ := os.ReadFile(filepath.Join(dir, "copy"))
		if string(data) != test.holds || stderr.String() != test.says || (err != nil) != (test.says != "") {
			t.Errorf("install -s %s: the copy holds %q, it said %q, %v", test.source, data, stderr.String(), err)
		}
	}
}
