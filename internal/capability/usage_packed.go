package capability

import (
	"compress/flate"
	_ "embed"
	"encoding/binary"
	"io"
	"strings"
	"sync"
)

// The words of every command's help are in usage.bin, which `go run ./tools/usagepack` writes from
// the tables in usagetext; edit those and run it. As map literals they were 130 KB of code that
// built them, the runtime's tables about that code, and 140 KB of text, 316 KB together, for
// what only --help, help, man and a Tab that says what an option does ever read. This is 45 KB, and
// nothing until one of those asks.
//
// The file is the text's length, four bytes, and the text, deflated: an entry for each command, a
// NUL after each -- its name, its summary and its operands on a line each, then a line for each
// option, `-a`'s gloss as "a TAB gloss", and for each note, "TAB note" -- and after a \x01, a line
// for each option that takes a value, "sortk TAB KEYDEF".
//
//go:embed usage.bin
var packedUsage string

type usageWords struct {
	// entries is each command's lines after its name.
	entries map[string]string
	// placeholders is a newline before every line, the first too, so that one is found by its start.
	placeholders string
}

var usageTables = sync.OnceValue(func() usageWords {
	text := make([]byte, binary.LittleEndian.Uint32([]byte(packedUsage[:4])))
	if _, err := io.ReadFull(flate.NewReader(strings.NewReader(packedUsage[4:])), text); err != nil {
		return usageWords{}
	}
	commands, placeholders, _ := strings.Cut(string(text), "\x01")
	words := usageWords{entries: make(map[string]string, strings.Count(commands, "\x00")), placeholders: placeholders}
	for entry := range strings.SplitSeq(commands, "\x00") {
		name, lines, _ := strings.Cut(entry, "\n")
		words.entries[name] = lines
	}
	return words
})

// usageOf is what the help of one command says beyond its option letters.
func usageOf(name string) (Usage, bool) {
	lines, ok := usageTables().entries[name]
	if !ok || name == "" {
		return Usage{}, false
	}
	usage := Usage{Options: map[string]string{}}
	usage.Summary, lines, _ = strings.Cut(lines, "\n")
	usage.Operands, lines, _ = strings.Cut(lines, "\n")
	for line := range strings.SplitSeq(lines, "\n") {
		option, words, tabbed := strings.Cut(line, "\t")
		switch {
		case !tabbed:
		case option == "":
			usage.Notes = append(usage.Notes, words)
		default:
			usage.Options[option] = words
		}
	}
	return usage, true
}

// summaryOf is the one line of a command's help that says what it does, or "".
func summaryOf(name string) string {
	summary, _, _ := strings.Cut(usageTables().entries[name], "\n")
	return summary
}

// glossOf is what a command's help says of one option, given without its dashes, or "".
func glossOf(name, option string) string {
	if option == "" {
		return ""
	}
	return lineOf(usageTables().entries[name], option)
}

// valuePlaceholders is the name of an option's argument, KEYDEF for "sortk", if it has one.
func valuePlaceholders(key string) (string, bool) {
	name := lineOf(usageTables().placeholders, key)
	return name, name != ""
}

// lineOf is what follows key and a TAB on the line that begins with them, or "".
func lineOf(lines, key string) string {
	_, rest, _ := strings.Cut(lines, "\n"+key+"\t")
	words, _, _ := strings.Cut(rest, "\n")
	return words
}
