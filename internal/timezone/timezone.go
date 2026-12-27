// Package timezone reads a TZ value as glibc reads one: the name of a zone of the IANA database, or
// POSIX's own `EST5EDT,M3.2.0,M11.1.0`. Go on Windows takes no notice of TZ, and has the database in
// a file of the Go tree or in 400 KB of the binary; it is here in 57, see tools/zonepack.
package timezone

import (
	"bytes"
	"compress/flate"
	_ "embed"
	"encoding/binary"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed zones.bin
var packed string

// Of is the zone a process with these variables is in: TZ's, or where it is not set Windows' own.
func Of(lookup func(name string) (string, bool)) *time.Location {
	value, set := lookup("TZ")
	if !set {
		return time.Local
	}
	return Named(value)
}

var known sync.Map

// Named is the zone a TZ value names. One that names none is UTC under the letters it begins with, as
// glibc has it, and an empty one UTC.
func Named(value string) *time.Location {
	if zone, ok := known.Load(value); ok {
		return zone.(*time.Location)
	}
	zone := read(strings.TrimPrefix(value, ":"))
	known.Store(value, zone)
	return zone
}

func read(value string) *time.Location {
	if value == "" || value == "UTC" {
		return time.UTC
	}
	if data, ok := database()[value]; ok {
		if zone, err := time.LoadLocationFromTZData(value, data); err == nil {
			return zone
		}
	}
	if name, offset, ok := standard(value); ok {
		if zone, err := time.LoadLocationFromTZData(value, rule(value, name, offset)); err == nil {
			return zone
		}
	}
	letters := 0
	for letters < len(value) && (value[letters]|0x20 >= 'a' && value[letters]|0x20 <= 'z') {
		letters++
	}
	if letters < 3 {
		return time.UTC
	}
	return time.FixedZone(value[:letters], 0)
}

var (
	unpackOnce sync.Once
	unpacked   map[string][]byte
)

// database is every zone's data by name, unpacked the first time a zone is asked for.
func database() map[string][]byte {
	unpackOnce.Do(func() { unpacked = unpack() })
	return unpacked
}

func unpack() map[string][]byte {
	whole, err := io.ReadAll(flate.NewReader(strings.NewReader(packed)))
	if err != nil {
		return nil
	}
	list, data, _ := bytes.Cut(whole, []byte("\n\n"))
	zones := map[string][]byte{}
	for line := range strings.SplitSeq(string(list), "\n") {
		name, size, _ := strings.Cut(line, " ")
		if other, same := strings.CutPrefix(size, "="); same {
			zones[name] = zones[other]
			continue
		}
		length, err := strconv.Atoi(size)
		if err != nil || length > len(data) {
			return zones
		}
		zones[name], data = data[:length], data[length:]
	}
	return zones
}

// standard reads the name and the offset a POSIX value begins with, `EST5` or `<+0530>-5:30`. The
// offset is what is added to local time for UTC, so it is negative east of Greenwich, and this
// answers seconds east.
func standard(value string) (name string, east int, ok bool) {
	rest := value
	if strings.HasPrefix(value, "<") {
		inside, after, closed := strings.Cut(value[1:], ">")
		if !closed {
			return "", 0, false
		}
		name, rest = inside, after
	} else {
		letters := 0
		for letters < len(value) && (value[letters]|0x20 >= 'a' && value[letters]|0x20 <= 'z') {
			letters++
		}
		name, rest = value[:letters], value[letters:]
	}
	if len(name) < 3 || rest == "" {
		return "", 0, false
	}
	sign := -1
	if rest[0] == '-' || rest[0] == '+' {
		if rest[0] == '-' {
			sign = 1
		}
		rest = rest[1:]
	}
	end := 0
	for end < len(rest) && (rest[end] >= '0' && rest[end] <= '9' || rest[end] == ':') {
		end++
	}
	seconds := 0
	for index, part := range strings.Split(rest[:end], ":") {
		number, err := strconv.Atoi(part)
		if err != nil || index > 2 || index == 0 && number > 24 || index > 0 && number > 59 {
			return "", 0, false
		}
		seconds += number * [3]int{3600, 60, 1}[index]
	}
	return name, sign * seconds, true
}

// rule is a zone's data holding value alone, for the time package to work the rest of it out: a
// version 2 file whose one time is the standard, with no change of it, and then value.
func rule(value, name string, east int) []byte {
	var data bytes.Buffer
	block := func() {
		data.WriteString("TZif2")
		data.Write(make([]byte, 15))
		// How many there are of each: UTC and standard marks, leap seconds, changes, times, and
		// bytes of names.
		for _, count := range [6]uint32{0, 0, 0, 0, 1, uint32(len(name) + 1)} {
			data.Write(binary.BigEndian.AppendUint32(nil, count))
		}
		data.Write(binary.BigEndian.AppendUint32(nil, uint32(int32(east))))
		data.Write([]byte{0, 0})
		data.WriteString(name + "\x00")
	}
	block()
	block()
	data.WriteString("\n" + value + "\n")
	return data.Bytes()
}
