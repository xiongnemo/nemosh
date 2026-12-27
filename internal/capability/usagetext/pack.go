// Package usagetext is the words of every command's help: what each is for, what each option does,
// the names of their arguments. No binary links it. `go run ./tools/usagepack` writes them to
// internal/capability/usage.bin, which the shell reads, and a test here fails until it has been run.
//
// What the words say is held to what the commands accept by internal/capability's usage_test.go.
package usagetext

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/xiongnemo/nemosh/internal/capability"
)

// Usage is one command's.
type Usage = capability.Usage

// Text is every command's words as usage.bin holds them before they are deflated; see
// internal/capability/usage_packed.go for the form.
func Text() (string, error) {
	var text strings.Builder
	said := map[string]bool{}
	for _, table := range []map[string]Usage{appletUsageText(), appletUsageTextMore(), appletUsageTextCompress(),
		appletUsageTextSystem(), appletUsageTextDebian(), usageTextBuiltins()} {
		for _, name := range slices.Sorted(maps.Keys(table)) {
			if said[name] {
				return "", fmt.Errorf("%s is said twice", name)
			}
			said[name] = true
			lines := entryLines(name, table[name])
			for _, line := range lines {
				if strings.ContainsAny(line, "\n\x00\x01") || strings.Count(line, "\t") > 1 {
					return "", fmt.Errorf("%s: %q holds what separates one thing from the next", name, line)
				}
			}
			if text.Len() > 0 {
				text.WriteByte(0)
			}
			text.WriteString(strings.Join(lines, "\n"))
		}
	}
	text.WriteByte(1)
	for _, table := range [][]placeholderRow{valuePlaceholderTable[:], valuePlaceholderTableProcps[:], compressPlaceholders[:]} {
		for _, row := range table {
			text.WriteString("\n" + row.key + "\t" + row.name)
		}
	}
	return text.String(), nil
}

func entryLines(name string, usage Usage) []string {
	lines := []string{name, usage.Summary, usage.Operands}
	for _, option := range slices.Sorted(maps.Keys(usage.Options)) {
		lines = append(lines, option+"\t"+usage.Options[option])
	}
	for _, note := range usage.Notes {
		lines = append(lines, "\t"+note)
	}
	return lines
}

// Pack is Text as usage.bin holds it.
func Pack() ([]byte, error) {
	text, err := Text()
	if err != nil {
		return nil, err
	}
	var packed bytes.Buffer
	packed.Write(binary.LittleEndian.AppendUint32(nil, uint32(len(text))))
	writer, err := flate.NewWriter(&packed, flate.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := writer.Write([]byte(text)); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return packed.Bytes(), nil
}
