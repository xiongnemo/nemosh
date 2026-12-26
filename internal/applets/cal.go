package applets

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// cal, the calendar, following busybox-w32's util-linux/cal.c closely enough that the bytes
// match. Two of the things it does look like faults and are not:
//
//   - **September 1752 is short.** Britain and its colonies dropped eleven days moving to
//     the Gregorian calendar, so `cal 9 1752` runs 1, 2, 14, 15. Every `cal` since the
//     original BSD one prints it that way, and a version that "corrected" it would be wrong
//     about the weekday of every date before it.
//   - **A week row that is entirely blank prints as spaces**, not as an empty line. The
//     reference trims trailing spaces by walking back from the end until it meets a
//     non-space -- and on an all-space row it never meets one, so nothing is trimmed
//     (cal.c:310-322). A month ending in a blank week therefore ends with a line of 21
//     spaces. Reproduced rather than tidied, because output that differs by whitespace is
//     still output that differs.
//
// `-j` numbers the days from 1 January, in columns of four, and lays a year out two months to a
// row, as busybox's does. Its source says `cal -j 1752` is wrong (cal.c:25): it counts the eleven days
// that were left out. This one does not, so 14 September 1752 is day 247.

const (
	// calWeekLength is seven three-character columns, less the space after the last.
	calWeekLength = 20
	calHeadSep    = 2
	// calFirstMissingDay is 3 September 1752, counted from 1 January 1, and calMissingDays
	// is how many vanished there.
	calFirstMissingDay = 639787
	calMissingDays     = 11
	calBlank           = -1
)

var (
	calDaysInMonth = [13]int{0, 31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
	// calSeptember1752 is the month as it was actually lived.
	calSeptember1752 = []int{1, 2, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30}
	calMonthNames    = [12]string{"January", "February", "March", "April", "May", "June",
		"July", "August", "September", "October", "November", "December"}
	calDayNames = [7]string{"Su", "Mo", "Tu", "We", "Th", "Fr", "Sa"}
)

func newCalApplet() Applet {
	return simpleApplet{name: "cal", runContext: func(ctx context.Context, args []string, _ io.Reader, stdout, _ io.Writer) error {
		// -1 and -3 are ncal's, Debian's cal, and the later counts; see cal_three.go.
		options, operands, err := parseAppletOptions(ctx, args, "jmy13", "")
		if err != nil {
			return err
		}
		month, year, err := calRequest(nowIn(ctx), operands, options.has('y'))
		if err != nil {
			return err
		}
		three := options.last("13") == '3'
		if three {
			if err := calThreeRequest(operands, month); err != nil {
				return err
			}
		}
		style := calStyle{julian: options.has('j')}
		if options.has('m') {
			style.weekstart = 1
		}
		switch {
		case month == 0:
			return writeCalendarYear(stdout, year, style)
		case three:
			return writeCalendarThree(stdout, month, year, style)
		}
		return writeCalendarMonth(stdout, month, year, style)
	}}
}

// calRequest reads the operands: none, a year, or a month and a year.
//
// A month of 0 means the whole year, which is how `cal 2026` and `cal -y` arrive here.
func calRequest(now time.Time, operands []string, wholeYear bool) (int, int, error) {
	switch len(operands) {
	case 0:
		if wholeYear {
			return 0, now.Year(), nil
		}
		return int(now.Month()), now.Year(), nil
	case 1:
		year, err := xatouRange(operands[0], 1, 9999)
		if err != nil {
			return 0, 0, err
		}
		return 0, year, nil
	case 2:
		month, err := xatouRange(operands[0], 1, 12)
		if err != nil {
			return 0, 0, err
		}
		year, err := xatouRange(operands[1], 1, 9999)
		if err != nil {
			return 0, 0, err
		}
		if wholeYear {
			return 0, year, nil
		}
		return month, year, nil
	}
	return 0, 0, fmt.Errorf("extra operand '%s'", operands[2])
}

// xatouRange reads a number as busybox's xatou_range does -- cal's month and year, ipcalc's
// prefix: digits alone, or `invalid number`, and then within the bounds, or `number 13 is not
// in 1..12 range`. cal's were both `invalid number`, and a sign was taken.
func xatouRange(text string, low, high int) (int, error) {
	value, err := strconv.ParseUint(text, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid number '%s'", text)
	}
	if value < uint64(low) || value > uint64(high) {
		return 0, fmt.Errorf("number %s is not in %d..%d range", text, low, high)
	}
	return int(value), nil
}

func writeCalendarMonth(out io.Writer, month, year int, style calStyle) error {
	days := style.days(month, year)
	title := fmt.Sprintf("%s %d", calMonthNames[month-1], year)
	// Left-padded rather than centred in a fixed field: the reference prints the pad and
	// then the title, so there is no trailing whitespace on this line.
	lines := []string{
		strings.Repeat(" ", (style.weekLength()-len(title))/2) + title,
		style.headings(),
	}
	for row := 0; row < 6; row++ {
		lines = append(lines, calTrim(style.row(days[row*7:row*7+7])))
	}
	_, err := io.WriteString(out, strings.Join(lines, "\n")+"\n")
	return err
}

// calTrim removes trailing spaces -- unless there is nothing else, which is the rule that
// leaves a blank week as a line of spaces.
func calTrim(line string) string {
	trimmed := strings.TrimRight(line, " ")
	if trimmed == "" {
		return line
	}
	return trimmed
}

// calCenter centres text in a field and adds a separator after it, as the reference does.
func calCenter(text string, width, separate int) string {
	remaining := width - len(text)
	return strings.Repeat(" ", remaining/2) + text +
		strings.Repeat(" ", remaining/2+remaining%2+separate)
}

// calDayArray places each day of a month in its column, with calBlank for the gaps.
func calDayArray(month, year, weekstart int) []int {
	days := make([]int, 42)
	for index := range days {
		days[index] = calBlank
	}
	if month == 9 && year == 1752 {
		// The eleven days that did not happen. Laid out from a fixed table because the
		// arithmetic below cannot express a month with a hole in it.
		for offset, day := range calSeptember1752 {
			days[offset+2-weekstart] = day
		}
		return days
	}
	weekday := calWeekdayOfFirst(month, year, weekstart)
	count := calDaysInMonth[month]
	if month == 2 && calLeapYear(year) {
		count++
	}
	for day := 1; day <= count; day++ {
		days[weekday] = day
		weekday++
	}
	return days
}

// calWeekdayOfFirst answers which column the first of the month falls in.
//
// 1 January of year 1 was a Saturday, and the eleven days lost in 1752 are subtracted once
// the count passes them -- which is what keeps every date before the reformation on the
// weekday it was actually called.
func calWeekdayOfFirst(month, year, weekstart int) int {
	dayOfYear := 1
	if month > 2 && calLeapYear(year) {
		dayOfYear++
	}
	for index := month - 1; index > 0; index-- {
		dayOfYear += calDaysInMonth[index]
	}
	const saturday = 6
	total := (year-1)*365 + calLeapYearsBefore(year-1) + dayOfYear
	weekday := (total - 1 + saturday) % 7
	if total >= calFirstMissingDay {
		weekday = (total - 1 + saturday - calMissingDays) % 7
	}
	return ((weekday-weekstart)%7 + 7) % 7
}

// calLeapYear is the rule in force at the time: every fourth year up to 1752, and the
// Gregorian rule after it.
func calLeapYear(year int) bool {
	if year <= 1752 {
		return year%4 == 0
	}
	return (year%4 == 0 && year%100 != 0) || year%400 == 0
}

func calLeapYearsBefore(year int) int {
	if year < 0 {
		// Before year 1, which only -3's December 0 reaches: year 0 was a leap year, so the
		// count is the floor, -1, where Go's division would round it up to 0.
		return (year - 3) / 4
	}
	centuries, quadCenturies := 0, 0
	if year > 1700 {
		centuries = year/100 - 17
	}
	if year > 1600 {
		quadCenturies = (year - 1600) / 400
	}
	return year/4 - centuries + quadCenturies
}
