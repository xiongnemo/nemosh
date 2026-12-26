package applets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ftpget -c continues a local file that is there: SIZE, then REST from where it ends, then RETR,
// appended, as busybox's ftp_receive asks (networking/ftpgetput.c). What is there is kept, so a
// part that differs from the server's shows it. It was taken and did nothing, and the whole file
// was fetched again over it. A file that is not there is fetched whole, where busybox's stat
// fails and ends it.
func TestFtpget_continueAppendsTheRest(t *testing.T) {
	server := startFakeFTP(t, map[string][]byte{"r.txt": []byte("hello world\n")})
	host, port := server.address()
	directory := t.TempDir()
	ctx := WithProcessView(t.Context(), hostProcessView{cwd: directory})
	if err := os.WriteFile(filepath.Join(directory, "part"), []byte("HELLO "), 0o600); err != nil {
		t.Fatal(err)
	}
	for local, want := range map[string]string{"part": "HELLO world\n", "new": "hello world\n"} {
		var stdout, stderr strings.Builder
		if err := newFtpgetApplet().Run(ctx, []string{"-c", "-P", port, host, local, "r.txt"},
			strings.NewReader(""), &stdout, &stderr); err != nil {
			t.Fatalf("ftpget -c %s: %v (%s)", local, err, stderr.String())
		}
		if got, _ := os.ReadFile(filepath.Join(directory, local)); string(got) != want {
			t.Errorf("ftpget -c into %s wrote %q", local, got)
		}
	}
}

// A LOCAL of - is standard output for ftpget and standard input for ftpput, as busybox's
// LONE_DASH has it; it was a file named -.
func TestFtpgetput_dashIsTheStandardStreams(t *testing.T) {
	server := startFakeFTP(t, map[string][]byte{"r.txt": []byte("from the server\n")})
	host, port := server.address()
	directory := t.TempDir()
	ctx := WithProcessView(t.Context(), hostProcessView{cwd: directory})
	var stdout, stderr strings.Builder
	if err := newFtpgetApplet().Run(ctx, []string{"-c", "-P", port, host, "-", "r.txt"},
		strings.NewReader(""), &stdout, &stderr); err != nil || stdout.String() != "from the server\n" {
		t.Fatalf("ftpget into -: %v, wrote %q (%s)", err, stdout.String(), stderr.String())
	}
	if err := newFtpputApplet().Run(ctx, []string{"-P", port, host, "up.txt", "-"},
		strings.NewReader("to the server\n"), &stdout, &stderr); err != nil {
		t.Fatalf("ftpput from -: %v (%s)", err, stderr.String())
	}
	if got := string(server.stored["up.txt"]); got != "to the server\n" {
		t.Errorf("the server received %q", got)
	}
	if _, err := os.Stat(filepath.Join(directory, "-")); err == nil {
		t.Error("a file named - was written")
	}
}
