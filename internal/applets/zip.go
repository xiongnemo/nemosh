package applets

import (
	"bufio"
	"bytes"
	"compress/flate"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// zip, Info-ZIP's, as Debian has it; busybox-w32 has unzip and no zip. `zip -r a.zip dir` says
// `  adding: NAME (deflated N%)` of each entry, (stored 0%) of a directory and of a file deflating
// would not make smaller, as Info-ZIP decides after compressing; -r goes into directories, an
// entry for each but with -D; -j keeps the names alone; -0 to -9 is the compression, 6 by default;
// -q says nothing; -x PATTERN... leaves out what its patterns match, until the next option, `*`
// crossing `/` as Info-ZIP's wildcards do. An archive's name with no extension gets `.zip`. An
// archive that is there is updated: its other entries are copied as they are, a name in it again
// is `updating:`, and the new go at its end. A NAME that matches nothing is warned of, and nothing
// to do is `Nothing to do!`, status 12. The percent is this deflate's, not zlib's. An archive named
// - is standard output, and what is said goes to stderr; a NAME of - is what standard input holds, and
// -@ reads more names from it, one a line.

type zipRun struct {
	recurse, quiet, junk, noDirs, listed bool
	level                                int
	exclude                              []string
	stdin                                io.Reader
	// messages is where each entry is said: stdout, but stderr when the archive goes there.
	stdout, stderr, messages io.Writer
	view                     ProcessView
	compressor               *flate.Writer
	packed                   bytes.Buffer
}

// zipEntry is a file or directory to add, or with input standard input, and the name it has in the
// archive.
type zipEntry struct {
	name, host string
	info       fs.FileInfo
	input      bool
}

func newZipApplet() Applet {
	return simpleApplet{name: "zip", runContext: func(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
		view := ProcessViewFromContext(ctx)
		run := &zipRun{level: flate.DefaultCompression, stdin: stdin, stdout: stdout, stderr: stderr, messages: stdout, view: view}
		archive, names, err := run.arguments(args)
		if err != nil {
			return err
		}
		if archive == "" {
			return ExitStatusMessage(16, errors.New("zip error: Invalid command arguments (nothing to select from)"))
		}
		if archive == "-" {
			if stdoutIsTerminal(stdout) {
				return ExitStatusMessage(16, errors.New("zip error: Invalid command arguments (cannot write zip file to terminal)"))
			}
			run.messages = stderr
		} else if filepath.Ext(archive) == "" {
			archive += ".zip"
		}
		if run.listed {
			for lines := bufio.NewScanner(stdin); lines.Scan(); {
				if name := lines.Text(); name != "" {
					names = append(names, name)
				}
			}
		}
		var entries []zipEntry
		for _, name := range names {
			entries = append(entries, run.collect(view, name)...)
		}
		if len(entries) == 0 {
			return ExitStatusMessage(12, fmt.Errorf("zip error: Nothing to do! (%s)", archive))
		}
		if entries, err = run.unrepeated(entries); err != nil {
			return err
		}
		if archive == "-" {
			return run.pipe(entries)
		}
		host, err := resolveHostPath(view, archive)
		if err != nil {
			return err
		}
		return run.write(host, entries)
	}}
}

// arguments reads Info-ZIP's: options anywhere, -x's patterns running to the next option, the
// first word the archive and the rest the names.
func (r *zipRun) arguments(args []string) (string, []string, error) {
	var archive string
	var names []string
	excluding := false
	for _, arg := range args {
		if len(arg) > 1 && arg[0] == '-' {
			excluding = false
			for _, letter := range arg[1:] {
				switch {
				case letter == 'r':
					r.recurse = true
				case letter == 'q':
					r.quiet = true
				case letter == 'j':
					r.junk = true
				case letter == 'D':
					r.noDirs = true
				case letter == 'x':
					excluding = true
				case letter == '@':
					r.listed = true
				case letter >= '0' && letter <= '9':
					r.level = int(letter - '0')
				default:
					return "", nil, invalidOption(byte(letter))
				}
			}
			continue
		}
		switch {
		case excluding:
			r.exclude = append(r.exclude, arg)
		case archive == "":
			archive = arg
		default:
			names = append(names, arg)
		}
	}
	return archive, names, nil
}

// collect is what one NAME adds: itself, and with -r what is under it.
func (r *zipRun) collect(view ProcessView, name string) []zipEntry {
	if name == "-" {
		return r.keep(nil, zipEntry{name: name, input: true})
	}
	host, err := resolveHostPath(view, name)
	var info fs.FileInfo
	if err == nil {
		info, err = os.Stat(host)
	}
	if err != nil {
		fmt.Fprintf(r.stderr, "zip warning: name not matched: %s\n", name)
		return nil
	}
	if !info.IsDir() || !r.recurse {
		return r.keep(nil, zipEntry{name: zipName(name, r.junk), host: host, info: info})
	}
	return r.under(nil, zipEntry{name: path.Clean(filepath.ToSlash(name)), host: host, info: info}, nil)
}

// under adds a directory and what it holds. A link is followed, as zip follows one without -y, so a
// directory it leads to is gone into, but for one above it, and a link that leads nowhere is said. The
// archive ended at a link to a directory, read as a file.
func (r *zipRun) under(entries []zipEntry, directory zipEntry, above []fs.FileInfo) []zipEntry {
	for _, ancestor := range above {
		if os.SameFile(ancestor, directory.info) {
			return entries
		}
	}
	entries = r.keep(entries, zipEntry{name: zipName(directory.name, r.junk), host: directory.host, info: directory.info})
	children, _ := os.ReadDir(directory.host)
	for _, child := range children {
		entry := zipEntry{name: path.Join(directory.name, child.Name()), host: filepath.Join(directory.host, child.Name())}
		var err error
		if entry.info, err = os.Stat(entry.host); err != nil {
			fmt.Fprintf(r.stderr, "zip warning: name not matched: %s\n", entry.name)
			continue
		}
		if entry.info.IsDir() {
			entries = r.under(entries, entry, append(above[:len(above):len(above)], directory.info))
			continue
		}
		entries = r.keep(entries, zipEntry{name: zipName(entry.name, r.junk), host: entry.host, info: entry.info})
	}
	return entries
}

// keep adds entry to entries unless it is a directory -D or -j leaves out, or -x excludes it.
func (r *zipRun) keep(entries []zipEntry, entry zipEntry) []zipEntry {
	if !entry.input && entry.info.IsDir() {
		if r.noDirs || r.junk {
			return entries
		}
		entry.name = strings.TrimSuffix(entry.name, "/") + "/"
	}
	for _, pattern := range r.exclude {
		if matcher, err := compileFindPathPattern(pattern); err == nil && matcher.MatchString(entry.name) {
			return entries
		}
	}
	return append(entries, entry)
}

// zipName is a path as an archive names it: slashes, no drive, no leading slash or ./, and with -j
// the last component alone.
func zipName(name string, junk bool) string {
	name = filepath.ToSlash(name)
	if len(name) >= 2 && name[1] == ':' {
		name = name[2:]
	}
	name = strings.TrimLeft(path.Clean(name), "/")
	if junk {
		name = path.Base(name)
	}
	return strings.TrimPrefix(name, "./")
}
