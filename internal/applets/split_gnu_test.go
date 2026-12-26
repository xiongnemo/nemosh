package applets_test

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// split takes GNU's -n, -d, -x, -e and --additional-suffix, which busybox's has not got, and
// each case is what Debian's coreutils 9.7 wrote for it: -n N gives the first size%N files a byte
// more, l/N runs each chunk to the end of the line its last byte is in and leaves a chunk a line
// ran past empty, r/N deals lines out in turn, all N files are made unless -e, and digits widen
// past x89 to x9000 rather than run out when no -a fixed their length.
func TestSplit_takesGNUOptions(t *testing.T) {
	lines := func(from, to int) string {
		var text strings.Builder
		for n := from; n <= to; n++ {
			fmt.Fprintf(&text, "%d\n", n)
		}
		return text.String()
	}
	empties := func(names ...string) map[string]string {
		files := map[string]string{}
		for _, name := range names {
			files[name] = ""
		}
		return files
	}
	with := func(files map[string]string, more map[string]string) map[string]string {
		for name, body := range more {
			files[name] = body
		}
		return files
	}
	// 101 lines a file each: x00 to x89, then x9000 to x9010.
	widened := map[string]string{}
	for n := 0; n <= 89; n++ {
		widened[fmt.Sprintf("x%02d", n)] = fmt.Sprintf("%d\n", n+1)
	}
	for n := 0; n <= 10; n++ {
		widened[fmt.Sprintf("x90%02d", n)] = fmt.Sprintf("%d\n", n+91)
	}
	for _, test := range []struct {
		args []string
		want map[string]string
	}{
		{[]string{"-d", "-l", "2", "input"}, map[string]string{"x00": "l1\r\nl2\r\n", "x01": "l3\nl4\n", "x02": "l5"}},
		{[]string{"-d", "-a", "3", "-l", "2", "input"}, map[string]string{"x000": "l1\r\nl2\r\n", "x001": "l3\nl4\n", "x002": "l5"}},
		{[]string{"--numeric-suffixes=5", "-l", "2", "input"}, map[string]string{"x05": "l1\r\nl2\r\n", "x06": "l3\nl4\n", "x07": "l5"}},
		{[]string{"--nume=007", "-l", "2", "input"}, map[string]string{"x07": "l1\r\nl2\r\n", "x08": "l3\nl4\n", "x09": "l5"}},
		{[]string{"--hex-suffixes=9", "-l", "2", "input"}, map[string]string{"x09": "l1\r\nl2\r\n", "x0a": "l3\nl4\n", "x0b": "l5"}},
		{[]string{"--additional-suffix=.txt", "-d", "-l", "2", "input"}, map[string]string{"x00.txt": "l1\r\nl2\r\n", "x01.txt": "l3\nl4\n", "x02.txt": "l5"}},
		{[]string{"--add", ".x", "-l", "2", "input"}, map[string]string{"xaa.x": "l1\r\nl2\r\n", "xab.x": "l3\nl4\n", "xac.x": "l5"}},
		{[]string{"--suffix-length=1", "--lines=3", "input"}, map[string]string{"xa": "l1\r\nl2\r\nl3\n", "xb": "l4\nl5"}},
		{[]string{"-d", "-l", "1", "lots"}, widened},
		{[]string{"-n", "3", "input"}, map[string]string{"xaa": "l1\r\nl2", "xab": "\r\nl3\n", "xac": "l4\nl5"}},
		{[]string{"--numb=3", "-d", "input", "p"}, map[string]string{"p00": "l1\r\nl2", "p01": "\r\nl3\n", "p02": "l4\nl5"}},
		{[]string{"-n", "10", "input"}, map[string]string{"xaa": "l1", "xab": "\r\n", "xac": "l2", "xad": "\r\n", "xae": "l3", "xaf": "\nl", "xag": "4", "xah": "\n", "xai": "l", "xaj": "5"}},
		{[]string{"-n", "20", "input"}, with(empties("xaq", "xar", "xas", "xat"), map[string]string{"xaa": "l", "xab": "1", "xac": "\r", "xad": "\n", "xae": "l", "xaf": "2", "xag": "\r", "xah": "\n", "xai": "l", "xaj": "3", "xak": "\n", "xal": "l", "xam": "4", "xan": "\n", "xao": "l", "xap": "5"})},
		{[]string{"-e", "-n", "20", "input"}, map[string]string{"xaa": "l", "xab": "1", "xac": "\r", "xad": "\n", "xae": "l", "xaf": "2", "xag": "\r", "xah": "\n", "xai": "l", "xaj": "3", "xak": "\n", "xal": "l", "xam": "4", "xan": "\n", "xao": "l", "xap": "5"}},
		{[]string{"-n", "l/3", "input"}, map[string]string{"xaa": "l1\r\nl2\r\n", "xab": "l3\n", "xac": "l4\nl5"}},
		{[]string{"-n", "l/4", "long"}, map[string]string{"xaa": "aaaaaaaaaaaa\n", "xab": "", "xac": "", "xad": "b\n"}},
		{[]string{"-e", "-n", "l/4", "long"}, map[string]string{"xaa": "aaaaaaaaaaaa\n", "xab": "b\n"}},
		{[]string{"-n", "l/20", "input"}, with(empties("xab", "xac", "xad", "xaf", "xag", "xah", "xaj", "xak", "xam", "xan", "xap", "xaq", "xar", "xas", "xat"), map[string]string{"xaa": "l1\r\n", "xae": "l2\r\n", "xai": "l3\n", "xal": "l4\n", "xao": "l5"})},
		{[]string{"-n", "r/2", "input"}, map[string]string{"xaa": "l1\r\nl3\nl5", "xab": "l2\r\nl4\n"}},
		{[]string{"-n", "r/7", "input"}, map[string]string{"xaa": "l1\r\n", "xab": "l2\r\n", "xac": "l3\n", "xad": "l4\n", "xae": "l5", "xaf": "", "xag": ""}},
		{[]string{"--e", "-n", "r/7", "input"}, map[string]string{"xaa": "l1\r\n", "xab": "l2\r\n", "xac": "l3\n", "xad": "l4\n", "xae": "l5"}},
		{[]string{"-n", "3", "empty"}, empties("xaa", "xab", "xac")},
		{[]string{"-n", "r/3", "empty"}, empties("xaa", "xab", "xac")},
		{[]string{"-n", "1000", "input"}, nil},
		{[]string{"-n", "l/2", "many"}, map[string]string{"xaa": lines(1, 15), "xab": lines(16, 27)}},
	} {
		dir := splitFixture(t)
		view := permuteTestView{cwd: dir}
		if _, stderr, err := runPermuted(t, view, "", append([]string{"split"}, test.args...)...); err != nil || stderr != "" {
			t.Errorf("split %q: %q, %v", test.args, stderr, err)
			continue
		}
		got := splitOutputs(t, dir)
		if test.want == nil {
			// -n 1000 takes three letters: xaaa to xbml, the first 16 a byte each.
			if len(got) != 1000 || got["xaaa"] != "l" || got["xaap"] != "5" || got["xbml"] != "" {
				t.Errorf("split %q wrote %d files, xaaa %q, xaap %q", test.args, len(got), got["xaaa"], got["xaap"])
			}
			continue
		}
		if len(got) != len(test.want) {
			t.Errorf("split %q wrote %q, want %q", test.args, sortedNames(got), sortedNames(test.want))
			continue
		}
		for name, want := range test.want {
			if body, ok := got[name]; !ok || body != want {
				t.Errorf("split %q: %s holds %q (%v), want %q", test.args, name, body, ok, want)
			}
		}
	}
}

// K/N writes chunk K alone to stdout and makes no file.
func TestSplit_extractsOneChunkAsGNUDoes(t *testing.T) {
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"-n", "2/3", "input"}, "\r\nl3\n"},
		{[]string{"-n", "3/3", "input"}, "l4\nl5"},
		{[]string{"-n", "1/10", "input"}, "l1"},
		{[]string{"-n", "7/10", "input"}, "4"},
		{[]string{"-n", "l/2/3", "input"}, "l3\n"},
		{[]string{"-n", "l/1/3", "long"}, "aaaaaaaaaaaa\n"},
		{[]string{"-n", "l/3/4", "long"}, ""},
		{[]string{"-n", "l/4/4", "long"}, "b\n"},
		{[]string{"-n", "r/2/2", "input"}, "l2\r\nl4\n"},
		{[]string{"-n", "1/3", "empty"}, ""},
	} {
		dir := splitFixture(t)
		view := permuteTestView{cwd: dir}
		stdout, stderr, err := runPermuted(t, view, "", append([]string{"split"}, test.args...)...)
		if stdout != test.want || stderr != "" || err != nil {
			t.Errorf("split %q: got %q, %q, %v; want %q", test.args, stdout, stderr, err, test.want)
		}
		if got := splitOutputs(t, dir); len(got) != 0 {
			t.Errorf("split %q made %q", test.args, sortedNames(got))
		}
	}
	// A pipe has no size to reckon chunks from, so it is read to its end first, as GNU reads it.
	dir := t.TempDir()
	view := permuteTestView{cwd: dir}
	if _, _, err := runPermuted(t, view, "l1\r\nl2\r\nl3\nl4\nl5", "split", "-n", "l/3", "-"); err != nil {
		t.Fatal(err)
	}
	if got := splitOutputs(t, dir); got["xaa"] != "l1\r\nl2\r\n" || got["xab"] != "l3\n" || got["xac"] != "l4\nl5" {
		t.Errorf("split -n l/3 of a pipe wrote %q", got)
	}
}

func TestSplit_refusesAsGNUDoes(t *testing.T) {
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"-n", "0", "input"}, "invalid number of chunks: '0'"},
		{[]string{"-n", "x", "input"}, "invalid number of chunks: 'x'"},
		{[]string{"-n", "K/3", "input"}, "invalid number of chunks: 'K/3'"},
		{[]string{"-n", "3x", "input"}, "invalid number of chunks: '3x'"},
		{[]string{"-n", "l/", "input"}, "invalid number of chunks: ''"},
		{[]string{"-n", "2/x", "input"}, "invalid number of chunks: 'x'"},
		{[]string{"-n", "0/0", "input"}, "invalid number of chunks: '0'"},
		{[]string{"-n", "4/3", "input"}, "invalid chunk number: '4'"},
		{[]string{"-n", "-3", "input"}, "invalid number of chunks: '-3'"},
		{[]string{"-n", "3", "-l", "2", "input"}, "cannot split in more than one way"},
		{[]string{"-n", "3", "-b", "4", "input"}, "cannot split in more than one way"},
		{[]string{"-a", "1", "-n", "30", "many"}, "the suffix length needs to be at least 2"},
		{[]string{"--numeric-suffixes=100", "-l", "2", "input"}, "numerical suffix start value is too large for the suffix length"},
		{[]string{"--numeric-suffixes=x", "-l", "2", "input"}, "'x': invalid start value for numerical suffix"},
		{[]string{"--hex-suffixes=g", "-l", "2", "input"}, "'g': invalid start value for hexadecimal suffix"},
		{[]string{"--additional-suffix=a/b", "-l", "2", "input"}, "invalid suffix 'a/b', contains directory separator"},
		{[]string{"--num", "2", "input"}, "ambiguous option -- num"},
		{[]string{"-d", "-a", "1", "-l", "1", "many"}, "output file suffixes exhausted"},
		{[]string{"--numeric-suffixes=98", "-n", "3", "input"}, "output file suffixes exhausted"},
	} {
		dir := splitFixture(t)
		view := permuteTestView{cwd: dir}
		if _, _, err := runPermuted(t, view, "", append([]string{"split"}, test.args...)...); err == nil || err.Error() != test.want {
			t.Errorf("split %q: %v, want %q", test.args, err, test.want)
		}
	}
}

func splitFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	numbers := func(to int) string {
		var text strings.Builder
		for n := 1; n <= to; n++ {
			fmt.Fprintf(&text, "%d\n", n)
		}
		return text.String()
	}
	for name, body := range map[string]string{
		"input": "l1\r\nl2\r\nl3\nl4\nl5", "long": "aaaaaaaaaaaa\nb\n", "many": numbers(27), "lots": numbers(101), "empty": "",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// splitOutputs is every file in dir but the fixture's, by name.
func splitOutputs(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, entry := range entries {
		switch name := entry.Name(); name {
		case "input", "long", "many", "lots", "empty":
		default:
			body, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			files[name] = string(body)
		}
	}
	return files
}

func sortedNames(files map[string]string) []string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
