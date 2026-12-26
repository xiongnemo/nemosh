package applets

import (
	"time"

	"github.com/xiongnemo/nemosh/internal/timezone"
)

// GNU's dates, which date -d, touch -d, find -newermt and tar --mtime read once busybox's formats have
// all failed, so what busybox reads is read as before: `2020-01-01T00:00:00Z`, `20200101`, `Jan 1
// 2020`, a mail's `Wed, 01 Jan 2020 00:00:00 +0000`, `10pm`, `2 days ago`, `last monday`. Debian's date
// is GNU's, and this is its parse_datetime (gnulib's parse-datetime.y), item for item:
//
//   - A date, a time of day, a day of the week, a zone and any number of relative items stand in any
//     order, one of each. What is not given is now's, but the time of day is midnight when a date or
//     a day of the week is given without one.
//   - N UNIT, +N UNIT and -N UNIT move by N, `ago` after one turns it round, and next, last and
//     this are 1, -1 and 0. Years, months and days are the calendar's, so a month after 31 January
//     is 2 or 3 March; hours, minutes and seconds are durations.
//   - A day of the week is the next such day, or today; next is the one after that when today is it.
//   - A number with a sign after a time of day is a zone's, `12:00 +1 day` being 12:00 an hour east
//     of Greenwich and a day on, which surprises, and is GNU's.
//   - A date that is not, 30 February or 25:00, is refused, and so is a time a clock change skips.

// parseDateInput is TIME as date -d and touch -d read it: busybox's formats against base, then GNU's
// against now. An empty TIME is busybox's `invalid date`, where GNU's is midnight.
func parseDateInput(input string, base, now time.Time) (time.Time, error) {
	when, err := parseDateString(input, base)
	if err == nil {
		return when, nil
	}
	if when, ok := parseGNUDate(input, now); ok {
		return when, nil
	}
	return time.Time{}, err
}

// gnuDate is what the items said, as parse-datetime.y's parser_control holds it.
type gnuDate struct {
	tokens []dateToken
	at     int

	year                          dateToken
	month, day                    int64
	hour, minute, second, nano    int64
	meridian                      int64
	weekday, ordinal              int64
	zone                          int64
	years, months, days, seconds  int64
	nanos                         int64
	times, dates, weekdays, zones int
	relative                      bool
	// last and lastUnit are the relative item just read, which an ago after it turns round.
	last     [2]int64
	lastUnit dateToken
}

// parseGNUDate reads input against now, in now's zone or the one a TZ="..." before it names.
func parseGNUDate(input string, now time.Time) (time.Time, bool) {
	zone := now.Location()
	if name, rest, ok := dateZonePrefix(input); ok {
		input = rest
		now = now.In(timezone.Of(func(variable string) (string, bool) { return name, variable == "TZ" }))
	}
	tokens, ok := dateTokens(input, now)
	if !ok || len(tokens) == 0 {
		return time.Time{}, false
	}
	date := gnuDate{
		tokens: tokens, month: int64(now.Month()), day: int64(now.Day()), hour: int64(now.Hour()),
		minute: int64(now.Minute()), second: int64(now.Second()), nano: int64(now.Nanosecond()), meridian: -1,
	}
	if date.isChar('@') {
		date.at++
		return date.epoch(zone)
	}
	for date.at < len(tokens) {
		if !date.item() {
			return time.Time{}, false
		}
	}
	when, ok := date.resolve(now)
	return when.In(zone), ok
}

// epoch is `@SECONDS`, which nothing may follow.
func (d *gnuDate) epoch(zone *time.Location) (time.Time, bool) {
	number := d.take()
	if number.kind > dateSignedDecimal || number.kind == dateEnd || d.at != len(d.tokens) {
		return time.Time{}, false
	}
	return time.Unix(number.value, number.nanos).In(zone), true
}

// resolve puts the items together.
func (d *gnuDate) resolve(now time.Time) (time.Time, bool) {
	if d.times > 1 || d.dates > 1 || d.weekdays > 1 || d.zones > 1 {
		return time.Time{}, false
	}
	year := int64(now.Year())
	if d.year.digits > 0 {
		if year = d.year.value; year < 0 {
			return time.Time{}, false
		}
		// Two digits are of this century to 68, and of the last from 69.
		if d.year.digits == 2 {
			if year += 1900; year < 1969 {
				year += 100
			}
		}
	}
	hour, minute, second, nano := d.hour, d.minute, d.second, d.nano
	switch {
	case d.times == 0 && (!d.relative || d.dates > 0 || d.weekdays > 0):
		hour, minute, second, nano = 0, 0, 0, 0
	case d.meridian >= 0:
		if hour < 1 || hour > 12 {
			return time.Time{}, false
		}
		hour = hour%12 + 12*d.meridian
	}
	zone := now.Location()
	if d.zones > 0 {
		zone = time.FixedZone("", int(d.zone))
	}
	if !dateFits(year, d.month, d.day, hour, minute, second) {
		return time.Time{}, false
	}
	at := func(days int64, years, months int64) time.Time {
		return time.Date(int(year+years), time.Month(d.month+months), int(d.day+days), int(hour), int(minute), int(second), int(nano), zone)
	}
	when := at(0, 0, 0)
	if int64(when.Year()) != year || int64(when.Month()) != d.month || int64(when.Day()) != d.day ||
		int64(when.Hour()) != hour || int64(when.Minute()) != minute || int64(when.Second()) != second {
		return time.Time{}, false
	}
	if d.weekdays > 0 && d.dates == 0 {
		current := int64(when.Weekday())
		weeks := d.ordinal
		if weeks > 0 && current != d.weekday {
			weeks--
		}
		d.days += (d.weekday-current+7)%7 + 7*weeks
	}
	if !dateFits(d.years, d.months, d.days) {
		return time.Time{}, false
	}
	when = at(d.days, d.years, d.months)
	return time.Unix(when.Unix()+d.seconds, int64(when.Nanosecond())+d.nanos), true
}

// dateFits is whether each of some fields is one time.Date takes, whose int may have 32 bits.
func dateFits(fields ...int64) bool {
	for _, field := range fields {
		if field < -1<<30 || field > 1<<30 {
			return false
		}
	}
	return true
}
