package applets

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// arPiece is one member of the archive being written: a file, or what the archive there already holds
// at an offset.
type arPiece struct {
	arMember
	file string
	at   int64
}

// update is r, q and d: files put in an archive in place of the members of their names, or after the
// rest, always after the rest, or taken out. The archive is written beside the one that is there and
// takes its place once it is whole, so a failure leaves the old one as it was. r on an archive that was
// there was refused, and so was a name longer than a header holds.
//
// The index of an object library's symbols says where each member is and is not made anew, so it is left
// out, and that is said: a linker asks for ranlib then.
func (r arRequest) update(native string, stderr io.Writer) error {
	if len(r.members) == 0 {
		return fmt.Errorf("at least one file is required")
	}
	pieces, indexed, err := r.heldPieces(native, stderr)
	if err != nil {
		return err
	}
	pieces, err = r.changed(pieces, stderr)
	if err != nil {
		return err
	}
	if indexed {
		fmt.Fprintf(stderr, "ar: %s: its symbol index is left out; ranlib makes one\n", r.archive)
	}
	perm := createMode(r.view, 0o666)
	next, err := os.OpenFile(native+".new~", os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return cannotOpen(r.archive, err)
	}
	writer := bufio.NewWriter(next)
	err = r.writePieces(writer, native, pieces)
	if err == nil {
		err = writer.Flush()
	}
	if closeErr := next.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(next.Name(), native)
	}
	if err != nil {
		// A half-written archive that looks like a real one is worse than none.
		os.Remove(next.Name())
	}
	return err
}

// heldPieces is the members an archive that is there has, and whether it has an index of symbols. d
// wants one; r and q make one.
func (r arRequest) heldPieces(native string, stderr io.Writer) ([]arPiece, bool, error) {
	file, err := os.Open(native)
	if err != nil {
		if r.verb != 'd' && errors.Is(err, fs.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, cannotOpen(r.archive, err)
	}
	defer file.Close()
	if err := readArMagic(file); err != nil {
		return nil, false, operandFailure(r.archive, err)
	}
	var pieces []arPiece
	longNames, indexed := "", false
	for {
		member, err := readArHeader(file)
		if err != nil || member == nil {
			return pieces, indexed, err
		}
		if member.name == "//" {
			table, err := readArBody(file, *member)
			if err != nil {
				return nil, false, err
			}
			longNames = string(table)
			continue
		}
		name, err := resolveArName(member.name, longNames)
		if err != nil {
			return nil, false, err
		}
		at, err := file.Seek(0, io.SeekCurrent)
		if err != nil {
			return nil, false, err
		}
		if name == "/" || name == "" {
			indexed = true
		} else {
			member.name = name
			pieces = append(pieces, arPiece{arMember: *member, at: at})
		}
		if _, err := file.Seek(at+member.size+arPadding(member.size), io.SeekStart); err != nil {
			return nil, false, err
		}
	}
}

// changed is pieces with each operand put in or taken out.
func (r arRequest) changed(pieces []arPiece, stderr io.Writer) ([]arPiece, error) {
	say := func(letter byte, name string) {
		if r.verbose {
			fmt.Fprintf(stderr, "%c - %s\n", letter, name)
		}
	}
	for _, operand := range r.members {
		held := -1
		for index, piece := range pieces {
			if r.verb != 'q' && piece.name == filepath.Base(operand) {
				held = index
				break
			}
		}
		if r.verb == 'd' {
			if held >= 0 {
				say('d', pieces[held].name)
				pieces = append(pieces[:held], pieces[held+1:]...)
			}
			continue
		}
		piece, err := r.pieceFrom(operand)
		if err != nil {
			return nil, err
		}
		switch {
		case held < 0:
			say('a', piece.name)
			pieces = append(pieces, piece)
		case r.onlyNewer && !time.Unix(piece.mtime, 0).After(time.Unix(pieces[held].mtime, 0)):
		default:
			say('r', piece.name)
			pieces[held] = piece
		}
	}
	return pieces, nil
}

// pieceFrom is a file as a member. The stored name is the base name, which is what both references
// do: ar has no directories, so `ar r lib.a src/a.txt` stores `a.txt`.
func (r arRequest) pieceFrom(name string) (arPiece, error) {
	native, err := resolveHostPath(r.view, name)
	if err != nil {
		return arPiece{}, operandFailure(name, err)
	}
	info, err := os.Stat(native)
	if err != nil {
		return arPiece{}, operandFailure(name, err)
	}
	if info.IsDir() {
		// Not a silent skip: ar has no way to represent a directory, so a caller
		// who named one meant something the format cannot do.
		return arPiece{}, fmt.Errorf("%s is a directory, and an ar archive holds only files", name)
	}
	return arPiece{file: native, arMember: arMember{name: filepath.Base(name), mtime: info.ModTime().Unix(), mode: arModeOf(info), size: info.Size()}}, nil
}

// writePieces writes the archive: the table of the names a header cannot hold, when there are any, and
// then each member.
func (r arRequest) writePieces(writer io.Writer, native string, pieces []arPiece) error {
	if _, err := io.WriteString(writer, arMagic); err != nil {
		return err
	}
	var table strings.Builder
	stored := make([]string, len(pieces))
	for index, piece := range pieces {
		if strings.ContainsAny(piece.name, "\n/") {
			return fmt.Errorf("member name %q cannot be stored", piece.name)
		}
		if stored[index] = piece.name + "/"; len(stored[index]) > arNameColumns {
			stored[index] = "/" + strconv.Itoa(table.Len())
			table.WriteString(piece.name + "/\n")
		}
	}
	if table.Len() > 0 {
		size := int64(table.Len())
		if _, err := fmt.Fprintf(writer, "%-48s%-10d%s%s", "//", size, arEndMarker, table.String()); err != nil {
			return err
		}
		if err := writeArPadding(writer, size); err != nil {
			return err
		}
	}
	for index, piece := range pieces {
		if err := writeArStored(writer, stored[index], piece.arMember); err != nil {
			return err
		}
		if err := piece.copyTo(writer, native); err != nil {
			return err
		}
		if err := writeArPadding(writer, piece.size); err != nil {
			return err
		}
	}
	return nil
}

// copyTo writes a member's data, from its file or from the archive there already.
func (p arPiece) copyTo(writer io.Writer, native string) error {
	from := p.file
	if from == "" {
		from = native
	}
	source, err := os.Open(from)
	if err != nil {
		return operandFailure(p.name, err)
	}
	defer source.Close()
	if _, err := source.Seek(p.at, io.SeekStart); err != nil {
		return err
	}
	written, err := io.Copy(writer, io.LimitReader(source, p.size))
	if err != nil {
		return err
	}
	if written != p.size {
		return fmt.Errorf("%s changed size while being archived: %d bytes, header says %d", p.name, written, p.size)
	}
	return nil
}
