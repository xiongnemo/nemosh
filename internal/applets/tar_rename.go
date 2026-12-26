package applets

import (
	"archive/tar"
	"fmt"
	"strings"
)

// tarRename is one of --transform's expressions: sed's s command over the name an entry has in the
// archive, or the one it is extracted by, and over where a link leads, unless a flag S or H says not a
// symbolic link's or a hard one's; R leaves the names alone.
type tarRename struct {
	substitute         sedSubstitute
	names, links, hard bool
}

// parseTarRenames reads --transform's value: s commands with `;` between them. The flags are g, i, a
// number and x for an extended expression, as GNU's tar has them, and r, s, h and their capitals for
// what the expression is over.
func parseTarRenames(text string) ([]tarRename, error) {
	var renames []tarRename
	for rest := strings.TrimLeft(text, "; "); rest != ""; rest = strings.TrimLeft(rest, "; ") {
		if len(rest) < 4 || rest[0] != 's' {
			return nil, fmt.Errorf("invalid transform expression '%s'", text)
		}
		delimiter := rest[1]
		pattern, after, err := readSedRegex(rest[2:], delimiter)
		if err != nil {
			return nil, err
		}
		replacement, after, err := readSedDelimited(after, delimiter)
		if err != nil {
			return nil, err
		}
		flags, after, _ := strings.Cut(after, ";")
		rename := tarRename{names: true, links: true, hard: true}
		rename.substitute.replacement = parseSedReplacement(replacement, true)
		extended, options, err := rename.flags(flags)
		if err != nil {
			return nil, err
		}
		if rename.substitute.pattern, err = compileSedPattern(pattern, extended, options); err != nil {
			return nil, err
		}
		renames = append(renames, rename)
		rest = after
	}
	return renames, nil
}

func (t *tarRename) flags(text string) (extended bool, options rxOptions, err error) {
	for index := 0; index < len(text); index++ {
		switch flag := text[index]; flag {
		case 'g':
			t.substitute.global = true
		case 'i':
			options.fold = true
		case 'x':
			extended = true
		case 'r', 'R':
			t.names = flag == 'r'
		case 's', 'S':
			t.links = flag == 's'
		case 'h', 'H':
			t.hard = flag == 'h'
		default:
			value, rest, err := sedNumber(text[index:])
			if err != nil || value == 0 || !isDecimalDigit(flag) {
				return false, options, fmt.Errorf("unknown flag in transform expression: %c", flag)
			}
			t.substitute.occurrence = value
			index = len(text) - len(rest) - 1
		}
	}
	return extended, options, nil
}

// rename puts --transform's name on an entry. A directory's closing slash is no part of what is
// matched, as GNU's tar has it.
func (d *tarDress) rename(header *tar.Header) {
	for _, each := range d.renames {
		over := func(name string) string {
			changed, _ := each.substitute.replace(name, &sedLastPattern{})
			return changed
		}
		if each.names {
			name, isDirectory := strings.CutSuffix(header.Name, "/")
			if header.Name = over(name); isDirectory && header.Name != "" {
				header.Name += "/"
			}
		}
		if header.Typeflag == tar.TypeSymlink && each.links || header.Typeflag == tar.TypeLink && each.hard {
			header.Linkname = over(header.Linkname)
		}
	}
}
