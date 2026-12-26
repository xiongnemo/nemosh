package applets

// The items of a GNU date, each read from the tokens (datestr_tokens.go) by the rules of
// parse-datetime.y, with the choices its LALR(1) parser makes at the next token.

func (d *gnuDate) peek(ahead int) dateToken {
	if d.at+ahead >= len(d.tokens) {
		return dateToken{}
	}
	return d.tokens[d.at+ahead]
}

func (d *gnuDate) take() dateToken {
	token := d.peek(0)
	d.at++
	return token
}

func (d *gnuDate) isChar(char byte) bool {
	token := d.peek(0)
	return token.kind == dateChar && token.value == int64(char)
}

// item reads one item, and is false where the grammar has none.
func (d *gnuDate) item() bool {
	token := d.take()
	switch token.kind {
	case dateNumber:
		return d.numbered(token)
	case dateSigned, dateDecimal, dateSignedDecimal, dateUnit:
		d.at--
		return d.relativeUnit(1) && d.agoAfter()
	case dateOrdinal:
		if d.peek(0).kind == dateWeekday {
			d.weekday, d.ordinal = d.take().value, token.value
			d.weekdays++
			return true
		}
		return d.relativeUnit(token.value) && d.agoAfter()
	case dateShift:
		d.relative, d.days = true, d.days+token.value
		return true
	case dateWeekday:
		d.weekday, d.ordinal = token.value, 0
		d.weekdays++
		if d.isChar(',') {
			d.at++
		}
		return true
	case dateMonth:
		return d.monthFirst(token)
	case dateZone, dateDayZone:
		return d.zoned(token)
	case dateChar:
		// T alone is the zone seven hours west, as the military letters have it.
		return token.value == 'T' && d.zoned(dateToken{kind: dateZone, value: -7 * 3600})
	}
	return false
}

// numbered reads an item that begins with a number: what follows says what it is.
func (d *gnuDate) numbered(number dateToken) bool {
	switch next := d.peek(0); next.kind {
	case dateMeridian:
		d.at++
		d.setTime(number.value, 0, 0, 0, next.value)
		return true
	case dateMonth:
		d.at++
		d.setDate(dateToken{}, next.value, number.value)
		switch year := d.peek(0); year.kind {
		case dateNumber:
			d.year = d.take()
		case dateSigned:
			d.year = d.take().negated()
		}
		return true
	case dateWeekday:
		d.at++
		d.weekday, d.ordinal = next.value, number.value
		d.weekdays++
		return true
	case dateUnit:
		return d.relativeUnit(number.value) && d.agoAfter()
	case dateSigned:
		switch d.peek(1).kind {
		case dateSigned:
			month, day := d.take().negated(), d.take().negated()
			d.setDate(number, month.value, day.value)
			if !d.isChar('T') {
				return true
			}
			d.at++
			hour := d.take()
			return hour.kind == dateNumber && d.isoTime(hour)
		case dateUnit:
			d.bareNumber(number)
			return d.relativeUnit(1)
		}
		return d.isoTime(number)
	}
	switch {
	case d.isChar(':'):
		return d.clock(number)
	case d.isChar('/'):
		return d.slashed(number)
	}
	d.bareNumber(number)
	return true
}

// clock is HH:MM or HH:MM:SS, with am or pm after it or a zone's offset.
func (d *gnuDate) clock(hour dateToken) bool {
	if !d.isoTime(hour) {
		return false
	}
	if next := d.peek(0); next.kind == dateMeridian && d.zones == 0 {
		d.at++
		d.meridian = next.value
	}
	return true
}

// isoTime is the time of day a T comes before: HH:MM or HH:MM:SS with an offset or without, or HH with
// one.
func (d *gnuDate) isoTime(hour dateToken) bool {
	var minute, second dateToken
	if d.isChar(':') {
		d.at++
		if minute = d.take(); minute.kind != dateNumber {
			return false
		}
		if d.isChar(':') {
			d.at++
			if second = d.take(); second.kind != dateNumber && second.kind != dateDecimal {
				return false
			}
		}
	} else if d.peek(0).kind != dateSigned {
		return false
	}
	d.setTime(hour.value, minute.value, second.value, second.nanos, -1)
	if d.peek(0).kind != dateSigned {
		return true
	}
	offset, ok := d.offset()
	d.zone = offset
	d.zones++
	return ok
}

// offset is +HH, +HHMM or +HH:MM, in seconds.
func (d *gnuDate) offset() (int64, bool) {
	number := d.take()
	minutes := number.value/100*60 + number.value%100
	if d.isChar(':') && d.peek(1).kind == dateNumber {
		d.at++
		part := d.take().value
		if number.negative {
			part = -part
		}
		minutes = number.value*60 + part
	} else if number.digits <= 2 {
		minutes = number.value * 60
	}
	return minutes * 60, minutes >= -24*60 && minutes <= 24*60
}

// zoned is a zone's name, and what may follow it: DST, a relative item with a sign, or an offset from
// it, UTC+8.
func (d *gnuDate) zoned(zone dateToken) bool {
	d.zone = zone.value
	d.zones++
	if zone.kind == dateDayZone {
		d.zone += 3600
		return true
	}
	switch d.peek(0).kind {
	case dateDST:
		d.at++
		d.zone += 3600
	case dateSigned:
		if d.peek(1).kind == dateUnit {
			return d.relativeUnit(1)
		}
		offset, ok := d.offset()
		d.zone += offset
		return ok
	}
	return true
}

// slashed is MONTH/DAY, MONTH/DAY/YEAR, or YEAR/MONTH/DAY when the first has four digits.
func (d *gnuDate) slashed(first dateToken) bool {
	d.at++
	second := d.take()
	if second.kind != dateNumber {
		return false
	}
	if !d.isChar('/') {
		d.setDate(dateToken{}, first.value, second.value)
		return true
	}
	d.at++
	third := d.take()
	if third.kind != dateNumber {
		return false
	}
	if first.digits >= 4 {
		d.setDate(first, second.value, third.value)
	} else {
		d.setDate(third, first.value, second.value)
	}
	return true
}

// monthFirst is `Jan 1`, `Jan 1, 2020` or `Jan-1-2020`.
func (d *gnuDate) monthFirst(month dateToken) bool {
	day := d.take()
	switch day.kind {
	case dateNumber:
		d.setDate(dateToken{}, month.value, day.value)
		if d.isChar(',') {
			d.at++
			d.year = d.take()
			return d.year.kind == dateNumber
		}
		return true
	case dateSigned:
		year := d.take()
		d.setDate(year.negated(), month.value, -day.value)
		return year.kind == dateSigned
	}
	return false
}

// bareNumber is a number that is an item of its own: the year of a date that has none, YYYYMMDD, or
// HHMM or HH.
func (d *gnuDate) bareNumber(number dateToken) {
	switch {
	case d.dates > 0 && d.year.digits == 0 && !d.relative && (d.times > 0 || number.digits > 2):
		d.year = number
	case number.digits > 4:
		d.setDate(dateToken{value: number.value / 10000, digits: number.digits - 4}, number.value/100%100, number.value%100)
	case number.digits <= 2:
		d.setTime(number.value, 0, 0, 0, -1)
	default:
		d.setTime(number.value/100, number.value%100, 0, 0, -1)
	}
}

func (d *gnuDate) setTime(hour, minute, second, nano, meridian int64) {
	d.hour, d.minute, d.second, d.nano, d.meridian = hour, minute, second, nano, meridian
	d.times++
}

func (d *gnuDate) setDate(year dateToken, month, day int64) {
	d.year, d.month, d.day = year, month, day
	d.dates++
}
