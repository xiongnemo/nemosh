package applets

import (
	"context"
	"fmt"
	"io"
	"os"
)

// ftpget's -c, and the LOCAL of - that both applets take, as busybox's ftpgetput.c has them.
//
// -c continues a local file that is there and not empty: SIZE asks whether the server can say how
// long REMOTE is, REST asks it to start where the file ends, and what RETR then sends is appended.
// A server that answers either with anything but 213 and 350 sends the whole file, which is
// written from the start, as busybox's does. A file that is not there is fetched whole, where
// busybox's stat fails and ends it. A transfer it continues that breaks off is kept.
//
// A LOCAL of - is standard output for ftpget, which has nothing to continue, and standard input
// for ftpput.

// continueFrom is where the download of remote into local starts: the length of local under -c,
// once the server has agreed to start there, and otherwise 0. It is asked between PASV and RETR,
// where busybox asks it, since REST holds only until the next transfer.
func (s *ftpSession) continueFrom(ctx context.Context, remote, local string) int64 {
	if !s.resume || local == "-" {
		return 0
	}
	resolved, err := ResolveProcessPath(ProcessViewFromContext(ctx), local)
	if err != nil || resolved.Device {
		return 0
	}
	info, err := os.Stat(resolved.Native)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return 0
	}
	if _, err := s.command("SIZE "+remote, 2); err != nil {
		return 0
	}
	if _, err := s.command(fmt.Sprintf("REST %d", info.Size()), 3); err != nil {
		return 0
	}
	return info.Size()
}

// openLocal opens what a download into local is written to: standard output for -, and otherwise
// the file, appended to when the download continues it from an offset.
func (s *ftpSession) openLocal(ctx context.Context, local string, from int64) (io.WriteCloser, func(), error) {
	if local == "-" {
		return standardDownload{s.stdout}, func() {}, nil
	}
	flag := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	if from > 0 {
		flag = os.O_WRONLY | os.O_APPEND
	}
	return openDownload(ProcessViewFromContext(ctx), local, flag)
}

// standardDownload is standard output as a download is written to it, which closing leaves open.
type standardDownload struct{ io.Writer }

func (standardDownload) Close() error { return nil }
