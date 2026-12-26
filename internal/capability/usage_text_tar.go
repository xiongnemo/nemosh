package capability

// tar's long options, those that take a value first.

const tarLongValued = 13

var tarLongOptions = []string{
	"directory", "file", "files-from", "exclude-from", "exclude", "strip-components",
	"sort", "format", "owner", "group", "mtime", "transform", "xform",
	"list", "extract", "get", "create", "append", "update", "to-stdout", "no-same-owner", "verbose",
	"keep-old", "keep-old-files", "skip-old-files", "keep-newer-files", "dereference",
	"gzip", "gunzip", "ungzip", "bzip2", "xz", "lzma", "compress", "uncompress", "auto-compress",
	"touch", "no-recursion", "overwrite", "remove-files", "null", "wildcards", "no-anchored", "exclude-vcs",
	"numeric-owner", "clamp-mtime", "preserve-permissions", "same-permissions", "no-same-permissions",
	"no-acls", "no-selinux", "no-xattrs",
}

func tarUsage() Usage {
	return Usage{Summary: "Create, list, extract or add to a tar archive.", Operands: "[FILE]...", Options: map[string]string{
		"c": "create", "create": "the same as -c",
		"t": "list", "list": "the same as -t",
		"x": "extract", "extract": "the same as -x", "get": "the same as -x",
		"r": "add to the end of an archive that is not compressed", "append": "the same as -r",
		"u": "add what is newer than the archive's own copy", "update": "the same as -u",
		"f": "the archive, or - for stdin", "file": "the same as -f",
		"C": "change to this directory first", "directory": "the same as -C",
		"v": "name each entry; twice, or with -t, in the long form", "verbose": "the same as -v",
		"z": "through gzip", "gzip": "the same as -z", "gunzip": "the same as -z", "ungzip": "the same as -z",
		"j": "through bzip2", "bzip2": "the same as -j",
		"J": "through xz", "xz": "the same as -J", "lzma": "through lzma",
		"Z": "with -t or -x, through uncompress: a .tar.Z", "compress": "the same as -Z", "uncompress": "the same as -Z",
		"a": "choose the compression from the archive name", "auto-compress": "the same as -a",
		"O": "extract to stdout", "to-stdout": "the same as -O",
		"p": "restore each file's mode, which is done without it", "preserve-permissions": "the same as -p",
		"same-permissions": "the same as -p", "no-same-permissions": "accepted",
		"k": "keep a file that is there: extracting stops at it", "keep-old": "the same as -k", "keep-old-files": "the same as -k",
		"skip-old-files":   "keep a file that is there and go on",
		"keep-newer-files": "keep a file that is there and no older than the archive's",
		"overwrite":        "write into a file that is there rather than replacing it",
		"m":                "leave modification times as extracting makes them", "touch": "the same as -m",
		"o": "accepted: no owner is restored", "no-same-owner": "the same as -o",
		"no-acls": "accepted: none is stored", "no-selinux": "accepted, the same", "no-xattrs": "accepted, the same",
		"h": "store what a symbolic link points at, not the link", "dereference": "the same as -h",
		"T": "the names, one a line, from this file, or - for stdin", "files-from": "the same as -T",
		"null": "the names -T reads end in a NUL, as find -print0 writes them",
		"X":    "leave out what this file's patterns match, one a line", "exclude-from": "the same as -X",
		"exclude":          "leave out what this pattern matches",
		"exclude-vcs":      "leave out what git, svn, hg and their kin keep their own in",
		"wildcards":        "with -t or -x, a FILE is GNU's pattern: a * crosses a /",
		"no-anchored":      "with -t or -x, a FILE may match from any / on",
		"strip-components": "take this many leading components off each name extracted",
		"transform":        "change each name by sed's s command, s,^,name-1.0/,", "xform": "the same as --transform",
		"no-recursion": "store a directory without what is in it",
		"remove-files": "remove what was stored, once the archive is whole",
		"sort":         "name or none: a directory is read in the order of its names either way",
		"format":       "the header written: ustar, pax or gnu",
		"owner":        "store this owner, NAME, NAME:ID or ID", "group": "store this group, the same way",
		"numeric-owner": "store, or list, owners by number alone",
		"mtime":         "store this time, a date or a file whose time it is, written with its / or ./",
		"clamp-mtime":   "with --mtime, only in place of a later one",
	}, Notes: []string{
		"Listing and extracting take the FILEs named and what is under them, each a pattern; one that took nothing is said, and the status is 1.",
		"An archive names its own destinations, so extraction treats every entry as untrusted: a name that escapes the root, is absolute or drive-qualified, contains a backslash, is a Windows reserved device name, or collides case-insensitively with an earlier entry is skipped with the reason. Listing does not check, because listing is how a suspicious archive is inspected.",
	}}
}
