package applets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

const maxSleepDuration = time.Duration(1<<63 - 1)

var errInvalidSleepDuration = errors.New("invalid sleep duration")

func newSleepApplet() Applet {
	return sleepApplet{}
}

type sleepApplet struct{}

func (sleepApplet) Name() string {
	return "sleep"
}

func (sleepApplet) Run(ctx context.Context, args []string, _ io.Reader, _ io.Writer, stderr io.Writer) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	operands := args
	if len(operands) > 0 && operands[0] == "--" {
		operands = operands[1:]
	}
	if len(operands) == 0 {
		return writeSleepDiagnostic(stderr, "sleep: missing operand")
	}
	if len(operands[0]) >= 3 && strings.EqualFold(operands[0][:3], "inf") {
		// `sleep infinity`: busybox's sleeps until it is stopped when the first operand begins
		// with inf in any case, whatever follows (coreutils/sleep.c), so `sleep infx` does too.
		<-ctx.Done()
		return ctx.Err()
	}

	total := time.Duration(0)
	for _, operand := range operands {
		// busybox's words, single quotes and all: `sleep: invalid number '1x'`. This said
		// `invalid duration "1x"`.
		duration, err := parseSleepDuration(operand)
		if err != nil || duration > maxSleepDuration-total {
			return writeSleepDiagnostic(stderr, fmt.Sprintf("sleep: invalid number '%s'", operand))
		}
		total += duration
	}

	timer := time.NewTimer(total)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// ParseDuration reads a duration as sleep does, `N[.N][smhd]`, for callers outside this package:
// the shell's timeout reads its SECS the way busybox's reads them, with the sleep applet's rules.
func ParseDuration(input string) (time.Duration, error) { return parseSleepDuration(input) }

func parseSleepDuration(input string) (time.Duration, error) {
	if input == "" {
		return 0, errInvalidSleepDuration
	}

	unit := time.Second
	number := input
	switch input[len(input)-1] {
	case 's':
		number = input[:len(input)-1]
	case 'm':
		unit = time.Minute
		number = input[:len(input)-1]
	case 'h':
		unit = time.Hour
		number = input[:len(input)-1]
	case 'd':
		unit = 24 * time.Hour
		number = input[:len(input)-1]
	}

	sawDigit := false
	sawDot := false
	for _, char := range number {
		switch {
		case char >= '0' && char <= '9':
			sawDigit = true
		case char == '.' && !sawDot:
			sawDot = true
		default:
			return 0, errInvalidSleepDuration
		}
	}
	if !sawDigit {
		return 0, errInvalidSleepDuration
	}

	value, err := strconv.ParseFloat(number, 64)
	if err != nil || value >= float64(maxSleepDuration)/float64(unit) {
		return 0, errInvalidSleepDuration
	}
	duration := time.Duration(value * float64(unit))
	if duration < 0 {
		return 0, errInvalidSleepDuration
	}
	return duration, nil
}

func writeSleepDiagnostic(stderr io.Writer, message string) error {
	if _, err := fmt.Fprintln(stderr, message); err != nil {
		return err
	}
	return ErrExitFalse
}
