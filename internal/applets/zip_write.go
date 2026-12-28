package applets

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Writing what zip.go gathered: into an archive on disk, which is updated, or to standard output.

// unrepeated is entries with a file named twice in once, and an error for two files that would have
// one name, as -j can make them, both as Info-ZIP has it. The archive held the name twice, and what
// extracted it left the last.
func (r *zipRun) unrepeated(entries []zipEntry) ([]zipEntry, error) {
	hosts := make(map[string]string, len(entries))
	kept := entries[:0]
	for _, entry := range entries {
		host, again := hosts[entry.name]
		if !again {
			hosts[entry.name] = entry.host
			kept = append(kept, entry)
		} else if !strings.EqualFold(host, entry.host) {
			fmt.Fprintf(r.stderr, "zip warning: name in zip file repeated: %s, for %s and %s\n", entry.name, host, entry.host)
			return nil, ExitStatusMessage(16, errors.New("zip error: Invalid command arguments (cannot repeat names in zip file)"))
		}
	}
	return kept, nil
}

// errZipUnread is a file that could not be read, which has been said: the archive goes on without it,
// and zip ends with Info-ZIP's status for one.
var errZipUnread = ExitStatus(18)

// pipe writes the archive to standard output, which nothing is there in to update.
func (r *zipRun) pipe(entries []zipEntry) error {
	writer := zip.NewWriter(r.stdout)
	var unread error
	for _, entry := range entries {
		if err := r.add(writer, entry, "  adding: "); err == errZipUnread {
			unread = err
		} else if err != nil {
			return err
		}
	}
	return errors.Join(unread, writer.Close())
}

// write writes the archive afresh beside it and puts it in its place: what was there copied as it
// was, but the names given again, which are written in their places, and the new after. One given
// again that cannot be read stays as it was.
func (r *zipRun) write(archive string, entries []zipEntry) error {
	pending := make(map[string]zipEntry, len(entries))
	for _, entry := range entries {
		pending[entry.name] = entry
	}
	temporary, err := os.CreateTemp(filepath.Dir(archive), "zi*")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	// Windows removes no file that is open; closed twice, it says so to nobody.
	defer temporary.Close()
	writer := zip.NewWriter(temporary)
	var unread error
	if existing, err := zip.OpenReader(archive); err == nil {
		for _, file := range existing.File {
			entry, replaced := pending[file.Name]
			if !replaced {
				err = writer.Copy(file)
			} else {
				delete(pending, file.Name)
				if err = r.add(writer, entry, "updating: "); err == errZipUnread {
					unread, err = err, writer.Copy(file)
				}
			}
			if err != nil {
				existing.Close()
				return err
			}
		}
		existing.Close()
	}
	for _, entry := range entries {
		if _, waiting := pending[entry.name]; waiting {
			if err := r.add(writer, entry, "  adding: "); err == errZipUnread {
				unread = err
			} else if err != nil {
				return err
			}
		}
	}
	if err := writer.Close(); err != nil {
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return errors.Join(os.Rename(temporary.Name(), archive), unread)
}

// add writes one entry, deflated unless -0 says not or deflating makes it no smaller, and says so.
func (r *zipRun) add(writer *zip.Writer, entry zipEntry, verb string) error {
	header, mode, data, err := r.read(entry)
	if err != nil {
		return err
	}
	header.Name, header.Method = entry.name, zip.Store
	header.SetMode(mode)
	// Written as compressed already, rather than compressed a second time by the writer.
	stored := data
	if r.level != 0 && len(data) > 0 {
		if packed := r.deflate(data); len(packed) < len(data) {
			header.Method, stored = zip.Deflate, packed
		}
	}
	header.CRC32, header.UncompressedSize64, header.CompressedSize64 = crc32.ChecksumIEEE(data), uint64(len(data)), uint64(len(stored))
	out, err := writer.CreateRaw(header)
	if err != nil {
		return err
	}
	if _, err := out.Write(stored); err != nil {
		return err
	}
	if !r.quiet {
		if header.Method == zip.Deflate {
			percent := 100 - (len(stored)*100+len(data)/2)/len(data)
			fmt.Fprintf(r.messages, "%s%s (deflated %d%%)\n", verb, entry.name, percent)
		} else {
			fmt.Fprintf(r.messages, "%s%s (stored 0%%)\n", verb, entry.name)
		}
	}
	return nil
}

// read is an entry's header but for its name and sizes, its mode, and what it holds: a pipe's mode
// and this moment for standard input.
func (r *zipRun) read(entry zipEntry) (*zip.FileHeader, fs.FileMode, []byte, error) {
	if entry.input {
		data, err := io.ReadAll(r.stdin)
		return &zip.FileHeader{Modified: time.Now()}, 0o600, data, err
	}
	header, err := zip.FileInfoHeader(entry.info)
	var data []byte
	if err == nil && !entry.info.IsDir() {
		if data, err = os.ReadFile(entry.host); err != nil {
			fmt.Fprintf(r.stderr, "zip warning: could not open for reading: %s\n", entry.name)
			err = errZipUnread
		}
	}
	if err != nil {
		return nil, 0, nil, err
	}
	return header, entry.info.Mode().Type() | fs.FileMode(storedMode(r.view, entry.host, entry.info, bytes.NewReader(data))), data, nil
}

// deflate is data compressed, good until the next call. One compressor does for the archive: one
// made for each file was a megabyte apiece.
func (r *zipRun) deflate(data []byte) []byte {
	r.packed.Reset()
	if r.compressor == nil {
		r.compressor, _ = flate.NewWriter(&r.packed, r.level)
	} else {
		r.compressor.Reset(&r.packed)
	}
	r.compressor.Write(data)
	r.compressor.Close()
	return r.packed.Bytes()
}
