package applets

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/xiongnemo/nemosh/internal/proc"
)

// `usleep` and `ts` for time, `pidof` and `killall` for processes.
//
// The two process commands are `pgrep` and `pkill` asked a different way, and they reuse
// that code rather than repeating it: what differs is the interface, not the work. `pidof`
// matches a **name**, where `pgrep` matches a regular expression, and that is a real
// difference rather than a cosmetic one -- `pidof sh` must not find `bash`.

// usleep waits for a number of microseconds, which is the resolution `sleep` does not offer
// in the form a script wants to type.
//
// The wait is interruptible: a script killed while sleeping should stop, not finish its
// nap first.
func newUsleepApplet() Applet {
	return simpleApplet{name: "usleep", runContext: func(ctx context.Context, args []string, _ io.Reader, _ io.Writer, _ io.Writer) error {
		_, operands, err := parseAppletOptions(ctx, args, "", "")
		if err != nil {
			return err
		}
		if len(operands) == 0 {
			return missingOperand()
		}
		if len(operands) > 1 {
			return fmt.Errorf("extra operand '%s'", operands[1])
		}
		microseconds, err := strconv.ParseInt(operands[0], 10, 64)
		if err != nil || microseconds < 0 {
			return fmt.Errorf("invalid number '%s'", operands[0])
		}
		timer := time.NewTimer(time.Duration(microseconds) * time.Microsecond)
		defer timer.Stop()
		select {
		case <-timer.C:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}}
}

// ts stamps each line of its input with the time it arrived, which is how a pipeline that
// is too slow gets diagnosed without changing the program that is running in it.
//
// The default format is the one both references use, `Mmm DD HH:MM:SS`. An operand replaces
// it with a strftime format, in which busybox's and moreutils' `%.S` and `%.s` are the seconds with
// their millionths. `-i` reports the gap since the *previous* line and `-s` the
// time since the first, and both of those are elapsed times rather than clock times -- so
// they start at `00:00:00`, a format reading them as the time past 1970 in UTC. A FORMAT with either
// was passed over.
func newTsApplet() Applet {
	return simpleApplet{name: "ts", runContext: func(ctx context.Context, args []string, stdin io.Reader, stdout, _ io.Writer) error {
		options, operands, err := parseAppletOptions(ctx, args, "is", "")
		if err != nil {
			return err
		}
		if len(operands) > 1 {
			return fmt.Errorf("extra operand '%s'", operands[1])
		}
		format := "%b %e %H:%M:%S"
		if options.has('i') || options.has('s') {
			format = "%H:%M:%S"
		}
		if len(operands) == 1 {
			format = operands[0]
		}
		return stampLines(ctx, stdin, stdout, format, options.has('i'), options.has('s'))
	}}
}

// stampLines writes what one read brought together, and before the next read, which may wait: the
// whole point of `ts` is watching something as it happens. It wrote each line by itself.
func stampLines(ctx context.Context, stdin io.Reader, stdout io.Writer, format string, incremental, sinceStart bool) error {
	writer := newFilterOutput(stdout)
	reader := bufio.NewScanner(writer.input(decodeTextInput(stdin)))
	reader.Buffer(make([]byte, 0, 64*1024), maxTextLine)
	defer writer.Flush()
	zone, stamps := zoneOf(ProcessViewFromContext(ctx)), newTsStamps(format)
	start := time.Now()
	previous := start
	for reader.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		now := time.Now()
		when := now.In(zone)
		switch {
		case incremental:
			when = elapsedTime(now.Sub(previous))
		case sinceStart:
			when = elapsedTime(now.Sub(start))
		}
		previous = now
		// A buffer keeps its first error, and answers it to the last write too.
		writer.WriteString(stamps.of(when))
		writer.WriteByte(' ')
		writer.Write(reader.Bytes())
		if err := writer.WriteByte('\n'); err != nil {
			return err
		}
	}
	if err := reader.Err(); err != nil {
		return err
	}
	return writer.Flush()
}

// tsStamps writes times in one format, and keeps the last it wrote: every conversion but the ones
// with a fraction says the same for a whole second, in which a great many lines may come.
type tsStamps struct {
	format         string
	fraction, made bool
	second         int64
	text           string
}

func newTsStamps(format string) *tsStamps {
	return &tsStamps{format: format, fraction: strings.Contains(format, "%.")}
}

func (s *tsStamps) of(when time.Time) string {
	if second := when.Unix(); !s.made || s.fraction || second != s.second {
		s.text, s.second, s.made = strftimeLike(when, s.format), second, true
	}
	return s.text
}

// elapsedTime is a duration as the time it would be that long after 1970 began.
func elapsedTime(elapsed time.Duration) time.Time {
	return time.Unix(0, 0).UTC().Add(max(elapsed, 0))
}

// strftimeLike renders the strftime conversions `ts` is given, through the one strftime
// (strftime.go). An unknown one is left as it was written rather than swallowed, so a format
// with a typo shows the typo.
func strftimeLike(when time.Time, format string) string {
	if strings.Contains(format, "%.") {
		millionths := fmt.Sprintf(".%06d", when.Nanosecond()/1000)
		format = strings.NewReplacer("%%", "%%", "%.S", "%S"+millionths, "%.s", "%s"+millionths, "%.T", "%T"+millionths).Replace(format)
	}
	stamp, _ := strftime(when, format, false)
	return stamp
}

// pidof answers the process ids of everything running under a name.
//
// The name is matched **whole**, with or without an executable suffix, which is what
// separates it from `pgrep`: `pidof sh` must not find `bash`, and a pattern would.
func newPidofApplet() Applet {
	return simpleApplet{name: "pidof", runContext: func(ctx context.Context, args []string, _ io.Reader, stdout, _ io.Writer) error {
		options, names, err := parseAppletOptions(ctx, args, "s", "o")
		if err != nil {
			return err
		}
		if len(names) == 0 {
			return missingOperand()
		}
		found, err := processesNamed(names, pidofOmissions(options.all('o')))
		if err != nil {
			return err
		}
		if len(found) == 0 {
			// Nothing matched is a status rather than a message: `pidof x || start x`
			// is the idiom, and a diagnostic would be noise in it.
			return ExitStatus(1)
		}
		if options.has('s') {
			found = found[:1]
		}
		text := make([]string, 0, len(found))
		for _, pid := range found {
			text = append(text, strconv.Itoa(pid))
		}
		_, err = fmt.Fprintln(stdout, strings.Join(text, " "))
		return err
	}}
}

// pidofOmissions is the pids -o leaves out: each -o's, a list in one too, and %PPID for pidof's
// parent, as busybox's has it. The parent is the shell that ran pidof, as there, and the shell
// runs pidof in its own process. What is no pid matches none, as busybox compares it as text.
func pidofOmissions(values []string) map[int]bool {
	omit := map[int]bool{}
	for _, value := range values {
		for _, text := range strings.Split(value, ",") {
			if text = strings.TrimSpace(text); text == "%PPID" {
				omit[os.Getpid()] = true
			} else if pid, err := strconv.Atoi(text); err == nil {
				omit[pid] = true
			}
		}
	}
	return omit
}

// processesNamed lists the ids running under any of the given names, lowest first.
//
// Sorted because a process list arrives in whatever order the operating system walked it,
// and `pidof -s` promising "the single one" has to mean the same process twice running.
func processesNamed(names []string, omit map[int]bool) ([]int, error) {
	all, err := proc.List()
	if err != nil {
		return nil, err
	}
	wanted := map[string]bool{}
	for _, name := range names {
		wanted[strings.ToLower(trimExecutableSuffix(name))] = true
	}
	var found []int
	for _, process := range all {
		if omit[process.PID] {
			continue
		}
		if wanted[strings.ToLower(trimExecutableSuffix(process.Name))] {
			found = append(found, process.PID)
		}
	}
	sort.Ints(found)
	return found, nil
}

// killall signals every process running under a name.
//
// Like `pidof`, the name is matched whole rather than as a pattern -- `killall sh` must not
// take `bash` with it, and that is the difference between a tidy-up and an accident.
func newKillallApplet() Applet {
	return simpleApplet{name: "killall", run: func(args []string, _ io.Reader, stdout, stderr io.Writer) error {
		signal, rest, err := splitLeadingSignal(args)
		if err != nil {
			return err
		}
		options, names, err := parseAppletOptionsInOrder(rest, "lq", "")
		if err != nil {
			return err
		}
		if options.has('l') {
			_, err := fmt.Fprintln(stdout, strings.Join(knownSignalNames(), " "))
			return err
		}
		if len(names) == 0 {
			return missingOperand()
		}
		return killallNamed(names, signal, options.has('q'), stderr)
	}}
}

func killallNamed(names []string, signal int, quiet bool, stderr io.Writer) error {
	failed := false
	for _, name := range names {
		found, err := processesNamed([]string{name}, nil)
		if err != nil {
			return err
		}
		if len(found) == 0 {
			if !quiet {
				fmt.Fprintf(stderr, "killall: %s: no process killed\n", name)
			}
			failed = true
			continue
		}
		for _, pid := range found {
			if err := proc.Terminate(pid, signal); err != nil {
				if !quiet {
					fmt.Fprintf(stderr, "killall: %v\n", err)
				}
				failed = true
			}
		}
	}
	if failed {
		return ExitStatus(1)
	}
	return nil
}
