package applets

import (
	"bufio"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"fmt"
	"io"
	"strings"
)

// decompressed wraps the archive stream in whatever -z, -j, -J, --lzma or -a asked for, and
// with none of them in what the data says it is.
func (r tarRequest) decompressed(input io.Reader) (io.Reader, error) {
	compressed := r.gzip
	bunzip := r.bzip2
	unxz, unlzma := r.xz, r.lzma
	if r.autoDetect {
		// -a decides from the name, which is the only information available
		// before the first byte is read.
		lowered := strings.ToLower(r.file)
		compressed = compressed || strings.HasSuffix(lowered, ".gz") || strings.HasSuffix(lowered, ".tgz")
		bunzip = bunzip || strings.HasSuffix(lowered, ".bz2") || strings.HasSuffix(lowered, ".tbz2")
		unxz = unxz || strings.HasSuffix(lowered, "xz")
		unlzma = unlzma || strings.HasSuffix(lowered, "lzma")
	}
	buffered := bufio.NewReader(input)
	if !compressed && !bunzip && !unxz && !unlzma {
		compressed, bunzip, unxz = tarCompression(buffered)
	}
	switch {
	case (r.lzw || compressed || !bunzip && !unxz && !unlzma) && startsWith(buffered, lzwMagic):
		return newLzwReader(buffered)
	case r.lzw:
		return nil, faultMagic
	case bunzip:
		return bzip2.NewReader(buffered), nil
	case unxz:
		return xzDecompressor(buffered)
	case unlzma:
		return lzmaDecompressor(buffered)
	case compressed:
		reader, err := gzip.NewReader(buffered)
		if err != nil {
			return nil, fmt.Errorf("invalid compressed data")
		}
		return reader, nil
	}
	return buffered, nil
}

// tarCompression is what an archive no option said was compressed is compressed with, read from
// its first bytes as busybox's tar reads them: gzip's magic, bzip2's or xz's. busybox does it for
// a file it can seek back in, and `tar xf a.tar.gz` with no z reads the gzip; a pipe is read the
// same way here, since nothing has to be sought. An archive that says ustar where a tar header
// does is plain, whatever its first name begins with.
func tarCompression(input *bufio.Reader) (gzipped, bzipped, xzed bool) {
	head, _ := input.Peek(512)
	if len(head) >= 262 && bytes.Equal(head[257:262], []byte("ustar")) {
		return false, false, false
	}
	return bytes.HasPrefix(head, gzipMagic), bytes.HasPrefix(head, []byte("BZh")), bytes.HasPrefix(head, xzMagic)
}

// creationCompression is what a new archive is compressed with: -z's gzip, -j's bzip2, -J's xz
// or --lzma's, or under -a what the name ends in, as busybox's tar reads it: gz, bz2, xz or
// lzma, so a .tgz is gzip as a .tar.gz is. -a looked for .gz alone, and wrote a .tgz plain.
func (r tarRequest) creationCompression() string {
	switch {
	case r.gzip:
		return "gzip"
	case r.bzip2:
		return "bzip2"
	case r.xz:
		return "xz"
	case r.lzma:
		return "lzma"
	case !r.autoDetect:
		return ""
	}
	name := strings.ToLower(r.file)
	for _, rule := range []struct{ suffix, method string }{{"gz", "gzip"}, {"bz2", "bzip2"}, {"xz", "xz"}, {"lzma", "lzma"}} {
		if strings.HasSuffix(name, rule.suffix) {
			return rule.method
		}
	}
	return ""
}
