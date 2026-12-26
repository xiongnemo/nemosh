package applets

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// echoServer answers with what it was sent: the method, the type and length said, and the body.
// /see redirects as its query says, 302 or 307.
func echoServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/see" {
			status := http.StatusFound
			if r.URL.RawQuery == "307" {
				status = http.StatusTemporaryRedirect
			}
			http.Redirect(w, r, "/end", status)
			return
		}
		fmt.Fprintf(w, "%s %s %d %s|%s", r.Method, r.Header.Get("Content-Type"), r.ContentLength, r.Header.Get("Cache-Control"), body)
	}))
	t.Cleanup(server.Close)
	return server
}

// --post-data and --post-file send a POST with the body a form's, as busybox's wget does
// (networking/wget.c), its length and type wget's unless a --header gives them. After a 301 or a
// 302 the request is a GET, as GNU's wget and curl make it, where busybox posts again; a 307 is
// the same request there.
func TestWget_posts(t *testing.T) {
	server := echoServer(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "body"), []byte("from\x00file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const form = "application/x-www-form-urlencoded"
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"--post-data", "a=1&b=2", server.URL}, "POST " + form + " 7 |a=1&b=2"},
		{[]string{"--post-data=a=1", server.URL}, "POST " + form + " 3 |a=1"},
		{[]string{"--post-data", "", server.URL}, "POST " + form + " 0 |"},
		{[]string{"--post-file", "body", server.URL}, "POST " + form + " 10 |from\x00file\n"},
		{[]string{"--post-file=-", server.URL}, "POST " + form + " 5 |stdin"},
		{[]string{"--post-data", "{}", "--header", "content-type: application/json", server.URL}, "POST application/json 2 |{}"},
		{[]string{"--post-data", "x", server.URL + "/see"}, "GET  0 |"},
		{[]string{"--post-data", "x", server.URL + "/see?307"}, "POST " + form + " 1 |x"},
		{[]string{server.URL, "--no-cache"}, "GET  0 no-cache|"},
	} {
		var stdout, stderr strings.Builder
		ctx := WithProcessView(context.Background(), hostProcessView{cwd: dir, environ: os.Environ()})
		err := newWgetApplet().Run(ctx, append([]string{"-q", "-O", "-"}, test.args...), strings.NewReader("stdin"), &stdout, &stderr)
		if err != nil || stdout.String() != test.want {
			t.Errorf("wget %q: %q (%v, %s), want %q", test.args, stdout.String(), err, stderr.String(), test.want)
		}
	}
	if _, _, err := runWget(t, dir, "--post-data", "a", "--post-file", "body", server.URL); err == nil {
		t.Error("--post-data with --post-file was taken")
	}
	if _, _, err := runWget(t, dir, "--post-file", "none", server.URL); err == nil || !strings.Contains(err.Error(), "none") {
		t.Errorf("--post-file of nothing: %v", err)
	}
}

// busybox's long names for its letters, options anywhere on the line, and the -n family, which
// GNU's has and busybox takes.
func TestWget_takesLongNames(t *testing.T) {
	server := echoServer(t)
	for _, args := range [][]string{
		{"--quiet", "--output-document=f", server.URL},
		{"--quiet", "--output-document", "f", server.URL},
		{server.URL, "-qnv", "--output-doc=f"},
		{"-nH", "-np", "--no-parent", "--no-host-directories", "--passive-ftp", "--no-verbose", "-q", "-O", "f", server.URL},
		{"--tries=3", "-t", "2", "--timeout=5", "--user-agent=me", "--proxy=off", "-qO", "f", server.URL},
	} {
		dir := t.TempDir()
		if _, stderr, err := runWget(t, dir, args...); err != nil || stderr != "" {
			t.Errorf("wget %q: %v (%s)", args, err, stderr)
			continue
		}
		if got, _ := os.ReadFile(filepath.Join(dir, "f")); string(got) != "GET  0 |" {
			t.Errorf("wget %q wrote %q", args, got)
		}
	}
	_, _, err := runWget(t, t.TempDir(), "--no-check-certificate", server.URL)
	if err == nil || !strings.Contains(err.Error(), "always verified") || !strings.Contains(err.Error(), "certutil") {
		t.Errorf("--no-check-certificate: %v, want why not and what to do", err)
	}
	if _, _, err = runWget(t, t.TempDir(), "--no-c", server.URL); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Errorf("--no-c: %v, want it ambiguous", err)
	}
}

// Without -O a file that is there is not written over: busybox opens it O_EXCL and says File
// exists. It was truncated without a word. -O writes over, but not under -nc.
func TestWget_leavesAFileThatIsThere(t *testing.T) {
	server := echoServer(t)
	dir := t.TempDir()
	name := filepath.Join(dir, "f")
	for _, test := range []struct {
		args []string
		over bool
	}{
		{[]string{server.URL + "/f"}, false},
		{[]string{"-nc", server.URL + "/f"}, false},
		{[]string{"-nc", "-O", "f", server.URL}, false},
		{[]string{"-O", "f", server.URL}, true},
	} {
		if err := os.WriteFile(name, []byte("mine"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, _, err := runWget(t, dir, test.args...)
		got, _ := os.ReadFile(name)
		if test.over {
			if err != nil || string(got) == "mine" {
				t.Errorf("wget %q: %v, and the file is %q", test.args, err, got)
			}
		} else if err == nil || !strings.Contains(err.Error(), "File exists") || string(got) != "mine" {
			t.Errorf("wget %q: %v, and the file is %q; want it left, and File exists", test.args, err, got)
		}
	}
}

// A download that breaks off is asked for again from where it stopped, -t times, 20 unless it
// says, as busybox's is; one that never finishes fails, and leaves no part of a file.
func TestWget_triesAgainWhereADownloadBroke(t *testing.T) {
	const whole = "0123456789"
	for _, test := range []struct {
		name            string
		args            []string
		honour          bool
		breaks          int
		output, wantErr string
		ranges          string
	}{
		{"twice", nil, true, 2, whole, "", ",bytes=3-,bytes=6-"},
		{"from the start when it must", nil, false, 1, whole, "", ",bytes=3-"},
		{"no more than -t", []string{"-t", "1"}, true, 9, "", "connection closed", ",bytes=3-"},
		{"to standard output", []string{"-O", "-"}, true, 2, whole, "", ",bytes=3-,bytes=6-"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var ranges []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				asked := r.Header.Get("Range")
				ranges = append(ranges, asked)
				from := 0
				if asked != "" && test.honour {
					fmt.Sscanf(asked, "bytes=%d-", &from)
				}
				w.Header().Set("Content-Length", fmt.Sprint(len(whole)-from))
				if from > 0 {
					w.WriteHeader(http.StatusPartialContent)
				}
				if len(ranges) <= test.breaks {
					io.WriteString(w, whole[from:from+3])
					w.(http.Flusher).Flush()
					panic(http.ErrAbortHandler)
				}
				io.WriteString(w, whole[from:])
			}))
			defer server.Close()
			dir := t.TempDir()
			stdout, _, err := runWget(t, dir, append(test.args, server.URL+"/f")...)
			file, _ := os.ReadFile(filepath.Join(dir, "f"))
			if got := stdout + string(file); got != test.output {
				t.Errorf("it wrote %q, want %q", got, test.output)
			}
			if test.wantErr == "" && err != nil || test.wantErr != "" && (err == nil || !strings.Contains(err.Error(), test.wantErr)) {
				t.Errorf("it said %v, want %q", err, test.wantErr)
			}
			if got := strings.Join(ranges, ","); got != test.ranges {
				t.Errorf("it asked for %q, want %q", got, test.ranges)
			}
			if _, err := os.Stat(filepath.Join(dir, "f")); test.wantErr != "" && err == nil {
				t.Error("part of a file was left")
			}
		})
	}
}
