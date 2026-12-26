package applets

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"

	"github.com/xiongnemo/nemosh/internal/version"
)

// crond runs the jobs of a crontab, as busybox's does: once a minute those whose time has come, each by the
// shell, `sh -c`, or by what SHELL= names, in the home directory. A job still running is not started again,
// @reboot's run when crond starts, a crontab changed is read again, and a clock that jumps by more than an
// hour runs nothing for the time between.
//
// It runs the crontab of who runs it, $XDG_CONFIG_HOME/nemosh/crontabs/USER, or in -c's DIR, there being no
// root here to run each user's, and stays in the foreground: `nohup crond &` leaves it running. What a job
// prints goes where crond's own words go, stderr or -L's FILE, there being no mail; MAILTO is a variable like
// another. Two for one crontab would run each job twice, so the second is refused.
type crondApplet struct{}

func newCrondApplet() Applet { return crondApplet{} }

func (crondApplet) Name() string { return "crond" }

func (crondApplet) Run(ctx context.Context, args []string, _ io.Reader, _, stderr io.Writer) error {
	options, operands, err := parseAppletOptions(ctx, args, "fbS", "ldLc")
	switch {
	case err != nil:
		return err
	case len(operands) > 0:
		return fmt.Errorf("%s: crond takes no operand", operands[0])
	case options.has('b'):
		return errors.New("-b: crond stays in the foreground; `nohup crond &` leaves it running")
	case options.has('S'):
		return errors.New("-S: Windows has no syslog; -L FILE keeps the log")
	}
	level := 8
	for _, letter := range []byte("ld") {
		if options.has(letter) {
			if level, err = strconv.Atoi(options.value(letter)); err != nil || level < 0 {
				return fmt.Errorf("invalid number '%s'", options.value(letter))
			}
		}
	}
	view := ProcessViewFromContext(ctx)
	directory, err := crontabDirectory(view, options.value('c'))
	if err != nil {
		return err
	}
	held, err := holdCrontab(directory)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(held)
	log := lockedWriter{mutex: new(sync.Mutex), writer: stderr}
	if name := options.value('L'); name != "" {
		native, err := resolveHostPath(view, name)
		if err != nil {
			return err
		}
		file, err := os.OpenFile(native, os.O_WRONLY|os.O_CREATE|os.O_APPEND, createMode(view, 0o666))
		if err != nil {
			return cannotOpen(name, err)
		}
		defer file.Close()
		log.writer = file
	}
	daemon := &cronDaemon{file: filepath.Join(directory, accountName()), log: log, level: level, running: map[string]bool{}, now: time.Now, wait: waitUntil, zone: zoneOf(view)}
	daemon.run = func(ctx context.Context, job cronJob) error { return runCronJob(ctx, job, log) }
	return daemon.serve(ctx)
}

// cronDaemon is a crond: now, wait and run are the clock's and the shell's, which a test makes its own.
type cronDaemon struct {
	file  string
	log   io.Writer
	level int
	zone  *time.Location
	now   func() time.Time
	wait  func(ctx context.Context, until time.Time) error
	run   func(ctx context.Context, job cronJob) error

	jobs    []cronJob
	read    os.FileInfo
	mu      sync.Mutex
	running map[string]bool
	ended   sync.WaitGroup
}

// say writes a line of the log, at busybox's levels: 8 is what it says unasked, and less is said for -l less.
func (d *cronDaemon) say(level int, format string, values ...any) {
	if level >= d.level {
		fmt.Fprintf(d.log, "crond: "+format+"\n", values...)
	}
}

func (d *cronDaemon) serve(ctx context.Context) error {
	defer d.ended.Wait()
	d.say(8, "nemosh %s started, log level %d, for %s", version.Current(), d.level, filepath.ToSlash(d.file))
	d.load()
	for _, job := range d.jobs {
		if job.atStart {
			d.start(ctx, job)
		}
	}
	for last := d.now().Truncate(time.Minute); ; {
		if err := d.wait(ctx, last.Add(time.Minute)); err != nil {
			return err
		}
		now := d.now().Truncate(time.Minute)
		if gap := now.Sub(last); gap > time.Hour || gap < -time.Hour {
			d.say(8, "the clock moved by %d minutes, and no job runs for them", int(gap/time.Minute))
			last = now
			continue
		}
		d.load()
		for _, job := range d.jobs {
			for minute := last.Add(time.Minute); !minute.After(now); minute = minute.Add(time.Minute) {
				if job.runsAt(inZone(minute, d.zone)) {
					d.start(ctx, job)
					break
				}
			}
		}
		if now.After(last) {
			last = now
		}
	}
}

// load reads the crontab when it is not the one read last.
func (d *cronDaemon) load() {
	info, err := os.Stat(d.file)
	if err != nil {
		if d.read != nil || d.jobs != nil {
			d.say(8, "the crontab is gone")
		}
		d.jobs, d.read = nil, nil
		return
	}
	if d.read != nil && d.read.ModTime().Equal(info.ModTime()) && d.read.Size() == info.Size() {
		return
	}
	text, err := os.ReadFile(d.file)
	if err != nil {
		d.say(9, "%v", cannotOpen(d.file, err))
		return
	}
	jobs, faults := parseCrontab(string(text))
	for _, fault := range faults {
		d.say(9, "%v", fault)
	}
	d.jobs, d.read = jobs, info
	d.say(7, "%d jobs read", len(jobs))
}

// start runs a job beside the others, unless it is running yet.
func (d *cronDaemon) start(ctx context.Context, job cronJob) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.running[job.command] {
		d.say(8, "still running: %s", job.command)
		return
	}
	d.running[job.command] = true
	d.say(8, "cmd %s", job.command)
	d.ended.Go(func() {
		err := d.run(ctx, job)
		d.mu.Lock()
		delete(d.running, job.command)
		d.mu.Unlock()
		if status, ok := StatusCode(err); ok {
			d.say(8, "status %d: %s", status, job.command)
		} else if err != nil && ctx.Err() == nil {
			d.say(8, "%v: %s", err, job.command)
		}
	})
}

// waitUntil sleeps to a time by the wall's clock, asked again a few times a minute: a timer stops while the
// machine sleeps, and knows nothing of a clock set.
func waitUntil(ctx context.Context, until time.Time) error {
	for {
		left := time.Until(until.Round(0))
		if left <= 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(min(left, 10*time.Second)):
		}
		if time.Now().Before(until.Add(-2 * time.Hour)) {
			return nil
		}
	}
}

// runCronJob runs a job's command by the shell, its output the log's.
func runCronJob(ctx context.Context, job cronJob, log io.Writer) error {
	parent := ProcessViewFromContext(ctx)
	view := deriveProcessView(parent, envInvocation{assignments: job.environment})
	ctx = WithProcessView(ctx, view)
	if home := cronHome(view); home != "" {
		ctx = WithLaunchDirectory(ctx, filepath.FromSlash(home))
	}
	// /bin/bash is where a crontab from Linux says its shell is, and bash is what is meant.
	shell := cmp.Or(job.shell, "sh")
	if rest, ok := strings.CutPrefix(strings.TrimPrefix(shell, "/usr"), "/bin/"); ok {
		shell = rest
	}
	program, ok := programFor(ctx, shell)
	if !ok {
		return commandNotFound(shell)
	}
	return program.Run(ctx, []string{"-c", job.command}, strings.NewReader(""), log, log)
}
