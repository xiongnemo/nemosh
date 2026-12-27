package applets

import (
	"io"
	"math"
	"strconv"
)

// awkOwn is the variables awk itself reads for every record or every print. Each is looked up by
// its name once, as the program starts: a record cost eight lookups, and a string's CONVFMT another
// each time, which only a number that is no whole one goes by.
type awkOwn struct {
	nr, fnr, fs, ofs, ors, rs, convfmt, ofmt *awkValue
}

func (in *awkInterp) ownVariables() awkOwn {
	return awkOwn{
		nr: in.variable("NR"), fnr: in.variable("FNR"), fs: in.variable("FS"), ofs: in.variable("OFS"),
		ors: in.variable("ORS"), rs: in.variable("RS"), convfmt: in.variable("CONVFMT"), ofmt: in.variable("OFMT"),
	}
}

// variable is where a global is kept, made if it is new.
func (in *awkInterp) variable(name string) *awkValue {
	kept := in.vars[name]
	if kept == nil {
		kept = new(awkValue)
		in.vars[name] = kept
	}
	return kept
}

// str is a value as a string, a number through CONVFMT.
func (in *awkInterp) str(value awkValue) string {
	if value.kind != awkNumber {
		return value.text
	}
	if text, whole := awkWholeNumber(value.number); whole {
		return text
	}
	return formatAwkNumber(value.number, in.convfmt())
}

// convfmt is the format a number takes when it becomes a string.
func (in *awkInterp) convfmt() string { return in.own.convfmt.str("%.6g") }

// ofmt is the format `print` uses, which is a different variable from CONVFMT even though
// both start as `%.6g`.
func (in *awkInterp) ofmt() string { return in.own.ofmt.str("%.6g") }

// text renders a value for output through OFMT rather than CONVFMT.
//
// The two differ only for `print`, and only for a number that is not integral: awk uses
// OFMT there and CONVFMT everywhere else a number becomes a string.
func (in *awkInterp) text(value awkValue) string {
	if value.kind != awkNumber {
		return value.text
	}
	if text, whole := awkWholeNumber(value.number); whole {
		return text
	}
	return formatAwkNumber(value.number, in.ofmt())
}

// awkWholeNumber is an integral value as awk writes one whatever the format says, and whether it is
// one an int64 holds. -0 is 0, which both references print and strconv would not.
func awkWholeNumber(value float64) (string, bool) {
	if value != math.Trunc(value) || value < math.MinInt64 || value >= twoToThe63 {
		return "", false
	}
	return strconv.FormatInt(int64(value), 10), true
}

// awkErrors is awk's standard error, what is on its way to standard output going first, so the two
// keep their order.
type awkErrors struct {
	io.Writer
	in *awkInterp
}

func (e awkErrors) Write(data []byte) (int, error) {
	_ = e.in.buffered.Flush()
	return e.Writer.Write(data)
}

// from is something awk reads, what is on its way out going first: a read may wait, and someone may
// be watching.
func (in *awkInterp) from(reader io.Reader) *awkRecords {
	return newAwkRecords(flushingReader{reader, in.buffered})
}
