package applets_test

import (
	"os"
	"path/filepath"
	"testing"
)

// tar reads a compressed archive without being told how it is compressed, as busybox's does:
// `tar xf a.tar.gz` with no z. It read the gzip as tar and said `invalid tar archive:
// unexpected EOF`. The data's first bytes say, gzip's, bzip2's or xz's magic; busybox reads
// them from a file it can seek back in, and here a pipe is read the same way. A plain archive
// whose first name begins as bzip2's magic does is still a plain archive, for it says ustar.
func TestTar_readsCompressionFromTheData(t *testing.T) {
	dir := writeSmallFixture(t, map[string]string{"src/a.txt": "in tar\n", "BZh9.txt": "x\n"})
	if err := os.WriteFile(filepath.Join(dir, "b.tbz"), tarBzip2Fixture, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"-czf", "a.tgz", "src"}, {"-cJf", "a.txz", "src"}, {"-cf", "b.tar", "BZh9.txt"}} {
		if _, stderr, err := runSmall(t, dir, "", "tar", args...); err != nil {
			t.Fatalf("tar %v: %v (%s)", args, err, stderr)
		}
	}
	for _, test := range []struct{ name, want string }{
		{"a.tgz", "src/\nsrc/a.txt\n"},
		{"a.txz", "src/\nsrc/a.txt\n"},
		{"b.tbz", "src/\nsrc/a.txt\n"},
		{"b.tar", "BZh9.txt\n"},
	} {
		if got, stderr, err := runSmall(t, dir, "", "tar", "-tf", test.name); got != test.want || err != nil {
			t.Errorf("tar -tf %s = %q, %v (%s), want %q", test.name, got, err, stderr, test.want)
		}
		data, err := os.ReadFile(filepath.Join(dir, test.name))
		if err != nil {
			t.Fatal(err)
		}
		if got, stderr, err := runSmall(t, dir, string(data), "tar", "-tf", "-"); got != test.want || err != nil {
			t.Errorf("tar -tf - < %s = %q, %v (%s), want %q", test.name, got, err, stderr, test.want)
		}
	}
	if got, stderr, err := runSmall(t, dir, "", "tar", "-xOf", "a.tgz", "src/a.txt"); got != "in tar\n" || err != nil {
		t.Errorf("tar -xOf a.tgz = %q, %v (%s)", got, err, stderr)
	}
}
