package applets

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

// calStyle is how days are laid out: which day begins a week, 0 for Sunday, and whether they are
// numbered from 1 January, -j, each column then one wider.
type calStyle struct {
	weekstart int
	julian    bool
}

func (s calStyle) weekLength() int {
	if s.julian {
		return calWeekLength + 7
	}
	return calWeekLength
}

func (s calStyle) headings() string {
	names := make([]string, 0, 7)
	for index := range 7 {
		name := calDayNames[(index+s.weekstart)%7]
		if s.julian {
			name = " " + name
		}
		names = append(names, name)
	}
	return strings.Join(names, " ")
}

// days is calDayArray's month, each day the number it is shown as.
func (s calStyle) days(month, year int) []int {
	days := calDayArray(month, year, s.weekstart)
	if !s.julian {
		return days
	}
	before := 0
	for earlier := 1; earlier < month; earlier++ {
		before += calDaysInMonth[earlier]
	}
	if month > 2 && calLeapYear(year) {
		before++
	}
	for index, day := range days {
		if day == calBlank {
			continue
		}
		days[index] = before + day
		if year == 1752 && (month > 9 || month == 9 && day > 2) {
			days[index] -= calMissingDays
		}
	}
	return days
}

// row renders one week as seven columns of three characters, or four.
func (s calStyle) row(week []int) string {
	width := 2
	if s.julian {
		width = 3
	}
	var row strings.Builder
	for _, day := range week {
		if day == calBlank {
			row.WriteString(strings.Repeat(" ", width+1))
			continue
		}
		fmt.Fprintf(&row, "%*d ", width, day)
	}
	return row.String()
}

// besides lays months side by side.
//
// The line is 79 characters wide before trimming, because the reference blanks its whole
// buffer once and writes the blocks into it -- which is why an all-blank row in the
// year view is 79 spaces where the same row in the month view is 21.
func (s calStyle) besides(months [][]int, row int) string {
	line := []byte(strings.Repeat(" ", max(79, len(months)*(s.weekLength()+calHeadSep)+1)))
	for which, days := range months {
		copy(line[which*(s.weekLength()+calHeadSep):], s.row(days[row*7:row*7+7]))
	}
	return string(line)
}

func writeCalendarYear(out io.Writer, year int, style calStyle) error {
	var page strings.Builder
	across := 3
	if style.julian {
		across = 2
	}
	// The year, centred over a row of month blocks and the gaps between them, then a
	// blank line -- the reference's `puts("\n")`, which writes one newline and adds
	// another.
	page.WriteString(calCenter(strconv.Itoa(year), style.weekLength()*across+calHeadSep*(across-1), 0) + "\n\n")
	months := make([][]int, 12)
	for index := range months {
		months[index] = style.days(index+1, year)
	}
	for month := 0; month < 12; month += across {
		writeCalendarRow(&page, months[month:month+across], calMonthNames[month:month+across], style)
	}
	_, err := io.WriteString(out, page.String())
	return err
}

// writeCalendarRow is several months side by side under their titles.
func writeCalendarRow(page *strings.Builder, months [][]int, titles []string, style calStyle) {
	headings := make([]string, len(months))
	for which, title := range titles {
		separate := calHeadSep
		if which == len(titles)-1 {
			separate = 0
		}
		page.WriteString(calCenter(title, style.weekLength(), separate))
		headings[which] = style.headings()
	}
	page.WriteString("\n" + strings.Join(headings, strings.Repeat(" ", calHeadSep)) + "\n")
	for row := range 6 {
		page.WriteString(calTrim(style.besides(months, row)) + "\n")
	}
}
