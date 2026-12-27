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

// What a program printed to a file is there for the command it runs next and for its own getline,
// though it is held a buffer at a time, and is there too when the program ends in an error.
func TestAwk_aFilePrintedToIsWrittenBeforeItIsLookedAt(t *testing.T) {
	path := filepath.ToSlash(filepath.Join(t.TempDir(), "out"))
	for _, test := range []struct{ program, want string }{
		{`BEGIN { print "one" > f; system("cat " f); print "two" > f; system("cat " f) }`, "one\none\ntwo\n"},
		{`BEGIN { print "one" > f; getline line < f; print "read " line }`, "read one\n"},
		{`BEGIN { print "one" > f; "cat " f | getline line; print "read " line }`, "read one\n"},
		{`BEGIN { print "one" > f; close(f); print "two" >> f; fflush(f); while ((getline line < f) > 0) print line }`, "one\ntwo\n"},
	} {
		stdout, stderr, status := runApplet(t, "awk", []string{"-v", "f=" + path, test.program}, "")
		if stdout != test.want || status != 0 {
			t.Errorf("%s: %q, %q, status %d, want %q", test.program, stdout, stderr, status, test.want)
		}
	}
	if _, _, status := runApplet(t, "awk", []string{"-v", "f=" + path, `BEGIN { print "kept" > f; print 1/0 }`}, ""); status != 2 {
		t.Errorf("a division by zero is status %d", status)
	}
	if held, err := os.ReadFile(path); err != nil || string(held) != "kept\n" {
		t.Errorf("%q, %v after an error", held, err)
	}
	if err := os.Remove(path); err != nil {
		t.Errorf("it was left open: %v", err)
	}
}

// What was printed goes out before awk waits for more to read, and before anything is said on
// standard error, so `tail -f log | awk ... | ...` hands a line on when it comes.
func TestAwk_whatIsPrintedGoesOutBeforeAWait(t *testing.T) {
	input, feed := io.Pipe()
	drain, output := io.Pipe()
	awk, _ := DefaultRegistry.Lookup("awk")
	done := make(chan error, 1)
	go func() {
		err := awk.Run(context.Background(), []string{`{ print "got " $1 }`}, input, output, io.Discard)
		output.Close()
		done <- err
	}()
	for _, word := range []string{"one", "two"} {
		if _, err := io.WriteString(feed, word+" more\n"); err != nil {
			t.Fatal(err)
		}
		line := make([]byte, len("got one\n"))
		if _, err := io.ReadFull(drain, line); err != nil || string(line) != "got "+word+"\n" {
			t.Fatalf("%q, %v", line, err)
		}
	}
	feed.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	var both bytes.Buffer
	if err := awk.Run(context.Background(), []string{`BEGIN { print "a"; print "b", "c" > "/dev/stderr"; print "d" }`}, strings.NewReader(""), &both, &both); err != nil {
		t.Fatal(err)
	}
	if both.String() != "a\nb c\nd\n" {
		t.Errorf("%q", both.String())
	}
}

// Every argument of a print is evaluated before OFS and ORS are read, and before any is written.
func TestAwk_printEvaluatesItsArgumentsFirst(t *testing.T) {
	for _, test := range []struct{ program, want string }{
		{`function f() { print "in f"; return "f" } BEGIN { print "a", f(), "b" }`, "in f\na f b\n"},
		{`BEGIN { print "a", OFS = "-", "b" }`, "a---b\n"},
		{`BEGIN { print "a", (ORS = "!"), "b" }`, "a ! b!"},
		{`BEGIN { CONVFMT = "%.2g"; x = 3.14159; y = x ""; print y, x, 17, -0, 1e300 * 0 }`, "3.1 3.14159 17 0 0\n"},
		{`BEGIN { print 1,2,3,4,5,6,7,8,9,10,11,12 }`, "1 2 3 4 5 6 7 8 9 10 11 12\n"},
	} {
		if stdout, stderr, _ := runApplet(t, "awk", []string{test.program}, ""); stdout != test.want {
			t.Errorf("%s: %q, %q, want %q", test.program, stdout, stderr, test.want)
		}
	}
}

// The room fields are split into is used again for each record, and what was taken from one is not
// changed by the next.
func TestAwk_aFieldOutlivesItsRecord(t *testing.T) {
	stdout, _, _ := runApplet(t, "awk", []string{`{ a[NR] = $2; last = $NF; n = split($0, parts) } END { print a[1], a[2], a[3], last, n, parts[1] }`}, "a b c\nd e\n  f\tg  h i \n")
	if stdout != "b e g i 4 f\n" {
		t.Errorf("%q", stdout)
	}
	stdout, _, _ = runApplet(t, "awk", []string{"-F,", `{ print NF ":" $1 "|" $3 }`}, "a,,b\n,\n\nx\n,,\n")
	if stdout != "3:a|b\n2:|\n0:|\n1:x|\n3:|\n" {
		t.Errorf("%q", stdout)
	}
}
