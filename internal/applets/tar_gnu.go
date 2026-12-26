package applets

import (
	"archive/tar"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// tarOwnOptions are the long options no letter stands for. The first six are busybox's and the rest
// GNU's, of which --no-acls, --no-selinux and --no-xattrs, like busybox's --no-same-permissions, ask
// for what is so already. A capability GNU's tar has and this has not is an unknown option.
var tarOwnOptions = [...]string{
	"exclude", "strip-components", "no-recursion", "overwrite", "lzma", "numeric-owner", "no-same-permissions",
	"no-acls", "no-selinux", "no-xattrs",
	"wildcards", "no-anchored", "exclude-vcs", "null", "skip-old-files", "keep-newer-files", "remove-files",
	"sort", "format", "owner", "group", "mtime", "clamp-mtime", "transform", "xform",
}

// own takes one of tarOwnOptions.
func (r *tarRequest) own(name, value string) error {
	switch name {
	case "exclude":
		r.selection.reject = append(r.selection.reject, value)
	case "strip-components":
		strip, err := strconv.Atoi(value)
		if err != nil || strip < 0 {
			return fmt.Errorf("invalid number '%s'", value)
		}
		r.selection.strip = strip
	case "wildcards":
		r.selection.whole = true
	case "no-anchored":
		r.selection.whole, r.selection.anywhere = true, true
	case "exclude-vcs":
		r.selection.vcs = true
	case "no-recursion":
		r.noRecursion = true
	case "overwrite":
		r.overwrite = true
	case "lzma":
		r.lzma = true
	case "null":
		r.nulNames = true
	case "skip-old-files":
		r.skipOld = true
	case "keep-newer-files":
		r.keepNewer = true
	case "remove-files":
		r.removeFiles = true
	default:
		return r.dress.option(name, value)
	}
	return nil
}

// tarDress is what GNU's options put in an entry in place of the file's own: what a release script
// says to have the same archive of the same files twice, `--sort=name --owner=0 --group=0
// --numeric-owner --mtime=@0`, and to put them under a directory, `--transform 's,^,name-1.0/,'`.
type tarDress struct {
	owner, group, mtime string
	when                time.Time
	clamp, numeric      bool
	format              tar.Format
	renames             []tarRename
}

func (d *tarDress) option(name, value string) error {
	switch name {
	case "owner":
		d.owner = value
	case "group":
		d.group = value
	case "numeric-owner":
		d.numeric = true
	case "mtime":
		d.mtime = value
	case "clamp-mtime":
		d.clamp = true
	case "sort":
		// What a directory holds is read in the order of its names whatever is asked.
		if value != "name" && value != "none" {
			return fmt.Errorf("--sort takes name or none, not '%s'", value)
		}
	case "format":
		switch value {
		case "ustar":
			d.format = tar.FormatUSTAR
		case "pax", "posix":
			d.format = tar.FormatPAX
		case "gnu":
			d.format = tar.FormatGNU
		default:
			return fmt.Errorf("--format takes ustar, pax, posix or gnu, not '%s'", value)
		}
	case "transform", "xform":
		renames, err := parseTarRenames(value)
		if err != nil {
			return err
		}
		d.renames = append(d.renames, renames...)
	}
	return nil
}

// readTime reads --mtime's value: a date as `date -d` takes one, or a file, whose time it is, when it
// begins with a slash or a dot, as GNU's tells the two apart.
func (d *tarDress) readTime(view ProcessView) error {
	if d.mtime == "" {
		return nil
	}
	if strings.IndexByte("/.", d.mtime[0]) >= 0 {
		native, err := resolveHostPath(view, d.mtime)
		if err != nil {
			return operandFailure(d.mtime, err)
		}
		info, err := os.Stat(native)
		if err != nil {
			return operandFailure(d.mtime, err)
		}
		d.when = info.ModTime().Truncate(time.Second)
		return nil
	}
	now := time.Now().In(zoneOf(view))
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	when, err := parseDateInput(d.mtime, midnight, now)
	if err != nil {
		return err
	}
	d.when = when.Truncate(time.Second)
	return nil
}

// apply puts what was asked for in an entry. --clamp-mtime has --mtime's only where the file's is
// later.
func (d *tarDress) apply(header *tar.Header) {
	if d.owner != "" {
		header.Uname, header.Uid = tarAccount(d.owner, header.Uid)
	}
	if d.group != "" {
		header.Gname, header.Gid = tarAccount(d.group, header.Gid)
	}
	if d.numeric {
		header.Uname, header.Gname = "", ""
	}
	if d.mtime != "" && (!d.clamp || header.ModTime.After(d.when)) {
		header.ModTime = d.when
	}
	header.Format = d.format
	d.rename(header)
}

// tarAccount reads --owner's and --group's NAME, NAME:ID or ID. A NAME alone keeps the file's own ID.
func tarAccount(text string, own int) (string, int) {
	name, number, numbered := strings.Cut(text, ":")
	if !numbered {
		if id, err := strconv.ParseUint(strings.TrimPrefix(text, "+"), 10, 31); err == nil {
			return "", int(id)
		}
		return name, own
	}
	if id, err := strconv.ParseUint(strings.TrimPrefix(number, "+"), 10, 31); err == nil {
		own = int(id)
	}
	return name, own
}

// tarVCSName is whether a name is one of those --exclude-vcs leaves out: what a version control
// system keeps its own in, at any depth.
func tarVCSName(name string) bool {
	for _, component := range strings.Split(name, "/") {
		switch component {
		case "CVS", ".cvsignore", "RCS", "SCCS", ".git", ".gitignore", ".gitattributes", ".gitmodules",
			".arch-ids", "{arch}", "=RELEASE-ID", "=meta-update", "=update", ".bzr", ".bzrignore", ".bzrtags",
			".hg", ".hgignore", ".hgtags", "_darcs", ".svn":
			return true
		}
	}
	return false
}
