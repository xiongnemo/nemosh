package applets

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// dd copies blocks, which is what it is for: everything else copies *files*, and dd is how a
// script takes the first 512 bytes of one, or writes into the middle of another without
// disturbing the rest.
//
// Its operands are `name=value`, not options, which is the oldest interface in Unix and the
// reason it needs its own parser. An operand this build does not know is **refused by name**
// rather than ignored -- busybox prints its usage and exits 0 for an unknown one, which
// means `dd if=x of=y bs=1M cnt=3` (a typo for `count`) copies the whole file and reports
// success.
//
// The record counts go to **stderr**, so `dd if=big.bin bs=1 count=10` can still be used in
// a pipeline. `status=none` silences them.

type ddRequest struct {
	input, output      string
	inputSize          int64
	outputSize         int64
	count, skip, seek  int64
	hasCount           bool
	notrunc, syncPad   bool
	upper, lower, swab bool
	silent, progress   bool
	flags              ddFlags
}

func newDdApplet() Applet {
	return simpleApplet{name: "dd", runContext: func(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
		request, err := parseDdOperands(args)
		if err != nil {
			return err
		}
		return request.run(ctx, ProcessViewFromContext(ctx), stdin, stdout, stderr)
	}}
}

func parseDdOperands(args []string) (ddRequest, error) {
	request := ddRequest{inputSize: 512, outputSize: 512}
	for _, argument := range args {
		name, value, found := strings.Cut(argument, "=")
		if !found {
			return request, fmt.Errorf("unrecognized operand '%s'", argument)
		}
		if err := request.apply(argument, name, value); err != nil {
			return request, err
		}
	}
	return request, nil
}

func (r *ddRequest) apply(argument, name, value string) error {
	switch name {
	case "if":
		r.input = value
		return nil
	case "of":
		r.output = value
		return nil
	case "conv":
		return r.applyConv(value)
	case "iflag", "oflag":
		return r.flags.set(name, value, name == "iflag")
	case "status":
		switch value {
		case "none":
			r.silent = true
		case "noxfer":
			// It drops a line this prints only for progress, as busybox-w32's does.
		case "progress":
			r.progress = true
		default:
			return fmt.Errorf("invalid status '%s'", value)
		}
		return nil
	}
	number, err := ddNumber(value)
	if err != nil {
		return err
	}
	// GNU's B after a count of blocks makes it one of bytes.
	inBytes := strings.HasSuffix(value, "B") && !strings.HasSuffix(value, "iB") && isDecimalDigit(value[max(len(value)-2, 0)])
	switch name {
	case "bs", "ibs", "obs":
		// busybox-w32's xatoul_range_sfx(val, 1, ULONG_MAX/2): its unsigned long is 32 bits.
		if number < 1 || number > ddMaxBlock {
			return fmt.Errorf("number %d is not in 1..%d range", number, ddMaxBlock)
		}
		if name != "obs" {
			r.inputSize = number
		}
		if name != "ibs" {
			r.outputSize = number
		}
	case "count":
		r.count, r.hasCount = number, true
		r.flags.countBytes = r.flags.countBytes || inBytes
	case "skip", "iseek":
		r.skip = number
		r.flags.skipBytes = r.flags.skipBytes || inBytes
	case "seek", "oseek":
		r.seek = number
		r.flags.seekBytes = r.flags.seekBytes || inBytes
	default:
		return fmt.Errorf("unrecognized operand '%s'", argument)
	}
	return nil
}

// ddMaxBlock is the largest block busybox-w32's dd takes.
const ddMaxBlock = 1<<31 - 1

func (r *ddRequest) applyConv(list string) error {
	for _, conversion := range strings.Split(list, ",") {
		switch conversion {
		case "notrunc":
			r.notrunc = true
		case "sync":
			r.syncPad = true
		case "ucase":
			r.upper = true
		case "lcase":
			r.lower = true
		case "swab":
			r.swab = true
		case "fsync", "fdatasync":
			r.flags.flush = true
		case "nocreat":
			r.flags.mustExist = true
		case "excl":
			r.flags.mustNot = true
		case "sparse":
			r.flags.sparse = true
		case "noerror":
			r.flags.skipErrors = true
		default:
			return fmt.Errorf("invalid conversion '%s'", conversion)
		}
	}
	if r.upper && r.lower {
		return fmt.Errorf("conv=ucase and conv=lcase cannot both be given")
	}
	if r.flags.mustExist && r.flags.mustNot {
		return fmt.Errorf("conv=excl and conv=nocreat cannot both be given")
	}
	return nil
}

// ddNumber reads a block count or size, with the suffixes dd has always taken.
//
// `b` is 512 and `c` is 1, which are dd's own and catch people who expect them to mean
// bytes and characters the other way round. A product form -- `2x512` -- is accepted because
// scripts use it for exactly that reason.
func ddNumber(text string) (int64, error) {
	total := int64(1)
	for _, factor := range strings.Split(text, "x") {
		value, err := ddOneNumber(factor)
		if err != nil {
			// The operand is named whole: `bs=x` was `invalid number ''`, the empty factor
			// either side of the x.
			return 0, fmt.Errorf("invalid number '%s'", text)
		}
		total *= value
	}
	return total, nil
}

func ddOneNumber(text string) (int64, error) {
	multipliers := [...]struct {
		suffix string
		factor int64
	}{
		{"KIB", 1 << 10}, {"MIB", 1 << 20}, {"GIB", 1 << 30}, {"TIB", 1 << 40},
		{"KB", 1000}, {"MB", 1000 * 1000}, {"GB", 1000 * 1000 * 1000}, {"TB", 1000 * 1000 * 1000 * 1000},
		{"K", 1 << 10}, {"M", 1 << 20}, {"G", 1 << 30}, {"T", 1 << 40},
		{"b", 512}, {"w", 2}, {"c", 1}, {"B", 1},
	}
	digits, factor := text, int64(1)
	for _, multiplier := range multipliers {
		// Case-sensitive for `b`, `w` and `c`, which are lower case in every dd, and
		// insensitive for the byte units, which are not.
		if multiplier.factor >= 1000 {
			if strings.HasSuffix(strings.ToUpper(text), multiplier.suffix) {
				digits, factor = text[:len(text)-len(multiplier.suffix)], multiplier.factor
				break
			}
			continue
		}
		if strings.HasSuffix(text, multiplier.suffix) {
			digits, factor = text[:len(text)-len(multiplier.suffix)], multiplier.factor
			break
		}
	}
	value, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || value < 0 {
		return 0, fmt.Errorf("invalid number '%s'", text)
	}
	return value * factor, nil
}
