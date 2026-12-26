package applets

import (
	"fmt"
	"io"
	"strings"
)

// cal -3, the month before, the month and the month after, which Debian's cal -- BSD's ncal --
// prints and busybox's has not. Laid out as busybox's -y lays its rows, so that the two ways of
// showing three months side by side agree here: each title centred in its block, with its year,
// and each row trimmed, a row blank in all three being 79 spaces as in -y. ncal pads every line
// to 66 columns instead. The months before year 1 and after 9999 are ncal's December 0 and
// January 10000, which no operand can name.

// calThreeRequest is the month -3 centres on; a year with no month is refused, as ncal refuses
// it, and -y with no year shows the year, as ncal's does.
func calThreeRequest(operands []string, month int) error {
	if month == 0 && len(operands) == 1 {
		return fmt.Errorf("-3 together with a given year but no given month is not supported")
	}
	return nil
}

func writeCalendarThree(out io.Writer, month, year, weekstart int) error {
	months := make([][]int, 3)
	var page strings.Builder
	for which := range months {
		shown, shownYear := month+which-1, year
		switch {
		case shown == 0:
			shown, shownYear = 12, year-1
		case shown == 13:
			shown, shownYear = 1, year+1
		}
		months[which] = calDayArray(shown, shownYear, weekstart)
		separate := calHeadSep
		if which == 2 {
			separate = 0
		}
		page.WriteString(calCenter(fmt.Sprintf("%s %d", calMonthNames[shown-1], shownYear), calWeekLength, separate))
	}
	headings := calHeadings(weekstart)
	separator := strings.Repeat(" ", calHeadSep)
	page.WriteString("\n" + headings + separator + headings + separator + headings + "\n")
	for row := 0; row < 6; row++ {
		page.WriteString(calTrim(calYearRow(months, row)) + "\n")
	}
	_, err := io.WriteString(out, page.String())
	return err
}
