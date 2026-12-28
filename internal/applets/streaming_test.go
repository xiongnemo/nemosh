package applets

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

// Whether an applet answers **before its input ends**.
//
// Every other test in this package feeds a whole input through a strings.Reader, which has
// already ended by the time the applet reads it -- so none of them can tell a filter that
// streams from one that waits, and none of them noticed that an interactive `bc` printed
// nothing at all. These hold the input open on purpose.
//
// Two faults were found this way and both are fixed here:
//
//   - **The byte-order mark was looked for by waiting for three bytes.** Typing `1` and
//     Enter is two, so `bc`, `dc` and `ed` read the line and were never given it. Every
//     applet that interprets text went through that reader.
//   - **awk and tr held their output** until the input ended. busybox's awk and tr both
//     stream, and `tail -f log | awk '...'` is the reason it matters.
//
// What is deliberately *not* asserted is the opposite: `uniq`, `sort`, `wc`, the checksums
// and the dump tools all wait for the end, and so do busybox's. Some of them must
// -- a digest has no partial answer -- and the rest match the reference. Pinning that down
// would turn a later improvement into a failing test.

// answersBeforeInputEnds feeds one line with the input still open and reports what came back.
func answersBeforeInputEnds(t *testing.T, name string, args []string, feed, want string) {
	t.Helper()
	applet, found := DefaultRegistry.Lookup(name)
	if !found {
		t.Fatalf("%s is not registered", name)
	}
	reader, writer := io.Pipe()
	out := &lockedBuffer{}
	done := make(chan error, 1)
	go func() {
		done <- applet.Run(context.Background(), args, reader, out, io.Discard)
	}()
	defer func() {
		writer.Close()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Errorf("%s did not finish after its input was closed", name)
		}
	}()
	fmt.Fprint(writer, feed)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(out.String(), want) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("%s %v: nothing containing %q arrived while its input was still open; got %q",
		name, args, want, out.String())
}

// TestFiltersAnswerBeforeTheInputEnds covers the applets that should produce a line when a
// line arrives, which is what makes `tail -f log | ...` work.
func TestFiltersAnswerBeforeTheInputEnds(t *testing.T) {
	t.Parallel()
	for _, testcase := range []struct {
		name string
		args []string
		feed string
		want string
	}{
		{name: "cat", feed: "hello there\n", want: "hello there\n"},
		{name: "grep", args: []string{"hello"}, feed: "hello there\n", want: "hello there\n"},
		{name: "awk", args: []string{"{print $1}"}, feed: "hello there\n", want: "hello\n"},
		{name: "tr", args: []string{"a-z", "A-Z"}, feed: "hello there\n", want: "HELLO THERE\n"},
		{name: "nl", feed: "hello\n", want: "hello"},
		{name: "cut", args: []string{"-c1"}, feed: "hello\n", want: "h\n"},
		{name: "head", args: []string{"-n5"}, feed: "hello\n", want: "hello\n"},
		// sed reads a line ahead, to know which is `$`, so the first is out once the second
		// is in.
		{name: "sed", args: []string{"s/o/0/"}, feed: "one\ntwo\n", want: "0ne\n"},
		{name: "rev", feed: "abc\n", want: "cba\n"},
		{name: "tee", feed: "hello\n", want: "hello\n"},
		{name: "fold", args: []string{"-w2"}, feed: "abcd\n", want: "ab\n"},
		{name: "expand", feed: "hello\n", want: "hello\n"},
		{name: "grep", args: []string{"-on", "h.l"}, feed: "hello\n", want: "1:hel\n"},
		{name: "strings", feed: "hello\n", want: "hello\n"},
		{name: "ts", args: []string{"%Y"}, feed: "hello\n", want: "hello\n"},
	} {
		t.Run(strings.Join(append([]string{testcase.name}, testcase.args...), " "), func(t *testing.T) {
			t.Parallel()
			answersBeforeInputEnds(t, testcase.name, testcase.args, testcase.feed, testcase.want)
		})
	}
}

// TestShortFirstLineIsNotSwallowed is the byte-order-mark fault on its own.
//
// Two bytes is what typing a single character and pressing Enter really sends, and the mark
// detection used to wait for a third. Every case here is under three bytes on purpose.
func TestShortFirstLineIsNotSwallowed(t *testing.T) {
	t.Parallel()
	for _, testcase := range []struct {
		name string
		args []string
		feed string
		want string
	}{
		{name: "bc", feed: "1\n", want: "1\n"},
		{name: "dc", feed: "5p\n", want: "5\n"},
		{name: "ed", args: []string{"-s"}, feed: "=\n", want: "0\n"},
		{name: "cat", feed: "a\n", want: "a\n"},
		{name: "awk", args: []string{"{print}"}, feed: "a\n", want: "a\n"},
		{name: "grep", args: []string{"a"}, feed: "a\n", want: "a\n"},
	} {
		t.Run(testcase.name, func(t *testing.T) {
			t.Parallel()
			answersBeforeInputEnds(t, testcase.name, testcase.args, testcase.feed, testcase.want)
		})
	}
}

// TestAwkBuffersToAFile is the other half of awk's flushing rule: a regular file is not
// watched, so it is not flushed per record.
//
// Asserted through the decision itself rather than by timing a write, because a test that
// measured syscalls would be measuring the operating system.
func TestAwkBuffersToAFile(t *testing.T) {
	t.Parallel()
	// A pipe, a terminal, and anything the shell has wrapped all count as watched.
	if writerIsRegularFile(&lockedBuffer{}) {
		t.Fatal("a wrapped writer was taken for a regular file, so nothing would ever flush per record")
	}
	file, err := os.CreateTemp(t.TempDir(), "awk-out-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close() })
	if !writerIsRegularFile(file) {
		t.Fatal("a file on disk was taken for something watched, so every record would be flushed")
	}
}

// writeCounter counts the writes made to it, which is how many system calls a pipe would be
// asked for.
type writeCounter struct {
	writes int
	bytes  strings.Builder
}

func (w *writeCounter) Write(p []byte) (int, error) {
	w.writes++
	return w.bytes.Write(p)
}

// TestFiltersWriteInChunks is the other half of the rule those answers keep: sed, cut, head
// and tr flush when their input runs dry, so an input that is all there is written a chunk at
// a time, not a line at a time. Each wrote a line per write, two thousand here.
func TestFiltersWriteInChunks(t *testing.T) {
	t.Parallel()
	input := strings.Repeat("abc\n", 2000)
	for _, testcase := range []struct {
		name string
		args []string
	}{
		{name: "sed", args: []string{"s/a/A/"}},
		{name: "cut", args: []string{"-c1-2"}},
		{name: "head", args: []string{"-n1500"}},
		{name: "tr", args: []string{"a", "A"}},
		{name: "tac"}, {name: "rev"}, {name: "nl"}, {name: "expand"}, {name: "unexpand"},
		{name: "fold", args: []string{"-w", "2"}}, {name: "ts", args: []string{"%Y"}},
		{name: "grep", args: []string{"b"}}, {name: "grep", args: []string{"-on", "b"}}, {name: "strings", args: []string{"-n", "1"}},
	} {
		applet, _ := DefaultRegistry.Lookup(testcase.name)
		out := &writeCounter{}
		if err := applet.Run(context.Background(), testcase.args, strings.NewReader(input), out, io.Discard); err != nil {
			t.Fatalf("%s %v: %v", testcase.name, testcase.args, err)
		}
		if out.writes > 10 || out.bytes.Len() < 4000 {
			t.Errorf("%s %v: %d bytes in %d writes; want them in a few", testcase.name, testcase.args, out.bytes.Len(), out.writes)
		}
	}
}
