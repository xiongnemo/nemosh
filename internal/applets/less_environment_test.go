package applets

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// $LESS is read as options before the command line's, as GNU's less reads it: git runs its
// pager with LESS=FRX, and a person puts LESS=R in their rc file so that `jq -C . | less` and
// `mdcat -C x | less` keep their colour without typing -R each time.
func TestLessFromEnvironment(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		value string
		want  lessOptions
	}{
		{"", lessOptions{}},
		// git's. X keeps the last screen on exit, as GNU's does.
		{"FRX", lessOptions{quitIfOne: true, raw: true, keepScreen: true}},
		// A letter this less has no use for is passed over: a variable written for another
		// less must not stop this one starting.
		{"-Q -w R", lessOptions{raw: true}},
		{"-R -N", lessOptions{raw: true, numbers: true}},
		{"-NSIE", lessOptions{numbers: true, chop: true, ignoreCase: true, quitAtEOF: true}},
		// An option that takes a value takes the rest of its word, so the R in this prompt
		// string and the 4 after x are not options.
		{"-x4 -P?fRead%f", lessOptions{}},
		{"-x4R", lessOptions{}},
		// GNU's long options and its -+ resets are passed over, as is a +CMD.
		{"--mouse --RAW-CONTROL-CHARS -+N +G", lessOptions{}},
		{"  R  ", lessOptions{raw: true}},
	} {
		if got := lessFromEnvironment(lessOptions{}, test.value); got != test.want {
			t.Errorf("LESS=%q gave %+v, want %+v", test.value, got, test.want)
		}
	}
	// The command line's options are kept: the variable adds to them.
	if got := lessFromEnvironment(lessOptions{numbers: true}, "R"); got != (lessOptions{numbers: true, raw: true}) {
		t.Errorf("LESS=R over -N gave %+v", got)
	}
}

// It is a person's taste in paging, and read only to page: with nowhere to page to less is cat,
// so `less file | head` is the same in a script whoever runs it, as it is with GNU's less.
func TestLessEnvironmentLeavesTheCatPathAlone(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "f.txt")
	if err := os.WriteFile(path, []byte("alpha\nbeta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	view := newStaticProcessView(ProcessViewFromContext(context.Background()), []string{"LESS=N"})
	var stdout, stderr strings.Builder
	err := newLessApplet().Run(WithProcessView(context.Background(), view), []string{path}, strings.NewReader(""), &stdout, &stderr)
	if err != nil || stdout.String() != "alpha\nbeta\n" || stderr.String() != "" {
		t.Fatalf("got %q, stderr %q, err %v", stdout.String(), stderr.String(), err)
	}
}
