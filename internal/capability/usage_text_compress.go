package capability

import (
	"maps"
	"strconv"
)

// The compressors' options, which each family's names share.

var gzipLongOptions = []string{"stdout", "to-stdout", "decompress", "uncompress", "keep", "force", "test", "list", "no-name", "name", "quiet", "verbose", "recursive", "fast", "best", "suffix"}

var bzip2LongOptions = []string{"stdout", "decompress", "compress", "keep", "force", "test", "small", "quiet", "verbose", "fast", "best"}

var xzLongOptions = []string{"stdout", "to-stdout", "decompress", "uncompress", "compress", "keep", "force", "test", "list", "extreme", "quiet", "verbose", "threads", "suffix", "format", "check"}

// compressOptions is what every family has, with levels from least to 9, and its own besides.
func compressOptions(least int, own map[string]string) map[string]string {
	options := map[string]string{
		"c": "write to stdout and leave the file alone", "stdout": "the same as -c",
		"d": "decompress", "decompress": "the same as -d",
		"f": "overwrite an existing companion file", "force": "the same as -f",
		"k": "keep the input file", "keep": "the same as -k",
		"t": "test integrity without writing anything", "test": "the same as -t",
		"q": "say nothing of what is passed over", "quiet": "the same as -q",
		"v": "say what each file came to", "verbose": "the same as -v",
	}
	for level := least; level <= 9; level++ {
		options[strconv.Itoa(level)] = "level " + strconv.Itoa(level)
	}
	maps.Copy(options, own)
	return options
}

func gzipOptions() map[string]string {
	return compressOptions(1, map[string]string{
		"to-stdout": "the same as -c", "uncompress": "the same as -d", "fast": "the same as -1", "best": "the same as -9",
		"6": "level 6, the default", "l": "list what each file holds", "list": "the same as -l",
		"n": "store and restore no name, which is what is done without it", "no-name": "the same as -n",
		"N": "store the name and the time, or restore them", "name": "the same as -N",
		"r": "take every file in a directory", "recursive": "the same as -r",
		"S": "use this suffix rather than .gz", "suffix": "the same as -S",
	})
}

func bzip2Options() map[string]string {
	return compressOptions(1, map[string]string{
		"fast": "the same as -1", "best": "the same as -9", "9": "level 9, the default",
		"z": "compress", "compress": "the same as -z", "s": "taken: no less memory is used for it", "small": "the same as -s",
	})
}

func xzOptions() map[string]string {
	return compressOptions(0, map[string]string{
		"to-stdout": "the same as -c", "uncompress": "the same as -d", "6": "level 6, the default",
		"z": "compress", "compress": "the same as -z", "e": "taken, and changes nothing", "extreme": "the same as -e",
		"l": "list what each .xz file holds", "list": "the same as -l",
		"T": "taken: one thread compresses, whatever it says", "threads": "the same as -T",
		"S": "use this suffix rather than .xz", "suffix": "the same as -S",
		"F": "the format, xz or lzma", "format": "the same as -F",
		"C": "the integrity check, none, crc32, crc64 or sha256", "check": "the same as -C",
	})
}

func appletUsageTextCompress() map[string]Usage {
	replaces := "Each FILE is replaced by the other, which has its time; - is stdin, and with no FILE it is a filter."
	usage := map[string]Usage{
		"gzip":       {Summary: "Compress files with gzip.", Options: gzipOptions(), Notes: []string{replaces}},
		"gunzip":     {Summary: "Decompress gzip files, and .Z ones.", Options: gzipOptions(), Notes: []string{replaces}},
		"uncompress": {Summary: "Decompress .Z files, and gzip ones.", Options: gzipOptions(), Notes: []string{replaces, "Nothing here writes a .Z."}},
		"zcat":       {Summary: "Decompress gzip, .Z, bzip2 and xz files to stdout.", Options: gzipOptions(), Notes: []string{"The data's first bytes say what compressed it, whatever the name."}},
		"bzip2":      {Summary: "Compress files with bzip2.", Options: bzip2Options(), Notes: []string{replaces}},
		"bunzip2":    {Summary: "Decompress bzip2 files.", Options: bzip2Options(), Notes: []string{replaces}},
		"bzcat":      {Summary: "Decompress bzip2 files to stdout.", Options: bzip2Options()},
		"xz":         {Summary: "Compress files with xz.", Options: xzOptions(), Notes: []string{replaces, "A level is how far back it looks, 256 KB at 0 and 64 MB at 9."}},
		"unxz":       {Summary: "Decompress xz files.", Options: xzOptions(), Notes: []string{replaces}},
		"xzcat":      {Summary: "Decompress xz files to stdout.", Options: xzOptions()},
		"lzma":       {Summary: "Compress files with lzma, xz's older format.", Options: xzOptions(), Notes: []string{replaces}},
		"unlzma":     {Summary: "Decompress lzma files.", Options: xzOptions(), Notes: []string{replaces}},
		"lzcat":      {Summary: "Decompress lzma files to stdout.", Options: xzOptions()},
	}
	for name, text := range usage {
		text.Operands = "[FILE]..."
		usage[name] = text
	}
	return usage
}
