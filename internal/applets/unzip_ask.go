package applets

import (
	"archive/zip"
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

// askReplace is unzip's question about a file that is there, with neither -o nor -n: `replace NAME?
// [y]es, [n]o, [A]ll, [N]one, [r]ename: `, on stdout and answered on stdin, as busybox asks it. A and N
// answer for the rest too. It answers whether to write the file and, for r, under what name.
//
// With nothing left to read, N is the answer, as Info-ZIP takes it, so that a script with no one to
// ask loses nothing; busybox ends there. Such a file was left alone and said to be, with no question.
func (r *unzipRequest) askReplace(name string, stdout io.Writer) (string, bool) {
	for {
		fmt.Fprintf(stdout, "replace %s? [y]es, [n]o, [A]ll, [N]one, [r]ename: ", name)
		answer, ok := readAnswerLine(r.stdin)
		if !ok {
			fmt.Fprintln(stdout, "\n(EOF or read error, treating as \"[N]one\" ...)")
			r.overwrite = 'n'
			return "", false
		}
		switch {
		case strings.HasPrefix(answer, "A"):
			r.overwrite = 'o'
			return "", true
		case strings.HasPrefix(answer, "y"):
			return "", true
		case strings.HasPrefix(answer, "n"):
			return "", false
		case strings.HasPrefix(answer, "N"):
			r.overwrite = 'n'
			return "", false
		case strings.HasPrefix(answer, "r"):
			fmt.Fprint(stdout, "new name: ")
			renamed, ok := readAnswerLine(r.stdin)
			if !ok || renamed == "" {
				return "", false
			}
			return renamed, true
		}
		fmt.Fprintf(stdout, "error: invalid response [%s]\n", answer)
	}
}

// readAnswerLine reads one line a byte at a time, so the next question finds the next line there.
func readAnswerLine(stdin io.Reader) (string, bool) {
	var line []byte
	one := make([]byte, 1)
	for stdin != nil {
		n, err := stdin.Read(one)
		if n == 0 {
			if err != nil {
				break
			}
			continue
		}
		if one[0] == '\n' {
			return strings.TrimSuffix(string(line), "\r"), true
		}
		line = append(line, one[0])
	}
	return string(line), len(line) > 0
}

// extractRenamed writes an entry under a name the user gave, held to what an entry's own name is.
func (r *unzipRequest) extractRenamed(entry *zip.File, renamed string, stdout, stderr io.Writer) error {
	safe, err := safeArchivePath(renamed)
	if err != nil {
		return err
	}
	return r.extractFile(entry, filepath.Join(r.root, filepath.FromSlash(safe)), safe, stdout, stderr)
}
