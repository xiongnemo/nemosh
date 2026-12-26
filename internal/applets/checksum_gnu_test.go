package applets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// GNU's long options for the checksum family, which busybox's has not: --quiet leaves out the
// OK lines, --status is -s, --ignore-missing passes over a file that is not there, and --strict
// is what busybox's -c does anyway, failing a list with a line it cannot read. Measured against
// Debian's coreutils 9.7; the words of the rest stay busybox's.
func TestChecksum_takesGNUOptions(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	gone := filepath.Join(dir, "gone")
	write := func(path, text string) string {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write(a, "a\n")
	write(b, "x\n")
	const sumA = "87428fc522803d31065e7bce3cf03fe475096631e5e07bbd7a0fde60c4cf25c7"
	const sumB = "0263829989b6fd954f72baaf2fc64bc2e2f01d692d4de72986ea808f6e99813f"
	const sumEmpty = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	mixed := write(filepath.Join(dir, "mixed"), sumA+"  "+a+"\n"+sumB+"  "+b+"\n")
	good := write(filepath.Join(dir, "good"), sumA+"  "+a+"\n")
	missing := write(filepath.Join(dir, "missing"), sumA+"  "+a+"\n"+sumEmpty+"  "+gone+"\n")
	onlyGone := write(filepath.Join(dir, "onlygone"), sumEmpty+"  "+gone+"\n")
	onlyBad := write(filepath.Join(dir, "onlybad"), sumEmpty+"  "+b+"\n"+sumEmpty+"  "+gone+"\n")
	junk := write(filepath.Join(dir, "junk"), sumA+"  "+a+"\njunk\n")

	for _, test := range []struct {
		args           []string
		stdout, stderr string
		status         int
	}{
		{[]string{"-c", "--quiet", mixed}, b + ": FAILED\n", "sha256sum: WARNING: 1 of 2 computed checksums did NOT match\n", 1},
		{[]string{"--check", "--quiet", good}, "", "", 0},
		{[]string{"-c", "--qu", mixed}, b + ": FAILED\n", "sha256sum: WARNING: 1 of 2 computed checksums did NOT match\n", 1},
		{[]string{"--check", "--status", mixed}, "", "", 1},
		{[]string{"-c", "--ignore-missing", missing}, a + ": OK\n", "", 0},
		{[]string{"-c", "--ignore-missing", "--quiet", missing}, "", "", 0},
		{[]string{"-c", "--ignore-missing", onlyGone}, "", "sha256sum: " + onlyGone + ": no file was verified\n", 1},
		// A file that is there and does not match is not verified either, as GNU counts it.
		{[]string{"-c", "--ignore-missing", onlyBad}, b + ": FAILED\n", "sha256sum: WARNING: 1 of 1 computed checksums did NOT match\nsha256sum: " + onlyBad + ": no file was verified\n", 1},
		{[]string{"-c", "--strict", junk}, a + ": OK\n", "sha256sum: WARNING: 1 of 2 computed checksums did NOT match\n", 1},
		{[]string{"-c", "--warn", junk}, a + ": OK\n", "sha256sum: invalid format\nsha256sum: WARNING: 1 of 2 computed checksums did NOT match\n", 1},
		{[]string{"--binary", a}, sumA + " *" + a + "\n", "", 0},
		{[]string{"--binary", "--text", a}, sumA + "  " + a + "\n", "", 0},
		{[]string{"--", a}, sumA + "  " + a + "\n", "", 0},
		{[]string{"--quiet", a}, "", "the --quiet option is meaningful only when verifying checksums", 1},
		{[]string{"--ignore-missing", a}, "", "the --ignore-missing option is meaningful only when verifying checksums", 1},
		{[]string{"--strict", a}, "", "the --strict option is meaningful only when verifying checksums", 1},
		{[]string{"--status", a}, "", "-s requires -c", 1},
		{[]string{"--st", a}, "", "ambiguous option -- st", 1},
		{[]string{"--quiet=1", "-c", good}, "", "option does not take an argument -- quiet", 1},
		{[]string{"--tag", a}, "", "unknown option -- tag", 1},
	} {
		stdout, stderr, status := runApplet(t, "sha256sum", test.args, "")
		if stdout != test.stdout || stderr != test.stderr || status != test.status {
			t.Errorf("sha256sum %q:\n got %q, %q, %d\nwant %q, %q, %d", test.args, stdout, stderr, status, test.stdout, test.stderr, test.status)
		}
	}
	// The family shares them: md5sum, and sha3sum with its -a.
	if stdout, stderr, status := runApplet(t, "md5sum", []string{"--binary", a}, ""); !strings.HasSuffix(stdout, " *"+a+"\n") || stderr != "" || status != 0 {
		t.Errorf("md5sum --binary: %q, %q, %d", stdout, stderr, status)
	}
	if _, stderr, status := runApplet(t, "sha3sum", []string{"-a", "256", "--quiet", a}, ""); status != 1 || !strings.Contains(stderr, "--quiet") {
		t.Errorf("sha3sum -a 256 --quiet: %q, %d", stderr, status)
	}
}
