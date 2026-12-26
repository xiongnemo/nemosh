package applets

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/xiongnemo/nemosh/internal/osrand"
)

// What `mktemp` gets wrong is worth stating, because three of the four defects were silent.
//
//   - `mktemp fooXXXXXX` created the file in the *temporary directory*. Both references
//     create it in the current one: a template without a directory part is a relative path,
//     and only `-t`, `-p` or no template at all reaches for $TMPDIR. A script doing
//     `f=$(mktemp out.XXXXXX)` got a file somewhere else entirely and no indication of it.
//   - `mktemp noxes` and `mktemp aXXX` both succeeded, inventing a suffix from nothing. The
//     template's X run was never read, only trimmed.
//   - the replacement was Go's, so `fooXXXXXX` -- six X -- came back as `foo3524066703`,
//     ten digits. The count is part of the template.
//   - `-t` and `-p DIR` were refused outright, and busybox-w32 has both.
//
// The X rule here is GNU's, not busybox's, and that is the one deliberate divergence from the
// primary reference: busybox demands the template *end* with exactly `XXXXXX` and refuses
// `aXXX`, while GNU and uutils want at least three. GNU's rule accepts everything busybox
// accepts, so no script that works against the reference fails here, and the reverse choice
// would have broken GNU-written scripts for nothing. busybox's diagnostic is not copied
// either -- it reads `mktemp: : Invalid argument`, naming no operand at all.

const (
	// temporaryNameAttempts bounds the retry when a generated name is taken. os.CreateTemp
	// uses 10000 for the same reason; a bound matters because a full directory would
	// otherwise spin.
	temporaryNameAttempts = 10000
	// leastTemplateXs is GNU's minimum. Fewer is a diagnostic, not a name.
	leastTemplateXs       = 3
	temporaryNameAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
)

// temporaryTemplate is a template split into the parts that decide the name.
type temporaryTemplate struct {
	// directory is the operand's own spelling, which is what the answer is built from:
	// both references print the path the template asked for rather than a resolved one,
	// so `mktemp fooXXXXXX` answers `fooa1b2c3` and not an absolute path.
	directory string
	// hostDirectory is where the name is really created. It is not always the same
	// place: `cd` in this shell moves the shell's view of the working directory and not
	// the process's, so creating a relative name without resolving it first put the file
	// wherever the process happened to be. Measured -- in the corpus sandbox the file
	// landed outside the case's own directory and the case could not find it.
	hostDirectory string
	prefix        string
	suffix        string
	// count is how many X the template asked for, and therefore how many random
	// characters replace them.
	count int
}

// parseTemporaryTemplate splits a template at its X run, which is GNU's: the suffix is GNU's
// --suffix when given, and otherwise whatever follows the template's last X, so `aXXXXXX.txt`
// names a suffix of .txt. busybox refuses that template outright. This said GNU accepted a suffix
// only with --suffix, and refused it too; measured on Debian's coreutils 9.7, GNU takes it
// without, and taking it refuses nothing busybox takes. A suffix with a directory in it is
// refused, `aXXX/b` among them.
func parseTemporaryTemplate(template string, suffix *string) (temporaryTemplate, error) {
	body, tail := template, ""
	if suffix != nil {
		tail = *suffix
	} else if last := strings.LastIndexByte(template, 'X'); last >= 0 {
		body, tail = template[:last+1], template[last+1:]
	}
	if strings.ContainsAny(tail, `/\`) {
		return temporaryTemplate{}, fmt.Errorf("invalid suffix '%s', contains directory separator", tail)
	}
	directory, base := filepath.Split(filepath.FromSlash(body))
	trimmed := strings.TrimRight(base, "X")
	count := len(base) - len(trimmed)
	if count < leastTemplateXs {
		return temporaryTemplate{}, fmt.Errorf("too few X's in template '%s'", template)
	}
	return temporaryTemplate{directory: directory, prefix: trimmed, suffix: tail, count: count}, nil
}

// mktempLongNames is every long option mktemp takes, GNU's.
var mktempLongNames = [...]string{"directory", "dry-run", "quiet", "suffix", "tmpdir"}

// mktempLongOptions reads GNU's long options, which busybox's mktemp has not: --tmpdir is -t, and
// --tmpdir=DIR -p DIR, its value optional and so never the next word; --suffix=SUFFIX, which
// has no letter, is taken out and returned, and refused here if it holds a directory, before -q
// can hide it, as GNU refuses it. The others are written out whole for the option parser.
func mktempLongOptions(args []string) ([]string, *string, error) {
	var suffix *string
	words := make([]string, 0, len(args))
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			return append(words, args[index:]...), suffix, nil
		}
		if !strings.HasPrefix(arg, "--") {
			words = append(words, arg)
			continue
		}
		given, value, attached := strings.Cut(arg[2:], "=")
		name, err := uniqueLongName(mktempLongNames[:], given)
		switch {
		case err != nil:
			return nil, nil, err
		case name == "tmpdir" && attached:
			words = append(words, "-p", value)
		case name == "tmpdir":
			words = append(words, "-t")
		case name == "suffix":
			if !attached {
				if index+1 >= len(args) {
					return nil, nil, missingOptionArgument(name)
				}
				index++
				value = args[index]
			}
			if strings.ContainsAny(value, `/\`) {
				return nil, nil, fmt.Errorf("invalid suffix '%s', contains directory separator", value)
			}
			suffix = &value
		case name != "":
			words = append(words, "--"+name+strings.TrimPrefix(arg, "--"+given))
		default:
			words = append(words, arg)
		}
	}
	return words, suffix, nil
}

// createTemporary makes the file or directory the template names, returning its path.
//
// Creation is what guarantees uniqueness: a name that is merely unused when it is chosen is a
// race. O_EXCL and Mkdir both fail if the name appeared in between, so a collision retries.
func createTemporary(spec temporaryTemplate, wantDirectory, nameOnly bool) (string, error) {
	for attempt := 0; attempt < temporaryNameAttempts; attempt++ {
		name := spec.prefix + randomTemporaryText(spec.count) + spec.suffix
		// The directory as it was written, `mktemp -p . tXXXXXX` a ./tAbCdEf, as both references have it.
		answer := name
		if spec.directory != "" {
			answer = joinOperand(spec.directory, name)
		}
		if nameOnly {
			// -u is unsafe by nature: nothing is reserved, so there is nothing to
			// retry on either.
			return answer, nil
		}
		if err := reserveTemporary(filepath.Join(spec.hostDirectory, name), wantDirectory); err == nil {
			return answer, nil
		} else if !os.IsExist(err) {
			return "", err
		}
	}
	return "", fmt.Errorf("could not find an unused name in %d attempts", temporaryNameAttempts)
}

func reserveTemporary(path string, wantDirectory bool) error {
	if wantDirectory {
		return os.Mkdir(path, 0o700)
	}
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	return file.Close()
}

// randomTemporaryText is count characters from the system's random bytes, osrand's.
//
// Those rather than math/rand because the whole point of the applet is a name nobody
// else can predict.
func randomTemporaryText(count int) string {
	bytes := make([]byte, count)
	if _, err := osrand.Read(bytes); err != nil {
		// RtlGenRandom does not fail on any Windows nemosh runs on; if it ever does, a
		// panic here beats a predictable name.
		panic("mktemp: " + err.Error())
	}
	for index, value := range bytes {
		bytes[index] = temporaryNameAlphabet[int(value)%len(temporaryNameAlphabet)]
	}
	return string(bytes)
}
