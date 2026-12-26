package applets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

// touch is busybox's (coreutils/touch.c): `touch [-cham] [-d DATE] [-t DATE] [-r FILE] FILE...`
// sets each FILE's access and modification times, to now or to what -r's FILE has or to DATE,
// which -d and -t both read as parse_datestr reads it (datestr.go). -a sets only the access
// time and -m only the modification time; -c creates nothing that is not there; -h sets a
// symbolic link's own times rather than its target's. -f is accepted and ignored, and the long
// forms stand for their letters. A FILE that cannot be touched is named and the rest are, with
// status 1.
//
// touch took -c alone, so `touch -d 2020-01-01 stamp`, `touch -r ref copy` and `touch -t
// 202001010000 f` were refused as invalid options.
type touchApplet struct{}

func newTouchApplet() Applet { return touchApplet{} }

func (touchApplet) Name() string { return "touch" }

// touchTime is GNU's --time=WORD, -a or -m by a name.
const touchTime = "\x01"

// touchTimeNamed gives options the letter --time's WORD is.
func touchTimeNamed(options appletOptions) error {
	if !options.has(touchTime[0]) {
		return nil
	}
	switch options.value(touchTime[0]) {
	case "access", "atime", "use":
		options.given['a'] = true
	case "modify", "mtime":
		options.given['m'] = true
	default:
		return fmt.Errorf("invalid argument '%s' for '--time'", options.value(touchTime[0]))
	}
	return nil
}

func (touchApplet) Run(ctx context.Context, args []string, _ io.Reader, _ io.Writer, stderr io.Writer) error {
	options, operands, err := parseAppletLongOptions(ctx, args, longNames("touch")+" time="+touchTime, "chamf", "rdt"+touchTime)
	if err != nil {
		return err
	}
	if err := touchTimeNamed(options); err != nil {
		return err
	}
	if options.has('r') && options.has('t') {
		return errors.New("-r and -t cannot both be given")
	}
	if len(operands) == 0 {
		return missingOperand()
	}
	view := ProcessViewFromContext(ctx)
	now := nowIn(ctx)
	stamp := touchStamp{access: now, modified: now}
	if options.has('r') {
		native, err := resolveHostPath(view, options.value('r'))
		if err != nil {
			return err
		}
		info, err := os.Stat(native)
		if err != nil {
			return cannotStat(options.value('r'), err)
		}
		stamp = touchStamp{access: accessTime(native, info), modified: info.ModTime(), explicit: true}
	}
	if date := touchDate(options); date != "" {
		// -d reads GNU's relative items too, `touch -d '2 days ago'`; -t is a stamp, as GNU's is.
		// Against midnight, so a DATE with no seconds has none, where it had this moment's, as
		// busybox's still does.
		midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		when, err := parseDateString(date, midnight)
		if err != nil && options.last("dt") == 'd' {
			when, err = parseDateInput(date, midnight, now)
		}
		if err != nil {
			return err
		}
		stamp = touchStamp{access: when, modified: when, explicit: true}
	}
	// -a alone leaves the modification time as it is, -m alone the access time: a zero time is
	// what os.Chtimes leaves alone.
	if options.has('a') && !options.has('m') {
		stamp.modified = time.Time{}
	} else if options.has('m') && !options.has('a') {
		stamp.access = time.Time{}
	}
	touched := true
	for _, path := range operands {
		// A path the shell's view refuses, a disabled /cygdrive, is returned as it is.
		native, err := resolveHostPath(view, path)
		if err != nil {
			return err
		}
		if err := stamp.apply(native, createMode(view, 0o666), options.has('c'), options.has('h')); err != nil {
			fmt.Fprintf(stderr, "touch: %v\n", operandFailure(path, err))
			touched = false
		}
	}
	if !touched {
		return ExitStatus(1)
	}
	return nil
}

// touchDate is -d's or -t's DATE, whichever came last, as the two share busybox's one variable.
func touchDate(options appletOptions) string {
	switch options.last("dt") {
	case 'd':
		return options.value('d')
	case 't':
		return options.value('t')
	}
	return ""
}

// touchStamp is the times to set, a zero one left alone. explicit is whether they were given,
// by -r, -d or -t. Its apply is touch_windows.go's.
type touchStamp struct {
	access, modified time.Time
	explicit         bool
}
