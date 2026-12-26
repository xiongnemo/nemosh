package applets

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"strings"
)

// The options of gzip, bzip2 and xz and the names each has: busybox's letters, and GNU gzip's, bzip2's
// and xz-utils' besides, with their long names. `gzip --keep f`, `gzip -n9 f` and `xz -T0 f` were each
// an unknown option.

// compressFamily is a program's own letters and names.
type compressFamily struct {
	flags, valued string
	long          string
}

func compressFamilyOf(name string) compressFamily {
	switch name {
	case "bzip2", "bunzip2", "bzcat":
		return compressFamily{"cdfkt123456789zsqv", "",
			"stdout=c decompress=d compress=z keep=k force=f test=t small=s quiet=q verbose=v fast=1 best=9"}
	case "xz", "unxz", "xzcat", "lzma", "unlzma", "lzcat":
		return compressFamily{"cdfkt0123456789zelqv", "STFC",
			"stdout=c to-stdout=c decompress=d uncompress=d compress=z keep=k force=f test=t list=l extreme=e quiet=q " +
				"verbose=v threads=T suffix=S format=F check=C"}
	}
	return compressFamily{"cdfkt123456789nNrlqv", "S",
		"stdout=c to-stdout=c decompress=d uncompress=d keep=k force=f test=t list=l no-name=n name=N quiet=q " +
			"verbose=v recursive=r fast=1 best=9 suffix=S"}
}

// compressRequestOf reads a command line into what it asks for and the FILEs.
func compressRequestOf(ctx context.Context, name string, mode compressMode, args []string) (compressRequest, []string, error) {
	family := compressFamilyOf(name)
	options, paths, err := parseAppletLongOptions(ctx, args, family.long, family.flags, family.valued)
	if err != nil {
		return compressRequest{}, nil, err
	}
	request := compressRequest{
		applet:     name,
		mode:       mode,
		decompress: mode.decompress,
		toStdout:   mode.alwaysStdout || options.has('c'),
		keep:       options.has('k'),
		force:      options.has('f'),
		test:       options.has('t'),
		list:       options.has('l'),
		recursive:  options.has('r'),
		named:      options.last("nN") == 'N',
		verbose:    options.has('v'),
		quiet:      options.has('q'),
		level:      compressionLevel(options),
	}
	switch options.last("dz") {
	case 'd':
		request.decompress = true
	case 'z':
		request.decompress = false
	}
	if options.has('S') {
		suffix := options.value('S')
		if suffix == "" || strings.ContainsAny(suffix, `/\`) {
			return request, nil, fmt.Errorf("invalid suffix '%s'", suffix)
		}
		request.mode.suffixes = []string{suffix}
	}
	if err := request.xzOptions(options); err != nil {
		return request, nil, err
	}
	if request.test || request.list {
		// -t reads and discards, so it never writes and never removes.
		request.decompress, request.toStdout, request.keep = true, true, true
	}
	return request, paths, nil
}

// xzOptions is xz's own: --format, --check, and -T, which says how many threads to compress with, and
// this has one whatever it says.
func (r *compressRequest) xzOptions(options appletOptions) error {
	if options.has('F') {
		switch format := options.value('F'); format {
		case "auto":
		case "xz":
			r.mode.codec = "xz"
		case "lzma", "alone":
			r.mode.codec, r.mode.suffixes = "lzma", []string{".lzma"}
		default:
			return fmt.Errorf("%s: unknown file format type", format)
		}
	}
	if options.has('C') {
		check := options.value('C')
		if !xzCheckKnown(check) {
			return fmt.Errorf("%s: unsupported integrity check type", check)
		}
		r.check = check
	}
	if options.has('T') {
		if _, err := xatouRange(options.value('T'), 0, 16384); err != nil {
			return err
		}
	}
	return nil
}

func xzCheckKnown(name string) bool {
	switch name {
	case "none", "crc32", "crc64", "sha256":
		return true
	}
	return false
}

// compressionLevel is the last digit given, or -1.
func compressionLevel(options appletOptions) int {
	if digit := options.last("0123456789"); digit != 0 {
		return int(digit - '0')
	}
	return gzip.DefaultCompression
}

// errHasSuffix is a FILE xz has compressed already, which it passes over.
var errHasSuffix = errors.New("already compressed")
