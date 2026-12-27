package applets

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// When a line runs: each case is a line's five times, or @ word, and the minutes it does and does not run at.
func TestCronJob_runsAtItsTimes(t *testing.T) {
	// 2026-12-27 is a Sunday.
	for _, test := range []struct{ times, runs, rests string }{
		{"* * * * *", "2026-12-27 00:00,2026-02-28 23:59", ""},
		{"30 4 * * *", "2026-12-27 04:30", "2026-12-27 04:31,2026-12-27 16:30"},
		{"*/15 * * * *", "2026-12-27 01:00,2026-12-27 01:45", "2026-12-27 01:50"},
		{"5-20/5 * * * *", "2026-12-27 01:05,2026-12-27 01:20", "2026-12-27 01:00,2026-12-27 01:25"},
		{"0 22-2 * * *", "2026-12-27 22:00,2026-12-27 00:00,2026-12-27 02:00", "2026-12-27 03:00,2026-12-27 21:00"},
		{"0 0 * * 0", "2026-12-27 00:00", "2026-12-28 00:00"},
		{"0 0 * * 7", "2026-12-27 00:00", "2026-12-28 00:00"},
		{"0 0 * * 5-7", "2026-12-25 00:00,2026-12-26 00:00,2026-12-27 00:00", "2026-12-28 00:00,2026-12-24 00:00"},
		{"0 0 * * 0-7", "2026-12-27 00:00,2026-12-30 00:00", ""},
		{"0 0 * * sat-mon", "2026-12-26 00:00,2026-12-27 00:00,2026-12-28 00:00", "2026-12-29 00:00"},
		{"0 0 * JAN,dec Sun", "2026-12-27 00:00,2026-01-04 00:00", "2026-11-29 00:00"},
		{"0 0 1 * *", "2026-12-01 00:00", "2026-12-06 00:00"},
		{"0 0 1 * sun", "2026-12-01 00:00,2026-12-27 00:00", "2026-12-02 00:00"},
		{"0 0 31 * *", "2026-12-31 00:00", "2026-12-30 00:00"},
		{"@hourly", "2026-12-27 05:00", "2026-12-27 05:01"},
		{"@daily", "2026-12-27 00:00", "2026-12-27 01:00"},
		{"@midnight", "2026-12-27 00:00", ""},
		{"@weekly", "2026-12-27 00:00", "2026-12-28 00:00"},
		{"@monthly", "2026-12-01 00:00", "2026-12-02 00:00"},
		{"@yearly", "2026-01-01 00:00", "2026-02-01 00:00"},
		{"@reboot", "", "2026-01-01 00:00"},
	} {
		jobs, faults := parseCrontab(test.times + " \techo hi %x\r\n")
		if len(jobs) != 1 || len(faults) != 0 || jobs[0].command != "echo hi %x" {
			t.Errorf("%s: %+v, %v", test.times, jobs, faults)
			continue
		}
		for list, want := range map[string]bool{test.runs: true, test.rests: false} {
			for _, text := range strings.Split(list, ",") {
				if text == "" {
					continue
				}
				when, err := time.Parse("2006-01-02 15:04", text)
				if err != nil {
					t.Fatal(err)
				}
				if got := jobs[0].runsAt(when); got != want {
					t.Errorf("%s at %s (%s) runs is %v, want %v", test.times, text, when.Weekday(), got, want)
				}
			}
		}
	}
}

func TestParseCrontab_namesTheLinesItCannotRead(t *testing.T) {
	jobs, faults := parseCrontab(strings.Join([]string{
		"# a comment", "", "SHELL=/bin/bash", ` NAME = "a b" `, "61 * * * * no", "* 24 * * * no", "* * 0 * * no", "* * * 13 * no", "* * * * 8 no",
		"* * * mars * no", "*/0 * * * * no", "5/15 * * * * no", "1,, * * * * no", "+1 * * * * no", "* * * *", "* * * * *", "@never no", "@daily",
		"* * * * * yes", "EMPTY=", "* * * * * again",
	}, "\n"))
	if len(jobs) != 2 || jobs[0].command != "yes" || jobs[0].shell != "/bin/bash" || len(jobs[0].environment) != 2 || jobs[0].environment[1] != (envAssignment{name: "NAME", value: "a b"}) || len(jobs[1].environment) != 3 {
		t.Errorf("the jobs are %+v", jobs)
	}
	var said []string
	for _, fault := range faults {
		said = append(said, fault.Error())
	}
	want := []string{
		"line 5: bad minute '61'", "line 6: bad hour '24'", "line 7: bad day of the month '0'", "line 8: bad month '13'", "line 9: bad day of the week '8'",
		"line 10: bad month 'mars'", "line 11: bad minute '*/0'", "line 12: bad minute '5/15'", "line 13: bad minute '1,,'", "line 14: bad minute '+1'",
		"line 15: five times and a command are needed", "line 16: five times and a command are needed", "line 17: @never is no time", "line 18: no command",
	}
	if strings.Join(said, "\n") != strings.Join(want, "\n") {
		t.Errorf("said\n%s\nwant\n%s", strings.Join(said, "\n"), strings.Join(want, "\n"))
	}
}

// A crond on a clock of the test's own: each wait goes to the minute waited for, or where jumps says.
func TestCrond_runsEachMinutesJobs(t *testing.T) {
	file := filepath.Join(t.TempDir(), "nemo")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("@reboot start\n* * * * * each\n2 * * * * second\n30 12 * * * noon\n* * * * * slow\nbad\n")
	clock := time.Date(2026, 12, 27, 12, 0, 30, 0, time.UTC)
	var mu sync.Mutex
	var ran []string
	slowBegan := false
	var log bytes.Buffer
	minute, release := 0, make(chan struct{})
	done := errors.New("the test is over")
	daemon := &cronDaemon{file: file, log: lockedWriter{mutex: &mu, writer: &log}, level: 8, zone: time.UTC, running: map[string]bool{}, now: func() time.Time { return clock }}
	daemon.run = func(_ context.Context, job cronJob) error {
		mu.Lock()
		ran = append(ran, clock.Format("15:04 ")+job.command)
		slowBegan = slowBegan || job.command == "slow"
		mu.Unlock()
		if job.command == "slow" {
			<-release
		}
		if job.command == "second" {
			return ExitStatus(3)
		}
		return nil
	}
	// The clock is moved once every job of the minute has ended, and slow, which does not, has begun:
	// it was moved from under slow on a busy machine, which then ran a minute late.
	settle := func() {
		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
			mu.Lock()
			began := slowBegan
			mu.Unlock()
			daemon.mu.Lock()
			left := len(daemon.running)
			if daemon.running["slow"] && began {
				left--
			}
			daemon.mu.Unlock()
			if left == 0 {
				return
			}
		}
		t.Error("the jobs did not end")
	}
	daemon.wait = func(_ context.Context, until time.Time) error {
		settle()
		mu.Lock()
		defer mu.Unlock()
		minute++
		switch minute {
		case 1, 2:
			clock = until
		case 3:
			// Two minutes late: each minute's jobs are run, once.
			clock = until.Add(time.Minute)
		case 4:
			// The machine slept for hours: noon's job is not run for a time long gone.
			clock = until.Add(5 * time.Hour)
		case 5:
			write("* * * * * other and longer than it was\n")
			clock = until
		default:
			close(release)
			return done
		}
		return nil
	}
	if err := daemon.serve(context.Background()); err != done {
		t.Fatalf("serve ended with %v", err)
	}
	counts := map[string]int{}
	for _, line := range ran {
		counts[line]++
	}
	want := []string{"12:00 start", "12:01 each", "12:01 slow", "12:02 each", "12:02 second", "12:04 each", "17:06 other and longer than it was"}
	if len(ran) != len(want) {
		t.Errorf("ran %q, want %q", ran, want)
	}
	for _, line := range want {
		if counts[line] != 1 {
			t.Errorf("%q ran %d times, want once: %q", line, counts[line], ran)
		}
	}
	for _, said := range []string{"crond: line 6: five times and a command are needed", "crond: cmd each", "crond: still running: slow", "crond: status 3: second", "crond: the clock moved by 301 minutes"} {
		if !strings.Contains(log.String(), said) {
			t.Errorf("the log has no %q:\n%s", said, log.String())
		}
	}
}

type cronView struct {
	cwd string
	env map[string]string
}

func (v cronView) WorkingDirectory() string { return v.cwd }
func (v cronView) Environ() []string {
	var items []string
	for name, value := range v.env {
		items = append(items, name+"="+value)
	}
	return items
}
func (v cronView) LookupEnv(name string) (string, bool) { value, ok := v.env[name]; return value, ok }
func (v cronView) ResolvePath(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(v.cwd, path)
}

// cronEditor is a program that edits a file by adding a line, and cronShell one that answers for sh.
type cronPrograms map[string]func(ctx context.Context, args []string, stdout io.Writer) error

func (p cronPrograms) Program(_ context.Context, name string) (Applet, bool) {
	run, ok := p[name]
	return simpleApplet{name: name, runContext: func(ctx context.Context, args []string, _ io.Reader, stdout, _ io.Writer) error {
		return run(ctx, args, stdout)
	}}, ok
}

func TestCrontab_installsListsEditsAndRemoves(t *testing.T) {
	dir := t.TempDir()
	view := cronView{cwd: dir, env: map[string]string{"XDG_CONFIG_HOME": filepath.Join(dir, "config"), "EDITOR": "add line"}}
	adding := "0 0 * * * added\n"
	programs := cronPrograms{"add": func(_ context.Context, args []string, _ io.Writer) error {
		if len(args) != 2 || args[0] != "line" {
			t.Errorf("the editor was given %q", args)
		}
		text, err := os.ReadFile(args[1])
		if err != nil {
			return err
		}
		return os.WriteFile(args[1], append(text, adding...), 0o600)
	}}
	run := func(stdin string, args ...string) (string, string, error) {
		var stdout, stderr bytes.Buffer
		err := crontabApplet{}.Run(WithProgramRunner(WithProcessView(context.Background(), view), programs), args, strings.NewReader(stdin), &stdout, &stderr)
		return stdout.String(), stderr.String(), err
	}
	expect := func(what, stdin, wantOut, wantErr string, args ...string) {
		t.Helper()
		stdout, stderr, err := run(stdin, args...)
		said := stderr
		if err != nil {
			said += err.Error()
		}
		if stdout != wantOut || (wantErr == "") != (said == "") || !strings.Contains(said, wantErr) {
			t.Errorf("%s: %q, %q, %v; want %q and %q", what, stdout, stderr, err, wantOut, wantErr)
		}
	}
	const idle = "no crond is running"
	expect("-l with none", "", "", "no crontab for", "-l")
	expect("-r with none", "", "", "no crontab for", "-r")
	expect("from stdin", "* * * * * one", "", idle, "-")
	expect("-l", "", "* * * * * one\n", "", "-l")
	expect("a second", "* * * * * two\n", "", idle, "-")
	expect("-l of the second", "", "* * * * * two\n", "", "-l")
	expect("a bad line", "* * * * * three\n61 * * * * no\n", "", "line 2: bad minute '61': not installed", "-")
	expect("-l after it", "", "* * * * * two\n", "", "-l")
	expect("-e", "", "", idle, "-e")
	expect("-l after -e", "", "* * * * * two\n0 0 * * * added\n", "", "-l")
	adding = "nonsense\n"
	expect("-e into a bad one", "", "", "what was edited is in", "-e")
	adding = ""
	expect("-e with no change", "", "", "", "-e")
	expect("-l after both", "", "* * * * * two\n0 0 * * * added\n", "", "-l")
	expect("nothing asked", "", "", "one of FILE, -l, -e and -r")
	expect("two things asked", "", "", "one of FILE, -l, -e and -r", "-l", "-r")
	expect("another's", "", "", "runs the crontab of who runs it", "-u", "somebody-else", "-l")
	expect("a DIR that is not there", "", "", "cannot change directory to 'nowhere': No such file or directory", "-c", "nowhere", "-l")
	expect("a FILE that is not there", "", "", "cannot open 'nofile'", "nofile")

	directory, err := crontabDirectory(view, "")
	if err != nil {
		t.Fatal(err)
	}
	held, err := holdCrontab(directory)
	if err != nil {
		t.Fatal(err)
	}
	expect("with a crond", "* * * * * four\n", "", "", "-")
	if _, err := holdCrontab(directory); err == nil || !strings.Contains(err.Error(), "runs this crontab already") {
		t.Errorf("a second crond was let run: %v", err)
	}
	windows.CloseHandle(held)
	expect("-r", "", "", "", "-r")
	expect("-l after -r", "", "", "no crontab for", "-l")
	left, err := os.ReadDir(directory)
	if err != nil || len(left) != 0 {
		t.Errorf("the directory holds %v, %v", left, err)
	}
}

// A job is run by the shell at home, with the crontab's variables, and what it prints is the log's.
func TestCrond_runsAJobByTheShell(t *testing.T) {
	home := t.TempDir()
	view := cronView{cwd: t.TempDir(), env: map[string]string{"HOME": home}}
	for _, test := range []struct{ shell, program string }{{"", "sh"}, {"/bin/bash", "bash"}, {"/usr/bin/zsh", "zsh"}, {"C:/tools/fish", "C:/tools/fish"}} {
		programs := cronPrograms{test.program: func(ctx context.Context, args []string, stdout io.Writer) error {
			value, _ := ProcessViewFromContext(ctx).LookupEnv("NAME")
			if len(args) != 2 || args[0] != "-c" || args[1] != "echo hi" || value != "a b" || LaunchDirectory(ctx) != filepath.FromSlash(filepath.ToSlash(home)) {
				t.Errorf("the shell was given %q, NAME=%q in %q", args, value, LaunchDirectory(ctx))
			}
			_, err := io.WriteString(stdout, "hi\n")
			return err
		}}
		var log bytes.Buffer
		ctx := WithProgramRunner(WithProcessView(context.Background(), view), programs)
		job := cronJob{command: "echo hi", shell: test.shell, environment: []envAssignment{{name: "NAME", value: "a b"}}}
		if err := runCronJob(ctx, job, &log); err != nil || log.String() != "hi\n" {
			t.Errorf("SHELL=%s: %v, %q", test.shell, err, log.String())
		}
	}
}

// crond's options, against a context that has ended already: it starts, says so, and stops.
func TestCrond_takesItsOptions(t *testing.T) {
	dir := t.TempDir()
	view := cronView{cwd: dir, env: map[string]string{"HOME": dir}}
	run := func(args ...string) (string, error) {
		ctx, cancel := context.WithCancel(WithProcessView(context.Background(), view))
		cancel()
		var stdout, stderr bytes.Buffer
		err := crondApplet{}.Run(ctx, args, strings.NewReader(""), &stdout, &stderr)
		return stderr.String() + stdout.String(), err
	}
	for _, args := range [][]string{{}, {"-f"}, {"-l", "0"}, {"-d", "8"}, {"-c", "."}} {
		if said, err := run(args...); !errors.Is(err, context.Canceled) || !strings.Contains(said, " started, log level ") {
			t.Errorf("crond %q: %q, %v", args, said, err)
		}
	}
	if said, err := run("-L", "log"); !errors.Is(err, context.Canceled) || said != "" {
		t.Errorf("crond -L: %q, %v", said, err)
	}
	if text, err := os.ReadFile(filepath.Join(dir, "log")); err != nil || !strings.Contains(string(text), " started, log level 8") {
		t.Errorf("-L wrote %q, %v", text, err)
	}
	for args, want := range map[string]string{"-b": "stays in the foreground", "-S": "no syslog", "-Z": "unknown option -- Z", "-l x": "invalid number 'x'", "word": "takes no operand", "-c nowhere": "cannot change directory to 'nowhere'"} {
		if _, err := run(strings.Fields(args)...); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("crond %s: %v, want %s", args, err, want)
		}
	}
}
