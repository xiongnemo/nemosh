package applets

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// rangeServer answers with whole, honouring a Range as net/http does, and keeps each Range it was
// sent.
func rangeServer(t *testing.T, whole string, honour bool) (*httptest.Server, *[]string) {
	var ranges []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ranges = append(ranges, r.Header.Get("Range"))
		if !honour {
			fmt.Fprint(w, whole)
			return
		}
		http.ServeContent(w, r, "", time.Time{}, strings.NewReader(whole))
	}))
	t.Cleanup(server.Close)
	return server, &ranges
}

// -c asks for the rest of a file that is there, from where it ends, and appends it, as busybox's
// wget does (networking/wget.c): it was taken and did nothing, and the whole file was fetched again
// over the part already there.
func TestWget_continueAsksForTheRest(t *testing.T) {
	server, ranges := rangeServer(t, "hello world\n", true)
	dir := t.TempDir()
	name := filepath.Join(dir, "part.txt")
	if err := os.WriteFile(name, []byte("hello "), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, stderr, err := runWget(t, dir, "-c", "-O", "part.txt", server.URL+"/f"); err != nil {
		t.Fatalf("wget -c: %v (%s)", err, stderr)
	}
	if got, _ := os.ReadFile(name); string(got) != "hello world\n" {
		t.Errorf("the file is %q", got)
	}
	if strings.Join(*ranges, ",") != "bytes=6-" {
		t.Errorf("the server was sent Range %q", *ranges)
	}
}

// A server that sends the whole file again is written from the start, with busybox's "restart
// failed"; a file that is not there is fetched whole, with no Range at all.
func TestWget_continueStartsOverWhenTheServerSendsItAll(t *testing.T) {
	server, ranges := rangeServer(t, "hello world\n", false)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "f"), []byte("hello "), 0o600); err != nil {
		t.Fatal(err)
	}
	_, stderr, err := runWget(t, dir, "-c", server.URL+"/f")
	if err != nil || !strings.Contains(stderr, "wget: restart failed\n") {
		t.Fatalf("wget -c: %v, said %q", err, stderr)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "f")); string(got) != "hello world\n" {
		t.Errorf("the file is %q", got)
	}
	if _, _, err := runWget(t, dir, "-q", "-c", server.URL+"/new"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "new")); string(got) != "hello world\n" || (*ranges)[1] != "" {
		t.Errorf("a new file is %q, asked for with Range %q", got, (*ranges)[1])
	}
}

// A file already whole gets busybox's failure for the 416 the server answers, and is left as it
// was.
func TestWget_continueOfAWholeFileFails(t *testing.T) {
	server, _ := rangeServer(t, "hello\n", true)
	dir := t.TempDir()
	name := filepath.Join(dir, "f")
	if err := os.WriteFile(name, []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runWget(t, dir, "-c", server.URL+"/f"); err == nil || !strings.Contains(err.Error(), "416") {
		t.Fatalf("wget -c of a whole file: %v", err)
	}
	if got, _ := os.ReadFile(name); string(got) != "hello\n" {
		t.Errorf("the file is %q", got)
	}
}

// -o FILE is where wget's messages go, its failure too, as busybox's dup2 puts its standard
// error there; it was taken and did nothing.
func TestWget_logFileTakesTheMessages(t *testing.T) {
	server, _ := rangeServer(t, "x", true)
	missing := httptest.NewServer(http.NotFoundHandler())
	defer missing.Close()
	dir := t.TempDir()
	if _, stderr, err := runWget(t, dir, "-o", "log", "-O", "out", server.URL+"/f"); err != nil || stderr != "" {
		t.Fatalf("wget -o: %v, and on standard error %q", err, stderr)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "log")); string(got) != "'out' saved [1]\n" {
		t.Errorf("the log is %q", got)
	}
	_, stderr, err := runWget(t, dir, "-o", "log", missing.URL+"/f")
	if err == nil || stderr != "" {
		t.Fatalf("wget -o of a 404: %v, and on standard error %q", err, stderr)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "log")); !strings.HasPrefix(string(got), "wget: server returned 404") {
		t.Errorf("the log is %q", got)
	}
}
