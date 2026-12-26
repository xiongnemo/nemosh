package applets_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/xiongnemo/nemosh/internal/applets"
)

// sedExit is sed's exit status.
func sedExit(err error) int {
	if err == nil {
		return 0
	}
	if status, ok := applets.StatusCode(err); ok {
		return status
	}
	return 1
}

// Each answer is GNU sed 4.9's, measured on Debian, and busybox-w32's too where it has the thing at
// all. It has comments, a custom delimiter, the empty pattern, a script in several -e and a text
// over several lines, every one of which was an error here or, `s/a/b/ p`, a wrong answer.
func TestSed_readsAScriptAsTheReferencesDo(t *testing.T) {
	const ten = "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"
	const words = "foo bar\nFoo baz\nqux\n"
	const three = "a1\nb2\nc3\n"
	for _, test := range []struct {
		args        []string
		input, want string
		status      int
	}{
		// Comments, and a first line of #n, which is -n.
		{args: []string{"# one\ns/a/b/ # two\n  # three\ns/b/c/"}, input: three, want: "c1\nc2\nc3\n"},
		{args: []string{"1d # drop it"}, input: three, want: "b2\nc3\n"},
		{args: []string{"#n\np"}, input: three, want: three},
		{args: []string{"-e", "#n", "-e", "p"}, input: three, want: three},
		{args: []string{"#no\np"}, input: "a\n", want: "a\n"},
		{args: []string{"# n\np"}, input: "a\n", want: "a\na\n"},
		// Several -e are lines of one script.
		{args: []string{"-e", "/a/{", "-e", "p", "-e", "}"}, input: three, want: "a1\na1\nb2\nc3\n"},
		{args: []string{"-e", `a\`, "-e", "  txt"}, input: "x\n", want: "x\n  txt\n"},
		{args: []string{"a\\\none\\\ntwo\np"}, input: "x\n", want: "x\nx\none\ntwo\n"},
		// A pattern's own delimiter, its case, and the empty one, which is the last used.
		{args: []string{"-n", `\|foo|p`}, input: words, want: "foo bar\n"},
		{args: []string{"-n", `\,foo,,\,baz,p`}, input: words, want: "foo bar\nFoo baz\n"},
		{args: []string{"-n", "/foo/Ip"}, input: words, want: "foo bar\nFoo baz\n"},
		{args: []string{"/foo/s//X/"}, input: words, want: "X bar\nFoo baz\nqux\n"},
		{args: []string{"s/o/0/;s//1/"}, input: words, want: "f01 bar\nF01 baz\nqux\n"},
		{args: []string{"-n", "/3/,/5/{//!p}"}, input: ten, want: "4\n"},
		{args: []string{"s//X/"}, input: words, status: 1},
		// Blanks around an address's comma and its !, and among an s's flags.
		{args: []string{"/a/ , /b/ d"}, input: three, want: "c3\n"},
		{args: []string{"1 ! d"}, input: three, want: "a1\n"},
		{args: []string{"1!!d"}, input: three, status: 1},
		{args: []string{"s/a/b/ p"}, input: three, want: "b1\nb1\nb2\nc3\n"},
		{args: []string{"s/a/b/x"}, input: three, status: 1},
		// first~step, and a range to the next multiple.
		{args: []string{"-n", "1~3p"}, input: ten, want: "1\n4\n7\n10\n"},
		{args: []string{"0~3d"}, input: ten, want: "1\n2\n4\n5\n7\n8\n10\n"},
		{args: []string{"-n", "5~0p"}, input: ten, want: "5\n"},
		{args: []string{"-n", "0~0p"}, input: ten, status: 1},
		{args: []string{"-n", "2,~4p"}, input: ten, want: "2\n3\n4\n"},
		{args: []string{"-n", "4,~4p"}, input: ten, want: "4\n5\n6\n7\n8\n"},
		{args: []string{"-n", "2,4~3p"}, input: ten, want: "2\n3\n4\n"},
		{args: []string{"-n", "3~4,+1p"}, input: ten, want: "3\n4\n7\n8\n"},
		// q's status, Q, z, F and l's length.
		{args: []string{"2q5"}, input: three, want: "a1\nb2\n", status: 5},
		{args: []string{"-n", "2{p;q 7}"}, input: three, want: "b2\n", status: 7},
		{args: []string{"2Q"}, input: three, want: "a1\n"},
		{args: []string{"2Q7"}, input: three, want: "a1\n", status: 7},
		{args: []string{"z;s/^$/empty/"}, input: "x\n", want: "empty\n"},
		{args: []string{"F"}, input: "x\n", want: "-\nx\n"},
		{args: []string{"-n", "l 5"}, input: "abcdefghij\n", want: "abcd\\\nefgh\\\nij$\n"},
		{args: []string{"-n", "l 0"}, input: ten, want: "1$\n2$\n3$\n4$\n5$\n6$\n7$\n8$\n9$\n10$\n"},
		{args: []string{"-n", "-l", "6", "l"}, input: "foo bar\n", want: "foo b\\\nar$\n"},
		// Case, and characters by number.
		{args: []string{`s/\w\+/\u&/g`}, input: words, want: "Foo Bar\nFoo Baz\nQux\n"},
		{args: []string{`s/\(.*\) \(.*\)/\U\1\E \2/`}, input: words, want: "FOO bar\nFOO baz\nqux\n"},
		{args: []string{`s/.*/\L\u&/`}, input: words, want: "Foo bar\nFoo baz\nQux\n"},
		{args: []string{`s/.*/\U\l&/`}, input: words, want: "fOO BAR\nfOO BAZ\nqUX\n"},
		{args: []string{`s/\(f\)\(oo\)/\u\1\U\2x\Ey/`}, input: "foo bar\n", want: "FOOXy bar\n"},
		{args: []string{`s/\x1b\[[0-9;]*m//g`}, input: "\x1b[31mred\x1b[0m\n", want: "red\n"},
		{args: []string{`s/\x2e/X/`}, input: "a.b\n", want: "aXb\n"},
		{args: []string{`s/a/\x41\d066\o103\x26/`}, input: "a\n", want: "ABC&\n"},
		{args: []string{`s/[\x09]/T/`}, input: "a\tb\n", want: "aTb\n"},
		{args: []string{"N;s/^2/X/M"}, input: "1\n2\n", want: "1\nX\n"},
		// $a\ with no text ends the last line, and gives a file that ends it nothing.
		{args: []string{`$a\`}, input: "a\nb", want: "a\nb\n"},
		{args: []string{`$a\`}, input: "a\nb\n", want: "a\nb\n"},
		{args: []string{"--posix", "-u", "p"}, input: "a\n", want: "a\na\n"},
		{args: []string{"--sandbox", "w x"}, input: "a\n", status: 1},
		{args: []string{"--version"}, want: "This is not GNU sed version 4.0\n"},
	} {
		stdout, stderr, err := runSed(t, test.input, test.args...)
		if stdout != test.want || sedExit(err) != test.status {
			t.Errorf("sed %q: %q, %q, %v; want %q, %d", test.args, stdout, stderr, err, test.want, test.status)
		}
	}
}

// -s takes each file by itself, R reads a file a line at a time, W writes the first line of the
// pattern space, and -i stops at a q with the files after it as they were.
func TestSed_filesOneAtATime(t *testing.T) {
	files := map[string]string{"a": "a1\na2\na3", "b": "b1\nb2\n"}
	for _, test := range []struct {
		args   []string
		want   string
		status int
		after  map[string]string
	}{
		{args: []string{"-s", "-n", "$p", "a", "b"}, want: "a3\nb2\n"},
		{args: []string{"-s", "-n", "$=", "a", "b"}, want: "3\n2\n"},
		{args: []string{"-s", "1F", "a", "b"}, want: "a\na1\na2\na3\nb\nb1\nb2\n"},
		{args: []string{"R b", "a"}, want: "a1\nb1\na2\nb2\na3"},
		{args: []string{"R nosuch", "b"}, want: "b1\nb2\n"},
		{args: []string{"-n", "N;W w", "b"}, after: map[string]string{"w": "b1\n"}},
		{args: []string{"-i", "1q3", "a", "b"}, status: 3, after: map[string]string{"a": "a1\n", "b": files["b"]}},
		{args: []string{"-iold-*", "s/b/c/", "b"}, after: map[string]string{"b": "c1\nc2\n", "old-b": files["b"]}},
	} {
		dir := writeSmallFixture(t, files)
		stdout, stderr, err := runSmall(t, dir, "", "sed", test.args...)
		if stdout != test.want || sedExit(err) != test.status {
			t.Errorf("sed %q: %q, %q, %v; want %q, %d", test.args, stdout, stderr, err, test.want, test.status)
		}
		for name, want := range test.after {
			if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(data) != want {
				t.Errorf("after sed %q, %s holds %q, %v; want %q", test.args, name, data, err, want)
			}
		}
	}
}

// A line is written once it is done with, not once the next has come: sed read a line ahead of every
// one, to know whether it was the last, so `tail -f log | sed s/a/b/` was always a line behind. It
// reads ahead only when the script asks about `$`.
func TestSed_isNotALineBehind(t *testing.T) {
	sed, _ := applets.DefaultRegistry.Lookup("sed")
	input, feed := io.Pipe()
	out := &lockedBuffer{}
	done := make(chan error, 1)
	go func() { done <- sed.Run(context.Background(), []string{"s/a/b/"}, input, out, io.Discard) }()
	if _, err := io.WriteString(feed, "abc\n"); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); out.String() == "" && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	got := out.String()
	feed.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got != "bbc\n" {
		t.Errorf("with one line in and the input open, sed had written %q", got)
	}
}

// -u reads no further than it has to, so what is left of the input is there for the next command:
// `(sed -u 1q; sort)` sorts a table under its heading.
func TestSed_unbufferedLeavesTheRest(t *testing.T) {
	sed, _ := applets.DefaultRegistry.Lookup("sed")
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	_, _ = writer.WriteString("name\nb\na\n")
	writer.Close()
	out := &lockedBuffer{}
	if err := sed.Run(context.Background(), []string{"-u", "1q"}, reader, out, io.Discard); err != nil {
		t.Fatal(err)
	}
	rest, err := io.ReadAll(reader)
	if out.String() != "name\n" || string(rest) != "b\na\n" || err != nil {
		t.Errorf("it wrote %q and left %q, %v", out.String(), rest, err)
	}
}
