package runtime

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xiongnemo/nemosh/internal/applets"
)

// testdata/gnu holds what Debian's own tools answered, measured: a few lines that make the files the
// commands are about, then each command after `--- `, what it printed on either stream, and its
// status in brackets. The commands of a file are run one after another in one directory, as they were
// there.
func TestGNUAnswers(t *testing.T) {
	files, err := filepath.Glob("testdata/gnu/*.txt")
	if err != nil || len(files) == 0 {
		t.Fatalf("no answers: %v", err)
	}
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		t.Run(strings.TrimSuffix(filepath.Base(file), ".txt"), func(t *testing.T) {
			blocks := strings.Split("\n"+string(content), "\n--- ")
			var script strings.Builder
			script.WriteString(blocks[0] + "\n")
			for index, block := range blocks[1:] {
				command, _, _ := strings.Cut(block, "\n")
				fmt.Fprintf(&script, "echo '--- %d'\neval '%s' 2>&1\necho \"[$?]\"\n", index, strings.ReplaceAll(command, "'", `'\''`))
			}
			t.Chdir(t.TempDir())
			var stdout, stderr bytes.Buffer
			rt := New(applets.DefaultRegistry, Streams{Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr})
			rt.EnterBashMode()
			rt.RunScript(context.Background(), script.String())
			answers := strings.Split("\n"+stdout.String(), "\n--- ")
			if len(answers) != len(blocks) {
				t.Fatalf("%d commands gave %d answers; stderr %q", len(blocks)-1, len(answers)-1, stderr.String())
			}
			for index, block := range blocks[1:] {
				command, want, _ := strings.Cut(strings.TrimSuffix(block, "\n"), "\n")
				_, got, _ := strings.Cut(strings.TrimSuffix(answers[index+1], "\n"), "\n")
				if got != want {
					t.Errorf("%s\nprinted %q\nwhere Debian's prints %q", command, got, want)
				}
			}
		})
	}
}
