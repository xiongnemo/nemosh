package applets

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"strings"
	"time"
)

// wget: fetch a URL.
//
// Over its own client, wget_client.go, which does TLS through netio -- so unlike busybox
// this needs no `ssl_client` helper alongside it. busybox shells out to one because its own
// HTTP client cannot speak TLS; `ssl_client` exists here as a TLS pipe in its own right
// rather than as wget's plumbing. Its options are wget_options.go's.

// wgetDefaultTimeout is busybox's -T: how long a connection, and each read after it, may take.
// It was 30 seconds for the whole fetch, which a large download outlived.
const wgetDefaultTimeout = 900 * time.Second

// wgetTries is busybox's -t: how many times a download that breaks off is asked for again.
const wgetTries = 20

func newWgetApplet() Applet {
	return simpleApplet{name: "wget", runContext: func(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
		request, operands, err := readWgetOptions(ctx, args, stdin)
		if err != nil {
			return err
		}
		if len(operands) == 0 {
			return fmt.Errorf("a URL is required")
		}
		return withWgetLog(ctx, request.log, stderr, func(messages io.Writer) error {
			for _, address := range operands {
				if err := request.fetch(ctx, address, stdout, messages); err != nil {
					return err
				}
			}
			return nil
		})
	}}
}

type wgetRequest struct {
	// resume is -c, and rangeFrom where the file it continues ends, which the request asks from.
	resume     bool
	rangeFrom  int64
	quiet      bool
	showServer bool
	output     string
	directory  string
	agent      string
	headers    []string
	spider     bool
	timeout    time.Duration
	noProxy    bool
	// log is -o, tries -t, terse -nv and exclusive a file that is there left alone: without -O,
	// and with it under -nc. begun is set once a file has been, by this wget.
	log       string
	tries     int
	terse     bool
	exclusive bool
	begun     bool
	// posting is a POST of body, and noCache --no-cache.
	posting bool
	body    []byte
	noCache bool
}

// fetch gets address and saves it, asking again for the rest of a download that breaks off, as
// busybox's does, twenty times or -t's, and for ever for -t 0. A POST is sent once: what it does
// at the other end is done by then.
func (r wgetRequest) fetch(ctx context.Context, address string, stdout, stderr io.Writer) error {
	if !strings.Contains(address, "://") {
		// A bare host is assumed to be http, which is what wget does and what
		// anyone typing `wget example.com/x` means.
		address = "http://" + address
	}
	if r.resume && !r.spider && r.output != "-" {
		r.rangeFrom = r.continuedLength(ctx, address)
	}
	discard := func() {}
	for left := r.tries; ; left-- {
		written, broken, err := r.fetchOnce(ctx, address, stdout, stderr, &discard)
		again := broken && !r.posting && ctx.Err() == nil && (r.tries == 0 || left > 0)
		if err == nil {
			return nil
		}
		if !again {
			// The partial file is removed: a truncated download that looks complete
			// is worse than no download. Under -c it is kept, to be continued.
			if !r.resume {
				discard()
			}
			return err
		}
		fmt.Fprintf(stderr, "wget: connection closed at byte %d\n", r.rangeFrom+written)
		r.rangeFrom += written
		r.begun = true
	}
}

// fetchOnce makes one request and saves what it is answered with. broken is a body that stopped
// before its end, after written bytes; discard is given what takes the file it made away.
func (r wgetRequest) fetchOnce(ctx context.Context, address string, stdout, stderr io.Writer, discard *func()) (written int64, broken bool, err error) {
	// -S is each response's status line and every header field, as busybox prints them.
	var heads io.Writer
	if r.showServer {
		heads = stderr
	}
	fetched, err := r.get(ctx, address, heads)
	if err != nil {
		return 0, false, err
	}
	defer fetched.Close()
	status := strings.TrimPrefix(fetched.line[strings.IndexByte(fetched.line, ' ')+1:], " ")
	if fetched.status >= 400 {
		// A 404 is a failed download, not a file whose contents are the error
		// page -- writing the body would leave a file that looks like a success.
		return 0, false, fmt.Errorf("server returned %s", status)
	}
	if r.spider {
		if !r.quiet {
			_, err = fmt.Fprintf(stderr, "%s exists (%s)\n", address, status)
		}
		return 0, false, err
	}
	return r.save(ctx, fetched, stdout, stderr, discard)
}

// save decides where the body goes, as busybox's wget does (networking/wget.c).
//
// `-O -` is stdout, and any other -O is opened as the user wrote it -- a path anywhere, a
// drive, /dev/null -- as busybox's xopen opens it. Without -O the name is the last path element
// of the URL that was asked for, which busybox takes before it sends a request, so a redirect
// to an opaque name -- GitHub's release assets -- does not rename the file. It is still checked
// as an archive entry's name is: a URL can end in `/NUL` or `..` as easily as a server's
// answer can. -P leads to that name only, never to -O's, and names a directory that is there:
// busybox makes none, and fails to open the file.
func (r wgetRequest) save(ctx context.Context, fetched *wgetFetched, stdout, stderr io.Writer, discard *func()) (int64, bool, error) {
	body := &wgetBody{reader: fetched.body}
	if r.output == "-" {
		if r.begun && r.rangeFrom > 0 && fetched.status != 206 {
			// What was written cannot be taken back.
			return 0, false, fmt.Errorf("restart failed")
		}
		sink, finish := r.withMeter(stdout, stderr, "-", fetched)
		written, err := io.Copy(sink, body)
		finish()
		return written, body.failed, err
	}
	name, err := r.downloadName(fetched.requested)
	if err != nil {
		return 0, false, err
	}
	file, remove, err := openDownload(ProcessViewFromContext(ctx), name, r.downloadFlag(fetched, stderr))
	if err != nil {
		return 0, false, cannotOpen(name, err)
	}
	*discard = remove
	sink, finish := r.withMeter(file, stderr, name, fetched)
	written, copyErr := io.Copy(sink, body)
	finish()
	closeErr := file.Close()
	if copyErr != nil {
		return written, body.failed, copyErr
	}
	if closeErr != nil {
		return written, false, closeErr
	}
	if !r.quiet {
		_, err = fmt.Fprintf(stderr, "'%s' saved [%d]\n", name, written)
	}
	return written, false, err
}

// wgetBody is a response's body, and whether reading it is what failed rather than writing it.
type wgetBody struct {
	reader io.Reader
	failed bool
}

func (b *wgetBody) Read(buffer []byte) (int, error) {
	read, err := b.reader.Read(buffer)
	b.failed = b.failed || err != nil && err != io.EOF
	return read, err
}

// downloadName is where a download without -O is saved: the last path element of the URL that
// was asked for, as save says, under -P if there is one.
func (r wgetRequest) downloadName(requested *url.URL) (string, error) {
	if r.output != "" {
		return r.output, nil
	}
	base := path.Base(requested.Path)
	if base == "" || base == "/" || base == "." {
		// Nothing usable in the URL, which is what index pages look like.
		base = "index.html"
	}
	safe, err := safeArchivePath(base)
	if err != nil {
		return "", err
	}
	if r.directory != "" {
		return path.Join(r.directory, safe), nil
	}
	return safe, nil
}

// openDownload opens name to write a download into, as busybox's xopen does: a file wherever
// the name says, or through the view a device such as /dev/null. flag is how, which is to append
// where a download is continued. remove takes a partial file away again; a device has none to
// take.
func openDownload(view ProcessView, name string, flag int) (io.WriteCloser, func(), error) {
	file, err := openProcessOutput(view, name, flag, createMode(view, 0o666))
	if err != nil {
		return nil, nil, err
	}
	remove := func() {}
	if resolved, err := ResolveProcessPath(view, name); err == nil && !resolved.Device {
		remove = func() { _ = os.Remove(resolved.Native) }
	}
	return file, remove, nil
}
