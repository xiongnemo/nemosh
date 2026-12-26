package applets_test

import (
	"bytes"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// lzwCompress is compress(1)'s encoder, whose output is a .Z: codes of nine bits that grow, each group
// of eight written out whole when they do, and with clear set the table emptied each time it fills.
func lzwCompress(data []byte, most int, clear bool) []byte {
	output := []byte{0x1f, 0x9d, byte(0x80 | most)}
	bits, limit, free, clearing := 9, 1<<9-1, 257, false
	group, at := make([]byte, 0, 16), 0
	flush := func(size int) {
		output = append(output, append(group, make([]byte, 16)...)[:size]...)
		group, at = group[:0], 0
	}
	write := func(code int) {
		for bit := range bits {
			if at%8 == 0 {
				group = append(group, 0)
			}
			group[at/8] |= byte(code>>bit&1) << (at % 8)
			at++
		}
		if at == 8*bits {
			flush(bits)
		}
		if free <= limit && !clearing {
			return
		}
		if at > 0 {
			flush(bits)
		}
		if clearing {
			bits, limit, clearing = 9, 1<<9-1, false
			return
		}
		if bits++; bits == most {
			limit = 1 << most
		} else {
			limit = 1<<bits - 1
		}
	}
	table := map[[2]int]int{}
	last := int(data[0])
	for _, char := range data[1:] {
		if code, known := table[[2]int{last, int(char)}]; known {
			last = code
			continue
		}
		write(last)
		if free < 1<<most {
			table[[2]int{last, int(char)}] = free
			free++
		} else if clear {
			table, free, clearing = map[[2]int]int{}, 257, true
			write(256)
		}
		last = int(char)
	}
	write(last)
	return append(output, group...)
}

// uncompress, gunzip, zcat and tar read a .Z: every width of code, the table filled and cleared, and the
// code that names the entry it is about to make. busybox-w32's uncompress reads the same files.
func TestUncompress_readsDotZ(t *testing.T) {
	random := rand.New(rand.NewSource(3))
	noise := make([]byte, 300_000)
	for index := range noise {
		noise[index] = "abcdefgh\n"[random.Intn(9)]
	}
	for _, test := range []struct {
		name  string
		data  []byte
		most  int
		clear bool
	}{
		{"one byte", []byte("a"), 16, false},
		{"runs", bytes.Repeat([]byte("a"), 5000), 16, false},
		{"text", bytes.Repeat([]byte("the quick brown fox\n"), 900), 16, false},
		{"twelve bits", noise, 12, false},
		{"a full table", noise, 16, false},
		{"a cleared table", noise, 10, true},
	} {
		packed := lzwCompress(test.data, test.most, test.clear)
		if keep := os.Getenv("NEMOSH_KEEP_LZW"); keep != "" {
			_ = os.WriteFile(filepath.Join(keep, strings.ReplaceAll(test.name, " ", "-")+".Z"), packed, 0o644)
		}
		dir := writeSmallFixture(t, map[string]string{"f.Z": string(packed)})
		for _, args := range [][]string{{"uncompress", "-c", "f.Z"}, {"gunzip", "-c", "f.Z"}, {"zcat", "f.Z"}} {
			if stdout, stderr, err := runSmall(t, dir, "", args[0], args[1:]...); err != nil || stdout != string(test.data) {
				t.Errorf("%s, %q: %d bytes, %q, %v; want %d", test.name, args, len(stdout), stderr, err, len(test.data))
			}
		}
	}
	dir := writeSmallFixture(t, map[string]string{"f.Z": string(lzwCompress([]byte("hello hello hello\n"), 16, false)), "bad.Z": "\x1f\x9d\x90\xff\xff\xff\xff"})
	if _, stderr, err := runSmall(t, dir, "", "uncompress", "f.Z"); err != nil {
		t.Fatalf("uncompress f.Z: %q, %v", stderr, err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "f")); err != nil || string(data) != "hello hello hello\n" {
		t.Errorf("it made %q, %v", data, err)
	}
	if _, stderr, err := runSmall(t, dir, "", "uncompress", "-c", "bad.Z"); err == nil || !strings.Contains(stderr, "corrupted data") {
		t.Errorf("a damaged .Z: %q, %v", stderr, err)
	}
}

// Each family compresses and reads back at every level and under every name an option has.
func TestCompress_takesGNUsOptions(t *testing.T) {
	text := strings.Repeat("line of a file that repeats itself quite a lot\n", 500)
	for _, test := range []struct{ pack, unpack []string }{
		{[]string{"gzip", "--best", "--stdout", "f"}, []string{"gzip", "--decompress"}},
		{[]string{"gzip", "-n9c", "f"}, []string{"gunzip", "--to-stdout"}},
		{[]string{"gzip", "--fast", "-c", "f"}, []string{"zcat"}},
		{[]string{"bzip2", "-zs", "-c", "f"}, []string{"bzip2", "-d"}},
		{[]string{"bzip2", "--fast", "--stdout", "f"}, []string{"bzcat"}},
		{[]string{"xz", "-0", "-c", "f"}, []string{"xzcat"}},
		{[]string{"xz", "-9e", "-T0", "-c", "f"}, []string{"xz", "--decompress"}},
		{[]string{"xz", "--threads=4", "--check=sha256", "--stdout", "f"}, []string{"unxz"}},
		{[]string{"xz", "--check=none", "-z", "-c", "f"}, []string{"xz", "-d"}},
		{[]string{"xz", "--format=lzma", "-c", "f"}, []string{"unlzma"}},
		{[]string{"lzma", "-3", "-c", "f"}, []string{"lzcat"}},
	} {
		dir := writeSmallFixture(t, map[string]string{"f": text})
		packed, stderr, err := runSmall(t, dir, "", test.pack[0], test.pack[1:]...)
		if err != nil || len(packed) == 0 || len(packed) > len(text)/4 {
			t.Errorf("%q made %d bytes, %q, %v", test.pack, len(packed), stderr, err)
			continue
		}
		if plain, stderr, err := runSmall(t, dir, packed, test.unpack[0], test.unpack[1:]...); err != nil || plain != text {
			t.Errorf("%q of %q: %d bytes, %q, %v", test.unpack, test.pack, len(plain), stderr, err)
		}
	}
}

// What -k, -S, -r, -N, -v and -l do to files, gzip's words as GNU gzip 1.13 says them and xz's as xz
// 5.8 does.
func TestCompress_filesByGNUsOptions(t *testing.T) {
	text := strings.Repeat("line of a file that repeats itself quite a lot\n", 500)
	dir := writeSmallFixture(t, map[string]string{"a": text, "d/x": text, "d/sub/y": text, "d/z.gz": "kept"})
	past := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(dir, "a"), past, past); err != nil {
		t.Fatal(err)
	}
	run := func(want, says string, args ...string) {
		t.Helper()
		stdout, stderr, err := runSmall(t, dir, "", args[0], args[1:]...)
		if err != nil || stdout != want || !strings.HasPrefix(stderr, says) || says == "" && stderr != "" {
			t.Errorf("%q: %q, %q, %v; want %q, %q", args, stdout, stderr, err, want, says)
		}
	}
	there := func(names ...string) {
		t.Helper()
		for _, name := range names {
			missing := strings.HasPrefix(name, "!")
			if _, err := os.Stat(filepath.Join(dir, strings.TrimPrefix(name, "!"))); missing != (err != nil) {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
	run("", "", "gzip", "--keep", "a")
	there("a", "a.gz")
	run("", "a.gz:\t OK\n", "gzip", "-tv", "a.gz")
	run("", "", "gzip", "-S", ".zz", "a")
	there("!a", "a.zz")
	run("", "", "gunzip", "-S", ".zz", "a.zz")
	there("a", "!a.zz")
	run("", "", "gzip", "-r", "d")
	there("d/x.gz", "d/sub/y.gz", "!d/x", "d/z.gz", "!d/z.gz.gz")
	run("", "", "gunzip", "-qrf", "d/sub")
	there("d/sub/y")
	// -N stores the name and the time, and gives them back.
	run("", "", "gzip", "-Nf", "a")
	if err := os.Rename(filepath.Join(dir, "a.gz"), filepath.Join(dir, "other.gz")); err != nil {
		t.Fatal(err)
	}
	run("", "other.gz:\t 99.", "gunzip", "-Nv", "other.gz")
	there("a", "!other")
	if info, err := os.Stat(filepath.Join(dir, "a")); err != nil || !info.ModTime().Equal(past) {
		t.Errorf("-N gave it the time %v, %v", info.ModTime(), err)
	}
	run("", "", "xz", "-k", "a")
	if stdout, _, err := runSmall(t, dir, "", "xz", "-l", "a.xz"); err != nil ||
		!strings.HasPrefix(stdout, "Strms  Blocks   Compressed Uncompressed  Ratio  Check   Filename\n    1       1        ") || !strings.HasSuffix(stdout, "CRC64   a.xz\n") ||
		!strings.Contains(stdout, " 22.9 KiB ") {
		t.Errorf("xz -l: %q, %v", stdout, err)
	}
	if _, stderr, err := runSmall(t, dir, "", "xz", "a.xz"); err == nil || stderr != "xz: a.xz: File already has '.xz' suffix, skipping\n" {
		t.Errorf("xz of a .xz: %q, %v", stderr, err)
	}
	if _, stderr, err := runSmall(t, dir, "", "gzip", "a"); err != nil {
		t.Fatalf("gzip a: %q, %v", stderr, err)
	}
	if stdout, _, err := runSmall(t, dir, "", "gzip", "-l", "a.gz"); err != nil || !strings.HasPrefix(stdout, "         compressed        uncompressed  ratio uncompressed_name\n") ||
		!strings.Contains(stdout, " 23500  99.") || !strings.HasSuffix(stdout, "% a\n") {
		t.Errorf("gzip -l: %q, %v", stdout, err)
	}
}
