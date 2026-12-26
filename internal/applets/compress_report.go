package applets

import (
	"bufio"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// What -v says of a file done and -l of one that is there, in each program's own words, and which files
// -r and -N mean.

// countingWriter counts what passes through it.
type countingWriter struct {
	out   io.Writer
	count int64
}

func (w *countingWriter) Write(data []byte) (int, error) {
	written, err := w.out.Write(data)
	w.count += int64(written)
	return written, err
}

// report is -v's line for one FILE: read bytes in, written out, target the file made or "" for stdout.
func (r compressRequest) report(stderr io.Writer, path, target string, read, written int64) {
	if !r.verbose || r.quiet {
		return
	}
	packed, plain := written, read
	if r.decompress {
		packed, plain = read, written
	}
	switch r.mode.codec {
	case "bzip2":
		switch {
		case r.test:
			fmt.Fprintf(stderr, "  %s: ok\n", path)
		case r.decompress:
			fmt.Fprintf(stderr, "  %s: done\n", path)
		case plain == 0 || packed == 0:
			fmt.Fprintf(stderr, "  %s: no data compressed.\n", path)
		default:
			share := float64(packed) / float64(plain)
			fmt.Fprintf(stderr, "  %s: %6.3f:1, %6.3f bits/byte, %5.2f%% saved, %d in, %d out.\n", path, 1/share, 8*share, 100*(1-share), plain, packed)
		}
	case "xz", "lzma":
		fmt.Fprintf(stderr, "%s: %s / %s = %s\n", path, xzSize(packed), xzSize(plain), xzRatio(packed, plain))
	default:
		line := fmt.Sprintf("%s:\t%s", path, gzipRatio(packed, plain))
		if r.test {
			line = path + ":\t OK"
		} else if target != "" {
			line += " -- replaced with " + target
		}
		fmt.Fprintln(stderr, line)
	}
}

// gzipRatio is GNU gzip's: what was saved, its header and trailer not counted.
func gzipRatio(packed, plain int64) string {
	if plain == 0 {
		return "  0.0%"
	}
	return fmt.Sprintf("%5.1f%%", 100*float64(plain-(packed-18))/float64(plain))
}

func xzRatio(packed, plain int64) string {
	if plain == 0 {
		return "---"
	}
	if ratio := float64(packed) / float64(plain); ratio < 10 {
		return fmt.Sprintf("%.3f", ratio)
	}
	return "---"
}

// xzSize is a size as xz says one: bytes to 9999, and then in 1024s to a decimal place.
func xzSize(size int64) string {
	if size < 10000 {
		return fmt.Sprintf("%d B", size)
	}
	value, unit := float64(size)/1024, 0
	for value > 9999.9 && unit < 3 {
		value, unit = value/1024, unit+1
	}
	return fmt.Sprintf("%.1f %s", value, [...]string{"KiB", "MiB", "GiB", "TiB"}[unit])
}

// inDirectories is the FILEs with each directory's files in its place, as -r has them: those that are
// compressed already are left out when compressing, and the rest when not.
func (r compressRequest) inDirectories(view ProcessView, paths []string) []string {
	var found []string
	for _, path := range paths {
		native, err := resolveHostPath(view, path)
		if info, statErr := os.Stat(native); err != nil || statErr != nil || !info.IsDir() {
			found = append(found, path)
			continue
		}
		_ = filepath.WalkDir(native, func(file string, entry fs.DirEntry, err error) error {
			if err != nil || !entry.Type().IsRegular() || r.suffixed(file) != r.decompress {
				return nil
			}
			if below, err := filepath.Rel(native, file); err == nil {
				found = append(found, joinOperand(path, filepath.ToSlash(below)))
			}
			return nil
		})
	}
	return found
}

func (r compressRequest) suffixed(name string) bool {
	for _, suffix := range r.mode.suffixes {
		if strings.HasSuffix(strings.ToLower(name), strings.ToLower(suffix)) {
			return true
		}
	}
	return false
}

// storedName is the name gunzip -N gives the file, the one gzip -N stored, or "" for none. Only its last
// part, since the archive's word is not to be taken for a directory.
func (r compressRequest) storedName(native string) string {
	if !r.named || !r.decompress {
		return ""
	}
	file, err := os.Open(native)
	if err != nil {
		return ""
	}
	defer file.Close()
	member, err := gzip.NewReader(bufio.NewReader(file))
	if err != nil {
		return ""
	}
	name := filepathBase(member.Name)
	if _, err := safeArchivePath(name); err != nil || name == "" {
		return ""
	}
	return name
}

// listFiles is -l: what each FILE holds, in gzip's columns or in xz's, a gzip's data read through to know
// its size.
func (r compressRequest) listFiles(ctx context.Context, paths []string, stdout, stderr io.Writer) error {
	if len(paths) == 0 {
		return errors.New("-l needs a FILE to list")
	}
	view := ProcessViewFromContext(ctx)
	heading := "         compressed        uncompressed  ratio uncompressed_name"
	line := r.gzipListing
	switch r.mode.codec {
	case "xz":
		heading, line = "Strms  Blocks   Compressed Uncompressed  Ratio  Check   Filename", xzListing
	case "lzma":
		return errors.New("-l lists .xz files alone")
	}
	failed := false
	for index, path := range paths {
		native, err := resolveHostPath(view, path)
		text := ""
		if err == nil {
			text, err = line(native, path)
		}
		if err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", r.applet, fileFault(path, err))
			failed = true
			continue
		}
		if index == 0 && !r.quiet {
			fmt.Fprintln(stdout, heading)
		}
		if _, err := fmt.Fprintln(stdout, text); err != nil {
			return err
		}
	}
	if failed {
		return ExitStatus(1)
	}
	return nil
}

func (r compressRequest) gzipListing(native, path string) (string, error) {
	file, err := os.Open(native)
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	reader, err := decompressor(r.mode.codec, file)
	if err != nil {
		return "", err
	}
	plain, err := io.Copy(io.Discard, reader)
	if err != nil {
		return "", err
	}
	name, err := r.targetName(path)
	if err != nil {
		name = path
	}
	return fmt.Sprintf("%19d %19d %s %s", info.Size(), plain, gzipRatio(info.Size(), plain), name), nil
}
