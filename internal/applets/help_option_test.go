package applets_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/xiongnemo/nemosh/internal/applets"
	"github.com/xiongnemo/nemosh/internal/version"
)

func runAppletHelp(t *testing.T, name string, args ...string) (string, error) {
	t.Helper()
	applet, ok := applets.DefaultRegistry.Lookup(name)
	if !ok {
		t.Fatalf("%s is not registered", name)
	}
	var stdout, stderr cappedBuffer
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := applet.Run(ctx, args, strings.NewReader(""), &stdout, &stderr)
	if stderr.Len() > 0 {
		t.Logf("%s stderr: %s", name, stderr.String())
	}
	return stdout.String(), err
}

// cappedBuffer refuses to hold more than an answer: `yes --help`, not answered, writes for ever, and
// a buffer that took it all took the machine's memory.
type cappedBuffer struct{ bytes.Buffer }

func (b *cappedBuffer) Write(data []byte) (int, error) {
	if b.Len()+len(data) > 1<<20 {
		return 0, errors.New("the output is no answer")
	}
	return b.Buffer.Write(data)
}

// Every applet answers --help. Before this each of them rejected it in its own
// words -- `ls: unsupported ls option: --help`, `du: invalid option -- '-'` -- which
// is the first thing anyone types.
func TestHelpOption_isAnsweredByEveryApplet(t *testing.T) {
	dataApplets := map[string]bool{"echo": true, "test": true, "[": true, "true": true, "false": true}
	for _, name := range applets.DefaultRegistry.Names() {
		if dataApplets[name] {
			continue
		}
		t.Run(name, func(t *testing.T) {
			// When
			stdout, err := runAppletHelp(t, name, "--help")

			// Then
			if err != nil {
				t.Fatalf("%s --help failed: %v", name, err)
			}
			if !strings.HasPrefix(stdout, "Usage: "+name) {
				t.Fatalf("%s --help printed %q, want a synopsis beginning `Usage: %s`",
					name, firstLine(stdout), name)
			}
			// A synopsis with no sentence under it is a worse answer than none: it
			// says how to type the command without saying what it is for.
			if len(strings.Split(strings.TrimSpace(stdout), "\n")) < 3 {
				t.Fatalf("%s --help is only %q, with no summary", name, stdout)
			}
		})
	}
}

// The exclusions, measured against busybox-w32: for these an argument is data, so
// `--help` has to reach the applet.
func TestHelpOption_isDataForTheAppletsThatTakeArgumentsAsData(t *testing.T) {
	t.Run("echo prints it", func(t *testing.T) {
		// When
		stdout, err := runAppletHelp(t, "echo", "--help")

		// Then
		if err != nil {
			t.Fatalf("echo --help failed: %v", err)
		}
		if stdout != "--help\n" {
			t.Fatalf("echo --help printed %q, want it treated as data", stdout)
		}
	})
	t.Run("test evaluates it", func(t *testing.T) {
		// When -- a non-empty string is true, so this must succeed and print nothing.
		stdout, err := runAppletHelp(t, "test", "--help")

		// Then
		if err != nil {
			t.Fatalf("test --help = %v, want success: the string --help is non-empty", err)
		}
		if stdout != "" {
			t.Fatalf("test --help printed %q, want nothing", stdout)
		}
	})
	t.Run("true ignores it", func(t *testing.T) {
		// When
		stdout, err := runAppletHelp(t, "true", "--help")

		// Then
		if err != nil || stdout != "" {
			t.Fatalf("true --help = (%q, %v), want nothing and success", stdout, err)
		}
	})
}

// printf and expr answer `--help` only as their one argument, as busybox's appletlib does
// (`argc == 2`): after printf's format it is an argument to print. `printf "%q" --help`
// printed the usage.
func TestHelpOption_isDataAfterPrintfsFormat(t *testing.T) {
	if stdout, err := runAppletHelp(t, "printf", "%s|", "--help"); err != nil || stdout != "--help|" {
		t.Fatalf("printf %%s --help = (%q, %v), want --help printed", stdout, err)
	}
	if stdout, _ := runAppletHelp(t, "printf", "--help"); !strings.HasPrefix(stdout, "Usage:") {
		t.Fatalf("printf --help alone printed %q, want usage", stdout)
	}
}

// `--` ends the options, so what follows is an operand even when it is spelled like
// a request for help. `grep -- --help file` is a search for that string.
func TestHelpOption_isAnOperandAfterADoubleDash(t *testing.T) {
	// When
	stdout, _ := runAppletHelp(t, "grep", "--", "--help")

	// Then
	if strings.HasPrefix(stdout, "Usage:") {
		t.Fatalf("grep -- --help printed usage; after -- it is the pattern to search for")
	}
}

// A mistyped option belongs to the applet's own parser, which can name it. Swallowing
// it here would answer a question nobody asked.
func TestHelpOption_doesNotMatchAPrefix(t *testing.T) {
	// When
	stdout, err := runAppletHelp(t, "ls", "--help-me")

	// Then
	if strings.HasPrefix(stdout, "Usage:") {
		t.Fatalf("ls --help-me printed usage, want its own diagnostic")
	}
	if err == nil {
		t.Fatal("ls --help-me should fail: it is not an option")
	}
}

// The usage text has to answer the question it exists for -- which options this
// build takes -- and that is what the capability matrix knows.
func TestHelpOption_namesTheOptionsTheAppletActuallyTakes(t *testing.T) {
	// When
	stdout, err := runAppletHelp(t, "grep", "--help")

	// Then
	if err != nil {
		t.Fatalf("grep --help: %v", err)
	}
	for _, want := range []string{"-i", "-v", "-r", "-m COUNT", "--color", "match without regard to case"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("grep --help does not mention %q:\n%s", want, stdout)
		}
	}
	// And it must not claim one it does not take: grep here has no -Z, GNU's --null.
	if strings.Contains(stdout, "-Z") {
		t.Fatalf("grep --help mentions -Z, which this build does not take:\n%s", stdout)
	}
}

// Usage goes to stdout and succeeds, so `ls --help | head` works. Only a *rejected*
// option is an error.
func TestHelpOption_goesToStdoutAndSucceeds(t *testing.T) {
	// Given
	applet, _ := applets.DefaultRegistry.Lookup("wc")
	var stdout, stderr bytes.Buffer

	// When
	err := applet.Run(context.Background(), []string{"--help"}, strings.NewReader(""), &stdout, &stderr)

	// Then
	if err != nil {
		t.Fatalf("wc --help = %v, want success", err)
	}
	if stderr.Len() != 0 {
		t.Fatalf("wc --help wrote %q to stderr; usage is an answer, not a complaint", stderr.String())
	}
	if stdout.Len() == 0 {
		t.Fatal("wc --help wrote nothing to stdout")
	}
}

// A --help that belongs to the program an applet runs, to its data or to the option before it is not a
// request to the applet: `env git --help` and `xargs git --help` printed env's usage and xargs's, and
// `grep -e --help` grep's.
func TestHelpOption_leavesAnothersAlone(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
	}{
		{"env", []string{"echo", "--help"}},
		{"env", []string{"-u", "NOBODY", "A=b", "echo", "--help"}},

		{"awk", []string{"BEGIN{print ARGV[1]}", "--help"}},
		{"find", []string{".", "-maxdepth", "0", "-exec", "echo", "--help", ";"}},
		{"env", []string{"echo", "--version"}},
		{"awk", []string{"BEGIN{print ARGV[1]}", "--version"}},
	} {
		word := "--help"
		for _, arg := range test.args {
			if arg == "--version" {
				word = arg
			}
		}
		if stdout, _ := runAppletHelp(t, test.name, test.args...); stdout != word+"\n" {
			t.Errorf("%s %q printed %q, want %s", test.name, test.args, stdout, word)
		}
	}
	// These have no shell here to run their program for them, which is what they say.
	for _, name := range []string{"nice", "nohup"} {
		if stdout, _ := runAppletHelp(t, name, "no-such-program", "--help"); strings.HasPrefix(stdout, "Usage:") {
			t.Errorf("%s no-such-program --help printed its own usage", name)
		}
	}
	stdin := strings.NewReader("")
	for _, args := range [][]string{{"-e", "--help"}, {"-ie", "--help"}, {"--regexp", "--help"}, {"-e", "one", "-e", "--help"}} {
		stdin.Reset("--help\ntwo\n")
		applet, _ := applets.DefaultRegistry.Lookup("grep")
		var stdout, stderr bytes.Buffer
		if err := applet.Run(context.Background(), args, stdin, &stdout, &stderr); err != nil || stdout.String() != "--help\n" {
			t.Errorf("grep %q printed %q, %v; want the line it looks for", args, stdout.String(), err)
		}
	}
	if stdout, err := runAppletHelp(t, "head", "-n", "--help"); err == nil || strings.HasPrefix(stdout, "Usage:") {
		t.Errorf("head -n --help printed %q, %v; want its count refused", stdout, err)
	}
	// After an operand it is still an option's place, for the applets that read options there.
	if stdout, err := runAppletHelp(t, "cat", "x", "--help"); err != nil || !strings.HasPrefix(stdout, "Usage: cat") {
		t.Errorf("cat x --help printed %q, %v; want the usage", stdout, err)
	}
}

// NAME --version is one line with the applet's name and nemosh's version, and status 0, which is how a
// script asks whether a program is GNU's: `ls --version >/dev/null 2>&1 && alias ls='ls --color=auto'`.
// Every applet but sed, which has busybox's own answer, said it was an unknown option.
func TestVersionOption_isAnsweredByEveryApplet(t *testing.T) {
	want := " (nemosh) " + version.Current().String() + "\n"
	for _, name := range applets.DefaultRegistry.Names() {
		switch name {
		case "echo", "test", "[", "true", "false", "sed":
			continue
		}
		if stdout, err := runAppletHelp(t, name, "--version"); err != nil || stdout != name+want {
			t.Errorf("%s --version printed %q, %v; want %q", name, stdout, err, name+want)
		}
	}
	if stdout, err := runAppletHelp(t, "sed", "--version"); err != nil || !strings.HasPrefix(stdout, "This is not GNU sed") {
		t.Errorf("sed --version printed %q, %v; want busybox's", stdout, err)
	}
	if stdout, _ := runAppletHelp(t, "echo", "--version"); stdout != "--version\n" {
		t.Errorf("echo --version printed %q", stdout)
	}
	if stdout, _ := runAppletHelp(t, "printf", "%s|", "--version"); stdout != "--version|" {
		t.Errorf("printf %%s --version printed %q", stdout)
	}
}
func firstLine(text string) string {
	if index := strings.IndexByte(text, '\n'); index >= 0 {
		return text[:index]
	}
	return text
}
