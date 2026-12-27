package usagetext

import (
	"compress/flate"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The shell's help is what the tables here say. The text is compared rather than the file, since one
// Go's deflate need not write what another's does.
func TestText_isWhatTheShellHolds(t *testing.T) {
	want, err := Text()
	if err != nil {
		t.Fatal(err)
	}
	packed, err := os.ReadFile(filepath.Join("..", "usage.bin"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(flate.NewReader(strings.NewReader(string(packed[4:]))))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatal("internal/capability/usage.bin is not what these tables say; run `go run ./tools/usagepack` and commit what it writes")
	}
}
