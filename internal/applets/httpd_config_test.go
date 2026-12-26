package applets

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func httpdConfigFrom(t *testing.T, text string) (*httpdConfig, error) {
	t.Helper()
	config := &httpdConfig{index: "index.html", realm: "here", errorPages: map[int]string{}, types: map[string]string{}}
	return config, readHttpdConfig(context.Background(), "-", strings.NewReader(text), config)
}

// busybox's rules: one that keeps an address out comes before one that lets it in, and D:* is last.
func TestHttpdConfig_addresses(t *testing.T) {
	for _, test := range []struct {
		rules, address string
		want           bool
	}{
		{"", "1.2.3.4", true},
		{"D:1.2.3.", "1.2.3.4", false},
		{"D:1.2.3.", "1.2.4.4", true},
		{"A:127.0.0.1\nD:*", "127.0.0.1:5000", true},
		{"A:127.0.0.1\nD:*", "127.0.0.2:5000", false},
		{"A:10.0.0.0/25\nD:*", "10.0.0.127", true},
		{"A:10.0.0.0/25\nD:*", "10.0.0.128", false},
		{"A:10.0.0.0/255.255.255.128\nD:*", "10.0.0.128", false},
		{"A:172.20\nD:172.20.1.1\nD:*", "172.20.1.1", false},
		{"allow:172.20 # a comment\n\ndeny:*", "172.20.1.2", true},
		{"A:*\nD:2.3.4.", "[::ffff:2.3.4.5]:80", false},
		{"A:::1\nD:*", "[::1]:80", true},
	} {
		config, err := httpdConfigFrom(t, test.rules)
		if err != nil {
			t.Fatalf("%q: %v", test.rules, err)
		}
		if got := config.admits(test.address); got != test.want {
			t.Errorf("%q admits %s: %v, want %v", test.rules, test.address, got, test.want)
		}
	}
}

// What would run a program or ask another server is refused rather than passed over, and so is a
// password that cannot be read as one.
func TestHttpdConfig_refusesWhatItCannotDo(t *testing.T) {
	for _, line := range []string{"*.php:/bin/php", "P:/a:other/b", "/adm:root:*", "/adm:root:$1$abc$def", "/adm:root", "A:nonsense", "word"} {
		if _, err := httpdConfigFrom(t, line); err == nil || !strings.Contains(err.Error(), "line 1") {
			t.Errorf("%q: %v; want it refused, and where", line, err)
		}
	}
}

// A path that has lines about it opens to their users and no other, by whatever name Windows opens it.
func TestHttpd_asksForAPassword(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{"open.txt": "open", "administration/secret.txt": "secret",
		"administration/deeper/x.txt": "deeper", "oops.html": "nothing here", "odd.zzz": "odd"} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	config, err := httpdConfigFrom(t, "/administration:admin:setup\n/administration:toor:PaSs\n/administration/deeper:deep:er\nE404:/oops.html\n.zzz:text/odd\n")
	if err != nil {
		t.Fatal(err)
	}
	server := startHttpdWith(t, &httpdHandler{root: root, log: io.Discard, config: config})
	ask := func(path, user, password string) (int, string, http.Header) {
		request, err := http.NewRequest("GET", server.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if user != "" {
			request.SetBasicAuth(user, password)
		}
		answer, err := server.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer answer.Body.Close()
		body, _ := io.ReadAll(answer.Body)
		return answer.StatusCode, string(body), answer.Header
	}
	short := ""
	if long, err := windows.UTF16PtrFromString(filepath.Join(root, "administration")); err == nil {
		buffer := make([]uint16, windows.MAX_PATH)
		if n, err := windows.GetShortPathName(long, &buffer[0], uint32(len(buffer))); err == nil && n > 0 {
			short = filepath.Base(windows.UTF16ToString(buffer))
		}
	}
	for _, test := range []struct {
		path, user, password string
		status               int
		body                 string
	}{
		{"/open.txt", "", "", 200, "open"},
		{"/administration/secret.txt", "", "", 401, "unauthorized\n"},
		{"/administration/secret.txt", "admin", "wrong", 401, "unauthorized\n"},
		{"/administration/secret.txt", "admin", "setup", 200, "secret"},
		{"/administration/secret.txt", "toor", "PaSs", 200, "secret"},
		{"/ADMINISTRATION/secret.txt", "", "", 401, "unauthorized\n"},
		{"/x/../administration/secret.txt", "", "", 401, "unauthorized\n"},
		{"/administration/deeper/x.txt", "admin", "setup", 401, "unauthorized\n"},
		{"/administration/deeper/x.txt", "deep", "er", 200, "deeper"},
		{"/" + short + "/secret.txt", "", "", 401, "unauthorized\n"},
		{"/missing", "", "", 404, "nothing here"},
	} {
		if test.path == "//secret.txt" {
			continue
		}
		status, body, header := ask(test.path, test.user, test.password)
		if status != test.status || body != test.body {
			t.Errorf("%s as %q: %d %q; want %d %q", test.path, test.user, status, body, test.status, test.body)
		}
		if status == 401 && header.Get("WWW-Authenticate") != `Basic realm="here"` {
			t.Errorf("%s asks with %q", test.path, header.Get("WWW-Authenticate"))
		}
	}
	if _, _, header := ask("/odd.zzz", "", ""); header.Get("Content-Type") != "text/odd" {
		t.Errorf("odd.zzz is %q", header.Get("Content-Type"))
	}
	config.denyRest = true
	if status, _, _ := ask("/open.txt", "", ""); status != 403 {
		t.Errorf("an address kept out got %d", status)
	}
}
