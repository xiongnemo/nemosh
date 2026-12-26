package capability

// checksumOptions is the help for the checksum family's options, busybox's letters and GNU's long
// names, one table for md5sum, sha1sum, sha256sum, sha384sum, sha512sum and sha3sum, which
// share one implementation. extra is pairs of an option and its gloss, sha3sum's -a.
func checksumOptions(extra ...string) map[string]string {
	options := map[string]string{
		"b":              "read in binary mode, and mark it with a * in the output",
		"c":              "read the operands as lists of digests and check them",
		"s":              "with -c, print nothing and say only by the status",
		"t":              "read in text mode, which is the default",
		"w":              "with -c, warn about lines that are not a digest",
		"binary":         "the same as -b",
		"check":          "the same as -c",
		"status":         "the same as -s",
		"text":           "the same as -t",
		"warn":           "the same as -w",
		"quiet":          "with -c, leave out the OK lines, as GNU's does",
		"ignore-missing": "with -c, pass over a file that is not there, as GNU's does; a list in which nothing was verified fails",
		"strict":         "with -c, fail a list with a line that is not a digest, which is done anyway",
	}
	for index := 0; index+1 < len(extra); index += 2 {
		options[extra[index]] = extra[index+1]
	}
	return options
}
