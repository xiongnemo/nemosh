package applets

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
)

// wget's -c and -o, as busybox's wget has them (networking/wget.c).
//
// -c continues a file that is there: the request asks for the rest with a Range from where the
// file ends, and a 206 is appended to it. A server that sends the whole file again, a 200, is
// written from the start, with busybox's "restart failed". A file already whole is answered 416,
// which fails as any other error status does and leaves the file as it is. A file that is not
// there, or is empty, is fetched whole, and -O - has nothing to continue.
//
// -o FILE is where wget's messages go, its failure too, as busybox's dup2 puts standard error
// there; the progress meter is not drawn, since a file is no terminal. -o - is standard error.

// continuedLength is the length of the file a download of address under -c would continue, or 0
// when there is none to continue.
func (r wgetRequest) continuedLength(ctx context.Context, address string) int64 {
	location, err := url.Parse(address)
	if err != nil {
		return 0
	}
	name, err := r.downloadName(location)
	if err != nil {
		return 0
	}
	resolved, err := ResolveProcessPath(ProcessViewFromContext(ctx), name)
	if err != nil || resolved.Device {
		return 0
	}
	info, err := os.Stat(resolved.Native)
	if err != nil || !info.Mode().IsRegular() {
		return 0
	}
	return info.Size()
}

// downloadFlag is how the file a response is saved to is opened: appended to when it continues
// one, and otherwise written from the start.
func (r wgetRequest) downloadFlag(fetched *wgetFetched, stderr io.Writer) int {
	if r.rangeFrom > 0 {
		if fetched.status == 206 {
			return os.O_WRONLY | os.O_APPEND
		}
		fmt.Fprintln(stderr, "wget: restart failed")
	}
	if r.exclusive && !r.resume && !r.begun {
		// A file that is there is left as it is, busybox's O_EXCL: `File exists`.
		return os.O_WRONLY | os.O_CREATE | os.O_EXCL
	}
	return os.O_WRONLY | os.O_CREATE | os.O_TRUNC
}

// withWgetLog runs fetch with its messages going to the -o file name, or to stderr when there is
// none or it is "-". A failure is written there too, and answered with the status alone.
func withWgetLog(ctx context.Context, name string, stderr io.Writer, fetch func(io.Writer) error) error {
	if name == "" || name == "-" {
		return fetch(stderr)
	}
	view := ProcessViewFromContext(ctx)
	log, err := openProcessOutput(view, name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, createMode(view, 0o666))
	if err != nil {
		return cannotOpen(name, err)
	}
	err = fetch(log)
	if err != nil {
		fmt.Fprintf(log, "wget: %v\n", err)
	}
	closeErr := log.Close()
	if err != nil {
		return ExitStatus(1)
	}
	return closeErr
}
