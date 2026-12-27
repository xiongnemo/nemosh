package applets_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/xiongnemo/nemosh/internal/applets"
	"golang.org/x/sys/windows"
)

// iflag=, oflag= and the conversions about the file: busybox-w32's, and GNU's besides. Each answer is
// GNU dd 9.7's, and busybox's too where it has the flag. Every one was `invalid number`.
func TestDd_takesTheFlagsAndConversions(t *testing.T) {
	const letters, digits = "abcdefghij", "0123456789"
	for _, test := range []struct {
		args   []string
		stdout string
		output string
	}{
		{args: []string{"iflag=skip_bytes", "skip=3", "bs=4", "count=1"}, stdout: "defg"},
		{args: []string{"iflag=count_bytes", "count=4", "bs=3"}, stdout: "abcd"},
		{args: []string{"iflag=skip_bytes,count_bytes", "skip=2", "count=5", "bs=4"}, stdout: "cdefg"},
		{args: []string{"count=4B", "bs=3"}, stdout: "abcd"},
		{args: []string{"skip=4B", "bs=3"}, stdout: "efghij"},
		{args: []string{"iseek=1", "bs=4"}, stdout: "efghij"},
		{args: []string{"bs=5B", "count=1"}, stdout: "abcde"},
		{args: []string{"bs=1KiB", "count=1"}, stdout: letters},
		{args: []string{"iflag=nonblock,noatime,nocache"}, stdout: letters},
		{args: []string{"of=o", "bs=3", "count=1", "seek=1", "oflag=seek_bytes", "conv=notrunc"}, output: "0abc456789"},
		{args: []string{"of=o", "bs=2", "count=1", "oseek=2", "conv=notrunc"}, output: "0123ab6789"},
		{args: []string{"of=o", "oflag=append", "conv=notrunc"}, output: digits + letters},
		{args: []string{"of=o", "oflag=append"}, output: letters},
		{args: []string{"of=o", "oflag=dsync", "conv=fdatasync"}, output: letters},
		{args: []string{"of=o", "conv=nocreat,fsync"}, output: letters},
	} {
		dir := writeSmallFixture(t, map[string]string{"in": letters, "o": digits})
		stdout, stderr, err := runSmall(t, dir, "", "dd", append([]string{"if=in", "status=none"}, test.args...)...)
		if err != nil || stdout != test.stdout || stderr != "" {
			t.Errorf("dd %q: %q, %q, %v; want %q", test.args, stdout, stderr, err, test.stdout)
		}
		if data, _ := os.ReadFile(filepath.Join(dir, "o")); test.output != "" && string(data) != test.output {
			t.Errorf("dd %q left %q, want %q", test.args, data, test.output)
		}
	}
	for _, test := range []struct{ args, says string }{
		{"of=o conv=excl", "File exists"},
		{"of=new conv=nocreat", "No such file"},
		{"of=o oflag=direct", "oflag=direct is not supported"},
		{"of=o oflag=nosuch", "invalid argument 'nosuch' to 'oflag'"},
		{"of=o conv=ebcdic", "invalid conversion 'ebcdic'"},
	} {
		dir := writeSmallFixture(t, map[string]string{"in": letters, "o": digits})
		_, stderr, err := runSmall(t, dir, "", "dd", append([]string{"if=in"}, strings.Fields(test.args)...)...)
		if err == nil || !strings.Contains(stderr+err.Error(), test.says) {
			t.Errorf("dd %s: %q, %v; want %q", test.args, stderr, err, test.says)
		}
		if data, _ := os.ReadFile(filepath.Join(dir, "o")); string(data) != digits {
			t.Errorf("dd %s, refused, left %q", test.args, data)
		}
	}
}

// A pipe gives a record what one write put in it, and fullblock reads until the block is full.
func TestDd_fullblockGathersShortReads(t *testing.T) {
	dd, _ := applets.DefaultRegistry.Lookup("dd")
	for flag, want := range map[string]string{"iflag=nonblock": "abc", "iflag=fullblock": "abcd"} {
		input, feed := io.Pipe()
		go func() {
			_, _ = io.WriteString(feed, "abc")
			_, _ = io.WriteString(feed, "defgh")
			feed.Close()
		}()
		var stdout bytes.Buffer
		if err := dd.Run(context.Background(), []string{"bs=4", "count=1", "status=none", flag}, input, &stdout, io.Discard); err != nil || stdout.String() != want {
			t.Errorf("dd %s: %q, %v; want %q", flag, stdout.String(), err, want)
		}
		input.Close()
	}
}

// conv=sparse leaves a hole for each block of NULs, at the end of the file too, and the file reads
// as it would have.
func TestDd_sparseReadsTheSame(t *testing.T) {
	data := strings.Repeat("\x00", 200_000) + "x" + strings.Repeat("\x00", 300_000)
	dir := writeSmallFixture(t, map[string]string{"in": data})
	if _, stderr, err := runSmall(t, dir, "", "dd", "if=in", "of=o", "bs=4k", "conv=sparse", "status=none"); err != nil {
		t.Fatalf("%q, %v", stderr, err)
	}
	if copied, err := os.ReadFile(filepath.Join(dir, "o")); err != nil || string(copied) != data {
		t.Errorf("the copy is %d bytes, %v, and the same: %v", len(copied), err, string(copied) == data)
	}
}

// status=progress says what was copied, as GNU's says it at the end whatever the status, after the
// line it draws each second, which a copy that takes a second on a busy machine has.
func TestDd_progressSaysTheTotal(t *testing.T) {
	dir := writeSmallFixture(t, map[string]string{"in": strings.Repeat("a", 3_000_000)})
	_, stderr, err := runSmall(t, dir, "", "dd", "if=in", "of=o", "bs=1000", "status=progress")
	drawn := `(?:\r[0-9]+ bytes (?:\([^)]*\) )?copied, [0-9]+ s, [0-9.]+ [kMGTPE]?B/s *)`
	want := regexp.MustCompile(`^(?:` + drawn + `+\n)?3000\+0 records in\n3000\+0 records out\n3000000 bytes \(3\.0 MB, 2\.9 MiB\) copied, [0-9.e-]+ s, [0-9.]+ [kMGTPE]?B/s\n$`)
	if err != nil || !want.MatchString(stderr) {
		t.Errorf("it said %q, %v", stderr, err)
	}
}

// conv=noerror goes on past a block that cannot be read, and with sync puts NULs in its place, so
// what comes after is where it was. The block here is one another handle has locked.
func TestDd_noerrorPassesABadBlock(t *testing.T) {
	dir := writeSmallFixture(t, map[string]string{"in": "abcdefghij"})
	file, err := os.OpenFile(filepath.Join(dir, "in"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 4, 0, &windows.Overlapped{Offset: 4}); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, err := runSmall(t, dir, "", "dd", "if=in", "bs=4", "conv=noerror,sync", "status=none")
	if stdout != "abcd\x00\x00\x00\x00ij\x00\x00" || !strings.HasPrefix(stderr, "dd: in: ") || err != nil {
		t.Errorf("it copied %q and said %q, %v", stdout, stderr, err)
	}
	if stdout, _, err := runSmall(t, dir, "", "dd", "if=in", "bs=4", "status=none"); stdout != "abcd" || err == nil {
		t.Errorf("without noerror it copied %q, %v", stdout, err)
	}
}
