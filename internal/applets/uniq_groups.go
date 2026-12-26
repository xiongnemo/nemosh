package applets

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
)

// uniqGroups is GNU's -D, --all-repeated[=METHOD] and --group[=METHOD]: every line rather than each
// run's first, -D's of the runs that repeat and --group's of them all, with an empty line where
// METHOD puts one.
type uniqGroups struct {
	on bool
	// every is --group, and not -D: runs of one line too.
	every bool
	// before, between and after are where an empty line goes: before the first run, between two and
	// after the last.
	before, between, after bool
}

const uniqGroupOption = "\x01"

func parseUniqGroups(options appletOptions) (uniqGroups, error) {
	letter := options.last("D" + uniqGroupOption)
	if letter == 0 {
		return uniqGroups{}, nil
	}
	method := options.value(letter)
	groups := uniqGroups{on: true, every: letter == uniqGroupOption[0]}
	if groups.every {
		if options.last("cduD") != 0 {
			return uniqGroups{}, errors.New("--group is mutually exclusive with -c/-d/-D/-u")
		}
		if method == "" {
			method = "separate"
		}
	} else if options.has('c') {
		return uniqGroups{}, errors.New("printing all duplicated lines and repeat counts is meaningless")
	}
	switch {
	case method == "" || method == "none" && !groups.every:
	case strings.HasPrefix("separate", method):
		groups.between = true
	case strings.HasPrefix("prepend", method):
		groups.before, groups.between = true, true
	case strings.HasPrefix("append", method) && groups.every:
		groups.between, groups.after = true, true
	case strings.HasPrefix("both", method) && groups.every:
		groups.before, groups.between, groups.after = true, true, true
	default:
		return uniqGroups{}, fmt.Errorf("invalid argument '%s'", method)
	}
	return groups, nil
}

// streamGroups is stream for a run's every line.
func (input uniqInput) streamGroups(in io.Reader, out io.Writer) (readErr, writeErr error) {
	writer := bufio.NewWriter(out)
	end := lineEnd(input.zero)
	first, size, written := "", 0, 0
	line := func(text string) {
		writer.WriteString(text)
		writer.WriteString(end)
	}
	begin := func() {
		if written == 0 && input.groups.before || written > 0 && input.groups.between {
			writer.WriteString(end)
		}
		written++
		line(first)
	}
	readErr = eachUniqLine(in, input.zero, func(text string) error {
		if size > 0 && input.same(first, text) {
			if size++; size == 2 && !input.groups.every {
				begin()
			}
			line(text)
			return nil
		}
		if first, size = text, 1; input.groups.every {
			begin()
		}
		return nil
	}, func() error {
		writeErr = writer.Flush()
		return writeErr
	})
	if writeErr != nil {
		return nil, writeErr
	}
	if readErr == nil && written > 0 && input.groups.after {
		writer.WriteString(end)
	}
	return readErr, writer.Flush()
}
