package applets

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// niceRunner is a ProgramRunner that has one program, which says the class it was to be started in.
type niceRunner struct{}

func (niceRunner) Program(_ context.Context, name string) (Applet, bool) {
	self, _ := os.Executable()
	return simpleApplet{name: name, runContext: func(ctx context.Context, args []string, _ io.Reader, stdout, _ io.Writer) error {
		_, err := fmt.Fprintf(stdout, "%#x %q", Priority(ctx), args)
		return err
	}}, name == "prog" || name == self
}

// nice starts a command in the class of its adjustment, an applet as a program of its own, and its
// spellings and statuses are coreutils'.
func TestNice_startsACommandInAClass(t *testing.T) {
	// The runner starts its programs below normal, and a program's class is what nice adds to.
	self := windows.CurrentProcess()
	class, err := windows.GetPriorityClass(self)
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetPriorityClass(self, windows.NORMAL_PRIORITY_CLASS); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = windows.SetPriorityClass(self, class) })
	below, idle, above := windows.BELOW_NORMAL_PRIORITY_CLASS, windows.IDLE_PRIORITY_CLASS, windows.ABOVE_NORMAL_PRIORITY_CLASS
	for _, test := range []struct {
		args   []string
		want   string
		status int
	}{
		{args: []string{"prog", "-x"}, want: fmt.Sprintf(`%#x ["-x"]`, below)},
		{args: []string{"-n", "5", "prog"}, want: fmt.Sprintf(`%#x []`, below)},
		{args: []string{"-n15", "prog"}, want: fmt.Sprintf(`%#x []`, idle)},
		{args: []string{"-15", "prog"}, want: fmt.Sprintf(`%#x []`, idle)},
		{args: []string{"--5", "prog"}, want: fmt.Sprintf(`%#x []`, above)},
		{args: []string{"--adjustment=19", "--", "prog", "a b"}, want: fmt.Sprintf(`%#x ["a b"]`, idle)},
		{args: []string{"-n", "5", "echo", "hi"}, want: fmt.Sprintf(`%#x ["echo" "hi"]`, below)},
		{args: nil, want: "0\n"},
		{args: []string{"-n", "5"}, status: 125},
		{args: []string{"-n", "x", "prog"}, status: 125},
		{args: []string{"-Z", "prog"}, status: 125},
		{args: []string{"nosuchcommand"}, status: 127},
	} {
		var stdout bytes.Buffer
		ctx := WithProgramRunner(WithProcessView(context.Background(), hostProcessView{cwd: t.TempDir()}), niceRunner{})
		err := newNiceApplet().Run(ctx, test.args, strings.NewReader(""), &stdout, io.Discard)
		status, _ := StatusCode(err)
		if stdout.String() != test.want || status != test.status {
			t.Errorf("nice %q: %q, %v; want %q, %d", test.args, stdout.String(), err, test.want, test.status)
		}
	}
}

func TestRenice_refusesWhatItCannotDo(t *testing.T) {
	for _, test := range []struct{ args, says string }{
		{"", "not enough arguments"}, {"5", "not enough arguments"}, {"x 1", "invalid priority 'x'"},
		{"-n 5 -u nemo", "-u is not supported"}, {"-n 5 abc", "bad process ID value: abc"},
		{"-n 5 -p 2147483632", "No such process"},
	} {
		var stderr bytes.Buffer
		err := newReniceApplet().Run(t.Context(), strings.Fields(test.args), strings.NewReader(""), io.Discard, &stderr)
		if err == nil || !strings.Contains(stderr.String()+err.Error(), test.says) {
			t.Errorf("renice %s: %q, %v; want %q", test.args, stderr.String(), err, test.says)
		}
	}
}
