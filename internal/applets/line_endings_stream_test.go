package applets

import (
	"bytes"
	"io"
	"math/rand"
	"strings"
	"testing"
	"testing/iotest"
)

// The two directions answer what replacing text does, for text cut anywhere into reads.
func TestLineEndings_areReplacedWhereverAReadEnds(t *testing.T) {
	random := rand.New(rand.NewSource(5))
	for range 3000 {
		var text strings.Builder
		for range random.Intn(12) {
			text.WriteString([]string{"\r", "\n", "\r\n", "a", "bc"}[random.Intn(5)])
		}
		unix := strings.ReplaceAll(text.String(), "\r\n", "\n")
		dos := strings.ReplaceAll(unix, "\n", "\r\n")
		for _, test := range []struct {
			direction lineEndingDirection
			want      string
		}{{toUnixEndings, unix}, {toDOSEndings, dos}} {
			if got := string(test.direction([]byte(text.String()))); got != test.want {
				t.Fatalf("%q became %q, want %q", text.String(), got, test.want)
			}
			for _, reader := range []io.Reader{strings.NewReader(text.String()), iotest.OneByteReader(strings.NewReader(text.String())), iotest.DataErrReader(strings.NewReader(text.String()))} {
				var out bytes.Buffer
				if err := filterLineEndings(reader, &out, test.direction); err != nil || out.String() != test.want {
					t.Fatalf("%q came out %q, %v, want %q", text.String(), out.String(), err, test.want)
				}
			}
		}
	}
}

// A line is handed on when it comes, and not when the input ends.
func TestLineEndings_aLineIsNotWaitedOn(t *testing.T) {
	input, feed := io.Pipe()
	drain, output := io.Pipe()
	go func() { output.CloseWithError(filterLineEndings(input, output, toUnixEndings)) }()
	if _, err := io.WriteString(feed, "one\r\n"); err != nil {
		t.Fatal(err)
	}
	line := make([]byte, 4)
	if _, err := io.ReadFull(drain, line); err != nil || string(line) != "one\n" {
		t.Fatalf("%q, %v", line, err)
	}
	feed.Close()
}
