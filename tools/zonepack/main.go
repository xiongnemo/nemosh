// Zonepack writes internal/timezone/zones.bin, every zone of the IANA database as Go carries it in
// lib/time/zoneinfo.zip, in a form a seventh of the size: each zone's data once, however many names
// it has, and the whole compressed. Run it with a newer Go for a newer database:
//
//	go run ./tools/zonepack
//
// The file is a deflate stream of lines, `NAME SIZE` for a zone whose data follows and `NAME =OTHER`
// for one that is another's, a blank line, and the data of each of the first kind in turn.
package main

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

func main() {
	if err := pack(filepath.Join(runtime.GOROOT(), "lib", "time", "zoneinfo.zip"), filepath.Join("internal", "timezone", "zones.bin")); err != nil {
		fmt.Fprintln(os.Stderr, "zonepack:", err)
		os.Exit(1)
	}
}

func pack(from, to string) error {
	archive, err := zip.OpenReader(from)
	if err != nil {
		return err
	}
	defer archive.Close()
	sort.Slice(archive.File, func(i, j int) bool { return archive.File[i].Name < archive.File[j].Name })
	first := map[string]string{}
	var list, data bytes.Buffer
	for _, file := range archive.File {
		if strings.HasSuffix(file.Name, "/") {
			continue
		}
		zone, err := read(file)
		if err != nil {
			return err
		}
		if name, seen := first[string(zone)]; seen {
			fmt.Fprintf(&list, "%s =%s\n", file.Name, name)
			continue
		}
		first[string(zone)] = file.Name
		fmt.Fprintf(&list, "%s %d\n", file.Name, len(zone))
		data.Write(zone)
	}
	list.WriteByte('\n')
	var packed bytes.Buffer
	writer, err := flate.NewWriter(&packed, flate.BestCompression)
	if err != nil {
		return err
	}
	for _, part := range []*bytes.Buffer{&list, &data} {
		if _, err := writer.Write(part.Bytes()); err != nil {
			return err
		}
	}
	if err := writer.Close(); err != nil {
		return err
	}
	fmt.Printf("%d zones, %d of them once, in %d bytes\n", bytes.Count(list.Bytes(), []byte("\n"))-1, len(first), packed.Len())
	return os.WriteFile(to, packed.Bytes(), 0o644)
}

func read(file *zip.File) ([]byte, error) {
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(reader)
}
