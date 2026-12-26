package applets

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// A crontab, as busybox's crond reads one and Debian's cron: five fields and a command, or @daily and its
// like and a command, or NAME=VALUE for the jobs after it, or a comment. A `%` is a `%`, busybox's, where
// Debian's makes a newline of it; `\%`, which is written for that, comes to the same in the shell.

// cronJob is one line's job: the minutes, hours, days, months and days of the week it runs at, a bit each.
type cronJob struct {
	minutes, hours, days, months, weekdays uint64
	atStart                                bool
	command, shell                         string
	environment                            []envAssignment
}

// cronField is what a field may hold: from low, count of them, and names for them in order.
type cronField struct {
	what       string
	low, count int
	names      string
}

// readCronField is a field: numbers, names, ranges and *, each with a /STEP after it, and commas between. A
// range may go round, 22-2, as busybox's may; 7 is Sunday too.
func readCronField(text string, field cronField) (uint64, bool) {
	number := func(word string) (int, bool) {
		if at := strings.Index(field.names, strings.ToLower(word)); len(word) == 3 && at >= 0 && at%3 == 0 {
			return at/3 + field.low, true
		}
		value, err := strconv.Atoi(word)
		if err == nil && field.what == "day of the week" && value == 7 {
			value = 0
		}
		return value, err == nil && value >= field.low && value < field.low+field.count && allDigits(word)
	}
	var bits uint64
	for _, item := range strings.Split(text, ",") {
		span, stepText, stepped := strings.Cut(item, "/")
		step := 1
		if stepped {
			var err error
			if step, err = strconv.Atoi(stepText); err != nil || step < 1 || !allDigits(stepText) {
				return 0, false
			}
		}
		first, last := field.low, field.low+field.count-1
		if span != "*" {
			from, to, ranged := strings.Cut(span, "-")
			var ok bool
			if first, ok = number(from); !ok || stepped && !ranged {
				return 0, false
			}
			if last = first; ranged {
				if last, ok = number(to); !ok {
					return 0, false
				}
				// 5-7 of the week ends on Sunday, at its far end.
				if to == "7" {
					last = 7
				}
			}
		}
		length := (last - first + field.count) % field.count
		if last-first >= field.count-1 {
			length = field.count - 1
		}
		for index := 0; index <= length; index += step {
			bits |= 1 << ((first-field.low+index)%field.count + field.low)
		}
	}
	return bits, true
}

// parseCrontab reads a crontab's jobs. A line it cannot read is named and passed over, so one bad line does
// not stop the others, as crond goes on; crontab installs none with a bad line.
func parseCrontab(text string) ([]cronJob, []error) {
	var jobs []cronJob
	var faults []error
	var environment []envAssignment
	shell := ""
	for index, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		if name, value, ok := cronAssignment(line); ok {
			if name == "SHELL" {
				shell = value
			}
			environment = append(environment[:len(environment):len(environment)], envAssignment{name: name, value: value})
			continue
		}
		job, err := parseCronJob(line)
		if err != nil {
			faults = append(faults, fmt.Errorf("line %d: %w", index+1, err))
			continue
		}
		job.shell, job.environment = shell, environment
		jobs = append(jobs, job)
	}
	return jobs, faults
}

// cronAssignment reads NAME=VALUE, blanks about the = and quotes about the VALUE taken off.
func cronAssignment(line string) (string, string, bool) {
	name, value, ok := strings.Cut(line, "=")
	if name = strings.TrimSpace(name); !ok || !isEnvironmentName(name) {
		return "", "", false
	}
	value = strings.TrimSpace(value)
	if last := len(value) - 1; last > 0 && (value[0] == '"' || value[0] == '\'') && value[last] == value[0] {
		value = value[1:last]
	}
	return name, value, true
}

func isEnvironmentName(name string) bool {
	for index := 0; index < len(name); index++ {
		if char := name[index]; char != '_' && !isASCIILetter(char) && (index == 0 || !isDecimalDigit(char)) {
			return false
		}
	}
	return name != ""
}

func parseCronJob(line string) (cronJob, error) {
	if line[0] == '@' {
		word, command, _ := strings.Cut(line, " ")
		if tab, rest, ok := strings.Cut(line, "\t"); ok && len(tab) < len(word) {
			word, command = tab, rest
		}
		schedule := ""
		switch word {
		case "@reboot":
		case "@yearly", "@annually":
			schedule = "0 0 1 1 *"
		case "@monthly":
			schedule = "0 0 1 * *"
		case "@weekly":
			schedule = "0 0 * * 0"
		case "@daily", "@midnight":
			schedule = "0 0 * * *"
		case "@hourly":
			schedule = "0 * * * *"
		default:
			return cronJob{}, fmt.Errorf("%s is no time", word)
		}
		if command = strings.TrimSpace(command); command == "" {
			return cronJob{}, fmt.Errorf("no command")
		}
		if schedule == "" {
			return cronJob{atStart: true, command: command}, nil
		}
		line = schedule + " " + command
	}
	var job cronJob
	for index, into := range []*uint64{&job.minutes, &job.hours, &job.days, &job.months, &job.weekdays} {
		field := [...]cronField{
			{"minute", 0, 60, ""}, {"hour", 0, 24, ""}, {"day of the month", 1, 31, ""},
			{"month", 1, 12, "janfebmaraprmayjunjulaugsepoctnovdec"}, {"day of the week", 0, 7, "sunmontuewedthufrisat"},
		}[index]
		end := strings.IndexAny(line, " \t")
		if end < 0 {
			return cronJob{}, fmt.Errorf("five times and a command are needed")
		}
		var ok bool
		if *into, ok = readCronField(line[:end], field); !ok {
			return cronJob{}, fmt.Errorf("bad %s '%s'", field.what, line[:end])
		}
		line = strings.TrimLeft(line[end:], " \t")
	}
	if job.command = line; line == "" {
		return cronJob{}, fmt.Errorf("no command")
	}
	return job, nil
}

// runsAt is whether the job runs in the minute when is in. With both the day of the month and the day of the
// week given, either is enough, as in every cron; one that takes every day is not given.
func (j cronJob) runsAt(when time.Time) bool {
	has := func(bits uint64, value int) bool { return bits>>value&1 != 0 }
	if j.atStart || !has(j.minutes, when.Minute()) || !has(j.hours, when.Hour()) || !has(j.months, int(when.Month())) {
		return false
	}
	day, weekday := has(j.days, when.Day()), has(j.weekdays, int(when.Weekday()))
	if j.days == 1<<32-2 || j.weekdays == 1<<7-1 {
		return day && weekday
	}
	return day || weekday
}
