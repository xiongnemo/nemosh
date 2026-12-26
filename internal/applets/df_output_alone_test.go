package applets_test

import (
	"strings"
	"testing"
)

// `df --output=...` and `df -i` print their own table and no other, as GNU's do. Both printed
// the default table first, then theirs under it.
func TestDf_outputAndInodesPrintOnlyTheirTable(t *testing.T) {
	dir := t.TempDir()
	for _, test := range []struct {
		args    []string
		heading string
	}{
		{[]string{"--output=target", "."}, "Mounted on"},
		{[]string{"-i", "."}, "Filesystem"},
	} {
		stdout, stderr, err := runSmall(t, dir, "", "df", test.args...)
		lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
		if err != nil || len(lines) != 2 || !strings.HasPrefix(lines[0], test.heading) {
			t.Errorf("df %v = %q, %v (%s), want a heading %q and one row", test.args, stdout, err, stderr, test.heading)
		}
	}
}
