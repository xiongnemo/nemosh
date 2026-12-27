package capability

// Long option names that more than one row shares, or that a row is too long to hold.

// grepLong is GNU's long names for grep, in this order: those about a search with -r, which zgrep
// has not, then the others that take a value, then the rest.
var grepLong = []string{"include", "exclude", "exclude-dir",
	"regexp", "file", "max-count", "after-context", "before-context", "context", "binary-files",
	"color", "text", "line-buffered", "null-data", "byte-offset", "ignore-case", "invert-match", "word-regexp", "line-regexp",
	"extended-regexp", "fixed-strings", "basic-regexp", "perl-regexp", "count", "line-number", "only-matching",
	"files-with-matches", "files-without-match", "with-filename", "no-filename", "no-messages", "quiet", "silent", "recursive", "dereference-recursive"}

const (
	grepLongSearch = 3
	grepLongValued = 10
)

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

// The compressors' options, which each family's names share.

var gzipLongOptions = []string{"stdout", "to-stdout", "decompress", "uncompress", "keep", "force", "test", "list", "no-name", "name", "quiet", "verbose", "recursive", "fast", "best", "suffix"}

var bzip2LongOptions = []string{"stdout", "decompress", "compress", "keep", "force", "test", "small", "quiet", "verbose", "fast", "best"}

var xzLongOptions = []string{"stdout", "to-stdout", "decompress", "uncompress", "compress", "keep", "force", "test", "list", "extreme", "quiet", "verbose", "threads", "suffix", "format", "check"}
