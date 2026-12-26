package applets

import (
	"strings"
	"time"
)

// dateZonePrefix takes a leading TZ="NAME" off a date, in which a backslash keeps a quote or another.
func dateZonePrefix(text string) (string, string, bool) {
	rest, ok := strings.CutPrefix(strings.TrimLeft(text, " \t\r\n"), `TZ="`)
	if !ok {
		return "", text, false
	}
	var name strings.Builder
	for index := 0; index < len(rest); index++ {
		switch rest[index] {
		case '"':
			return name.String(), rest[index+1:], true
		case '\\':
			if index++; index == len(rest) {
				return "", text, false
			}
		}
		name.WriteByte(rest[index])
	}
	return "", text, false
}

// dateZoneNamed is a zone's name: Greenwich's, one this zone goes by at some time of the year, one GNU's
// table has, or a military letter. A name of this zone's comes before the table's, so CST is China's in
// China and Chicago's elsewhere.
func dateZoneNamed(word string, now time.Time) (dateToken, bool) {
	switch word {
	case "gmt", "ut", "utc":
		return dateToken{kind: dateZone}, true
	}
	for quarter := range 4 {
		name, offset := now.AddDate(0, 0, 90*quarter).Zone()
		if strings.EqualFold(name, word) {
			return dateToken{kind: dateZone, value: int64(offset)}, true
		}
	}
	zone := func(kind dateKind, minutes int64) (dateToken, bool) {
		return dateToken{kind: kind, value: minutes * 60}, true
	}
	switch word {
	case "wet":
		return zone(dateZone, 0)
	case "west", "bst":
		return zone(dateDayZone, 0)
	case "art", "brt":
		return zone(dateZone, -3*60)
	case "brst":
		return zone(dateDayZone, -3*60)
	case "nst":
		return zone(dateZone, -3*60-30)
	case "ndt":
		return zone(dateDayZone, -3*60-30)
	case "ast", "clt":
		return zone(dateZone, -4*60)
	case "adt", "clst":
		return zone(dateDayZone, -4*60)
	case "est":
		return zone(dateZone, -5*60)
	case "edt":
		return zone(dateDayZone, -5*60)
	case "cst":
		return zone(dateZone, -6*60)
	case "cdt":
		return zone(dateDayZone, -6*60)
	case "mst":
		return zone(dateZone, -7*60)
	case "mdt":
		return zone(dateDayZone, -7*60)
	case "pst":
		return zone(dateZone, -8*60)
	case "pdt":
		return zone(dateDayZone, -8*60)
	case "akst":
		return zone(dateZone, -9*60)
	case "akdt":
		return zone(dateDayZone, -9*60)
	case "hst", "hast":
		return zone(dateZone, -10*60)
	case "hadt":
		return zone(dateDayZone, -10*60)
	case "sst":
		return zone(dateZone, -12*60)
	case "wat", "cet", "met", "mez":
		return zone(dateZone, 60)
	case "cest", "mest", "mesz":
		return zone(dateDayZone, 60)
	case "eet", "cat", "sast":
		return zone(dateZone, 2*60)
	case "eest":
		return zone(dateDayZone, 2*60)
	case "eat", "msk":
		return zone(dateZone, 3*60)
	case "msd":
		return zone(dateDayZone, 3*60)
	case "ist":
		return zone(dateZone, 5*60+30)
	case "sgt":
		return zone(dateZone, 8*60)
	case "kst", "jst":
		return zone(dateZone, 9*60)
	case "gst":
		return zone(dateZone, 10*60)
	case "nzst":
		return zone(dateZone, 12*60)
	case "nzdt":
		return zone(dateDayZone, 12*60)
	}
	return dateMilitaryZone(word)
}

// dateMilitaryZone is a letter: A to M, without J, an hour each to the east, N to Y to the west, and Z
// Greenwich. T, which a date and a time have between them, is not one here.
func dateMilitaryZone(word string) (dateToken, bool) {
	if len(word) != 1 || word[0] < 'a' || word[0] > 'z' || word[0] == 'j' || word[0] == 't' {
		return dateToken{}, false
	}
	hours := int64(0)
	switch letter := int64(word[0]); {
	case letter <= 'i':
		hours = letter - 'a' + 1
	case letter <= 'm':
		hours = letter - 'k' + 10
	case letter <= 'y':
		hours = 'n' - 1 - letter
	}
	return dateToken{kind: dateZone, value: hours * 3600}, true
}
