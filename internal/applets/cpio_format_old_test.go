package applets_test

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Debian's cpio wrote these over a, b, d and d/c, of 2020-01-02 03:04:05 UTC: the old binary format it
// writes when it is not told one, and odc.
var debianCpios = map[string]string{
	"bin": "H4sIAAAAAAACAzteyMRwT2NJ4wvmF8yMDAwMvHFLY5mANCtDIkNGak5OPsNxoIr7WFQwMyQx5KekgOUfaLx1RJdnYIDIPUTTywKkORhS9JMZDI2MTUzNzC2OFzLAASOU5gaTIUGOnj6uQYqKigyjgCYAAHYpHTEAAgAA",
	"odc": "H4sIAAAAAAACA7WOOwrCUBBFZytvBd7521pYCFbBDahPsAhk/50+1BCiCAY8A/O5xWGQaNUQE1MNBsIM4HS8elueQwMqHmGPXDDiR7pe+n7AXJmLlXqioda58G4ypPsCISq92fi392x0MerqTCxqHrmeeL/Dn1OdHIdus9tvu1IK/ZkbFT74JgACAAA=",
}

func debianCpio(t *testing.T, format string) []byte {
	t.Helper()
	packed, err := base64.StdEncoding.DecodeString(debianCpios[format])
	if err != nil {
		t.Fatal(err)
	}
	reader, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		t.Fatal(err)
	}
	archive, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return archive
}

// swapped is a binary archive as a machine of the other byte order writes it: its headers' halves
// turned about, and its names and data as they are.
func swapped(archive []byte) []byte {
	turned := bytes.Clone(archive)
	for at := 0; at+26 <= len(turned) && turned[at] == 0xc7 && turned[at+1] == 0x71; {
		name := int(turned[at+20]) | int(turned[at+21])<<8
		size := int(turned[at+24]) | int(turned[at+25])<<8
		for half := at; half < at+26; half += 2 {
			turned[half], turned[half+1] = turned[half+1], turned[half]
		}
		at += 26 + name + name%2 + size + size%2
	}
	return turned
}

func TestCpio_readsTheOlderFormats(t *testing.T) {
	for name, archive := range map[string][]byte{"bin": debianCpio(t, "bin"), "bin, big-endian": swapped(debianCpio(t, "bin")), "odc": debianCpio(t, "odc")} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "x.cpio"), archive, 0o600); err != nil {
				t.Fatal(err)
			}
			if out, _, err := runSmall(t, root, "", "cpio", "-t", "-F", "x.cpio"); err != nil || out != "a\nb\nd\nd/c\n" {
				t.Fatalf("listed %q, %v", out, err)
			}
			if _, stderr, err := runSmall(t, root, "", "cpio", "-idm", "--quiet", "-F", "x.cpio"); err != nil || stderr != "" {
				t.Fatalf("extracting: %q, %v", stderr, err)
			}
			for file, want := range map[string]string{"a": "hello", "b": "odd", "d/c": "12345678"} {
				got, err := os.ReadFile(filepath.Join(root, file))
				if err != nil || string(got) != want {
					t.Errorf("%s holds %q, %v; want %q", file, got, err, want)
				}
			}
			info, err := os.Stat(filepath.Join(root, "a"))
			if err != nil || !info.ModTime().Equal(time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)) {
				t.Errorf("a's time is %v, %v", info.ModTime(), err)
			}
		})
	}
}

// -H odc is written as Debian's is, but for the device and serial numbers and the owner.
func TestCpio_writesOdc(t *testing.T) {
	root := t.TempDir()
	when := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, file := range []string{"a", "b"} {
		text := map[string]string{"a": "hello", "b": "odd"}[file]
		if err := os.WriteFile(filepath.Join(root, file), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(filepath.Join(root, file), when, when); err != nil {
			t.Fatal(err)
		}
	}
	out, _, err := runSmall(t, root, "a\nb\n", "cpio", "-o", "-H", "odc")
	if err != nil {
		t.Fatal(err)
	}
	theirs := string(debianCpio(t, "odc"))
	// From the time on: mtime, the name's length, the size, the name and the data.
	want := theirs[48 : 76+2+5]
	if len(out) < 83 || out[:6] != "070707" || out[48:83] != want || !strings.Contains(out, "TRAILER!!!\x00") {
		t.Fatalf("wrote %q, want %q from its time on", out, want)
	}
	if listed, _, err := runSmall(t, root, out, "cpio", "-t"); err != nil || listed != "a\nb\n" {
		t.Fatalf("read back %q, %v", listed, err)
	}
}
