package applets

import (
	"fmt"
	"io"
	"strings"
	"time"
)

// GNU's -newerXY, -anewer, -cnewer and -ls, which busybox's find has not and a Debian user types
// (findutils' parser.c and listfile.c).
//
// -newerXY REF is true of an entry whose X time is later than REF's Y time: X is a, B, c or m, the
// access, birth, change or modification time, and Y one of those or t, which reads REF as a date,
// as date -d reads one. Windows keeps no change time, so c is the creation time, as -ctime has it,
// and B is the same. -anewer and -cnewer are -neweram and -newercm, and -newer is -newermm.
//
// -ls writes an entry as `ls -dils` would: its inode, its size in KiB blocks, its mode, links,
// owner, group, size, modification time and path, a link's target after ->. Each column is as wide
// as GNU's starts it, and widens when an entry needs it, as GNU's does, so later lines line up.

// newerPredicate reads -newer, -anewer, -cnewer and -newerXY. REF is read when the expression is,
// so a missing one is an expression error rather than a failure repeated for every entry.
func (p *findParser) newerPredicate(operand string) (findNode, error) {
	which, reference := byte('m'), byte('m')
	switch {
	case operand == "-anewer" || operand == "-cnewer":
		which = operand[1]
	case len(operand) == 8 && strings.IndexByte("aBcm", operand[6]) >= 0 && strings.IndexByte("aBcmt", operand[7]) >= 0:
		which, reference = operand[6], operand[7]
	case operand != "-newer":
		return nil, fmt.Errorf("unrecognized: %s", operand)
	}
	name, err := p.argument(operand)
	if err != nil {
		return nil, err
	}
	if reference == 't' {
		now := time.Now().In(zoneOf(p.view))
		when, err := parseDateInput(name, time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()), now)
		if err != nil {
			return nil, fmt.Errorf("I cannot figure out how to interpret '%s' as a date or time", name)
		}
		return findNewer{which: findStampLetter(which), than: when}, nil
	}
	// busybox's xstat: `can't stat 'f'`, as nemosh says it. It was the name bare.
	host, err := resolveHostPath(p.view, name)
	if err != nil {
		return nil, cannotStat(name, err)
	}
	record, err := hostStatRecord(host, true, 0)
	if err != nil {
		return nil, cannotStat(name, err)
	}
	than := record.modify
	switch reference {
	case 'a':
		than = record.access
	case 'c', 'B':
		than = record.change
	}
	return findNewer{which: findStampLetter(which), than: than}, nil
}

// findStampLetter is the letter stamp reads for a time GNU names: B, the birth time, is the
// creation time, which is c here.
func findStampLetter(letter byte) byte {
	if letter == 'B' {
		return 'c'
	}
	return letter
}

// findNewer is -newer and its kin: the entry's which time later than than.
type findNewer struct {
	which byte
	than  time.Time
}

func (n findNewer) eval(c findCandidate, _ *findRun) bool {
	stamp, ok := c.stamp(n.which)
	return ok && stamp.After(n.than)
}

// findList is -ls.
type findList struct{ umask uint32 }

// findListWidths are GNU's columns as they start: the inode, the blocks, the links, the owner,
// the group and the size.
var findListWidths = [6]int{9, 6, 3, 8, 8, 8}

func (n findList) eval(c findCandidate, run *findRun) bool {
	if run.err != nil {
		return true
	}
	if run.listWidths == nil {
		widths := findListWidths
		run.listWidths = &widths
	}
	facts := findFacts{candidate: c, umask: n.umask, run: run}
	columns := [6]string{}
	for index, verb := range []byte("iknugs") {
		columns[index] = facts.directive(findFormatPart{verb: verb})
		run.listWidths[index] = max(run.listWidths[index], len(columns[index]))
	}
	widths := run.listWidths
	line := fmt.Sprintf("%*s %*s %s %*s %-*s %-*s %*s %s %s", widths[0], columns[0], widths[1], columns[1],
		facts.directive(findFormatPart{verb: 'M'}), widths[2], columns[2], widths[3], columns[3], widths[4],
		columns[4], widths[5], columns[5], findListTime(facts.time('t'), time.Now()), c.display)
	if target := facts.directive(findFormatPart{verb: 'l'}); target != "" {
		line += " -> " + target
	}
	if _, err := io.WriteString(run.stdout, line+"\n"); err != nil {
		run.err = err
	}
	return true
}

// findListTime is GNU's: the month, day and time of a modification in the six months before now,
// and the month, day and year of any other.
func findListTime(when, now time.Time) string {
	if now.Sub(when) <= 31556952/2*time.Second && !when.After(now) {
		return when.Format("Jan _2 15:04")
	}
	return when.Format("Jan _2  2006")
}
