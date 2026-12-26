package applets

import "strings"

// The relative items of a GNU date: a unit, how many of it, and ago.

// relativeUnit is a unit, moved count of them, or by the number before it. Only seconds may have a
// fraction.
func (d *gnuDate) relativeUnit(count int64) bool {
	nanos, fraction := int64(0), false
	if number := d.peek(0); number.kind != dateUnit {
		d.at++
		switch number.kind {
		case dateDecimal, dateSignedDecimal:
			fraction = true
		case dateSigned:
		default:
			return false
		}
		count, nanos = number.value, number.nanos
	}
	unit := d.take()
	if unit.kind != dateUnit || fraction && (unit.value != 's' || unit.digits != 1) || count > 1<<40 || count < -1<<40 {
		return false
	}
	d.relative = true
	d.last = [2]int64{count, nanos}
	d.lastUnit = unit
	d.move(unit, count, nanos)
	return true
}

// agoAfter turns round the item just read when ago follows it.
func (d *gnuDate) agoAfter() bool {
	if d.peek(0).kind == dateAgo {
		d.at++
		d.move(d.lastUnit, -2*d.last[0], -2*d.last[1])
	}
	return true
}

func (d *gnuDate) move(unit dateToken, count, nanos int64) {
	switch unit.value {
	case 'y':
		d.years += count
	case 'm':
		d.months += count
	case 'd':
		d.days += count * int64(unit.digits)
	default:
		d.seconds += count * int64(unit.digits)
		d.nanos += nanos
	}
}

// dateUnitNamed is a unit by its name, one of it or several.
func dateUnitNamed(word string) (dateToken, bool) {
	unit := func(letter byte, count int) (dateToken, bool) {
		return dateToken{kind: dateUnit, value: int64(letter), digits: count}, true
	}
	switch strings.TrimSuffix(word, "s") {
	case "year":
		return unit('y', 1)
	case "month":
		return unit('m', 1)
	case "fortnight":
		return unit('d', 14)
	case "week":
		return unit('d', 7)
	case "day":
		return unit('d', 1)
	case "hour":
		return unit('s', 3600)
	case "minute", "min":
		return unit('s', 60)
	case "second", "sec":
		return unit('s', 1)
	}
	return dateToken{}, false
}
