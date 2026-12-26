package applets

import (
	"strings"
	"testing"
)

// cal -3 is the month before, the month and the month after, as Debian's cal (BSD's ncal 12.1.8)
// prints them, which busybox's has not. The months are laid out as busybox's -y lays its rows,
// each title centred in its block and the rows trimmed, so the two forms of three months side
// by side agree; ncal pads every line to 66 columns instead.
func TestCal_showsThreeMonths(t *testing.T) {
	blank := strings.Repeat(" ", 79)
	for _, testcase := range []struct {
		name string
		args []string
		want []string
	}{
		{
			name: "March 2026", args: []string{"-3", "3", "2026"},
			want: []string{
				"   February 2026           March 2026            April 2026     ",
				"Su Mo Tu We Th Fr Sa  Su Mo Tu We Th Fr Sa  Su Mo Tu We Th Fr Sa",
				" 1  2  3  4  5  6  7   1  2  3  4  5  6  7            1  2  3  4",
				" 8  9 10 11 12 13 14   8  9 10 11 12 13 14   5  6  7  8  9 10 11",
				"15 16 17 18 19 20 21  15 16 17 18 19 20 21  12 13 14 15 16 17 18",
				"22 23 24 25 26 27 28  22 23 24 25 26 27 28  19 20 21 22 23 24 25",
				"                      29 30 31              26 27 28 29 30",
				blank,
			},
		},
		{
			name: "across the end of a year", args: []string{"-3", "12", "2026"},
			want: []string{
				"   November 2026         December 2026          January 2027    ",
				"Su Mo Tu We Th Fr Sa  Su Mo Tu We Th Fr Sa  Su Mo Tu We Th Fr Sa",
				" 1  2  3  4  5  6  7         1  2  3  4  5                  1  2",
				" 8  9 10 11 12 13 14   6  7  8  9 10 11 12   3  4  5  6  7  8  9",
				"15 16 17 18 19 20 21  13 14 15 16 17 18 19  10 11 12 13 14 15 16",
				"22 23 24 25 26 27 28  20 21 22 23 24 25 26  17 18 19 20 21 22 23",
				"29 30                 27 28 29 30 31        24 25 26 27 28 29 30",
				"                                            31",
			},
		},
		{
			// ncal goes back to December of year 0, a Wednesday the first, as 1 January of
			// year 1 was a Saturday, and on to January 10000.
			name: "before year 1", args: []string{"-3", "1", "1"},
			want: []string{
				"     December 0            January 1             February 1     ",
				"Su Mo Tu We Th Fr Sa  Su Mo Tu We Th Fr Sa  Su Mo Tu We Th Fr Sa",
				"          1  2  3  4                     1         1  2  3  4  5",
			},
		},
		{
			name: "after year 9999", args: []string{"-3", "12", "9999"},
			want: []string{
				"   November 9999         December 9999         January 10000    ",
				"Su Mo Tu We Th Fr Sa  Su Mo Tu We Th Fr Sa  Su Mo Tu We Th Fr Sa",
				"    1  2  3  4  5  6            1  2  3  4                     1",
			},
		},
		{
			name: "1752", args: []string{"-3", "9", "1752"},
			want: []string{
				"    August 1752          September 1752         October 1752    ",
				"Su Mo Tu We Th Fr Sa  Su Mo Tu We Th Fr Sa  Su Mo Tu We Th Fr Sa",
				"                   1         1  2 14 15 16   1  2  3  4  5  6  7",
				" 2  3  4  5  6  7  8  17 18 19 20 21 22 23   8  9 10 11 12 13 14",
			},
		},
		{
			name: "a week starting on Monday", args: []string{"-m3", "3", "2026"},
			want: []string{
				"   February 2026           March 2026            April 2026     ",
				"Mo Tu We Th Fr Sa Su  Mo Tu We Th Fr Sa Su  Mo Tu We Th Fr Sa Su",
				"                   1                     1         1  2  3  4  5",
			},
		},
	} {
		t.Run(testcase.name, func(t *testing.T) {
			got, stderr, status := runApplet(t, "cal", testcase.args, "")
			lines := strings.Split(got, "\n")
			if status != 0 || stderr != "" || len(lines) < len(testcase.want) {
				t.Fatalf("cal %q: status %d, stderr %q, output %q", testcase.args, status, stderr, got)
			}
			for index, want := range testcase.want {
				if lines[index] != want {
					t.Errorf("cal %q line %d:\n got %q\nwant %q", testcase.args, index, lines[index], want)
				}
			}
			if len(testcase.want) == 8 && got != strings.Join(testcase.want, "\n")+"\n" {
				t.Errorf("cal %q: %q, want eight lines and no more", testcase.args, got)
			}
		})
	}
}

// -1 is one month, which is what cal shows anyway, and the later of -1 and -3 counts. A year with
// no month is refused with -3 in ncal's words, and -y with no operand is the year, -3 or not.
func TestCal_threeMonthsAsNcalTakesThem(t *testing.T) {
	month, _, _ := runApplet(t, "cal", []string{"3", "2026"}, "")
	if got, _, _ := runApplet(t, "cal", []string{"-3", "-1", "3", "2026"}, ""); got != month {
		t.Errorf("cal -3 -1: %q, want one month, %q", got, month)
	}
	if got, _, _ := runApplet(t, "cal", []string{"-1", "-3", "3", "2026"}, ""); !strings.HasPrefix(got, "   February 2026") {
		t.Errorf("cal -1 -3: %q, want three months", got)
	}
	_, stderr, status := runApplet(t, "cal", []string{"-3", "2026"}, "")
	if status == 0 || !strings.Contains(stderr, "-3 together with a given year but no given month is not supported") {
		t.Errorf("cal -3 2026: status %d, stderr %q", status, stderr)
	}
	year, _, _ := runApplet(t, "cal", []string{"-y"}, "")
	if got, _, _ := runApplet(t, "cal", []string{"-3", "-y"}, ""); got != year {
		t.Errorf("cal -3 -y: %q, want the year", got)
	}
}
