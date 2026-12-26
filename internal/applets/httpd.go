package applets

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/xiongnemo/nemosh/internal/netio"
)

// httpd: serve a directory over HTTP.
//
// The only *listening* applet here, so its safety argument is stated rather than
// assumed:
//
//   - **It binds 127.0.0.1 unless -a says otherwise.** busybox binds every
//     interface by default. Reaching the network is a decision, and the common use
//     -- moving a file between two windows on one machine -- does not need it.
//   - **No CGI.** busybox runs a matching file as a program; that turns a file
//     server into an execution service and there is no way to offer it safely by
//     default.
//   - **Every request path goes through the same containment helper the archivers
//     use**, so a request cannot escape the served root, name a Windows device, or
//     reach a `..` after normalisation. A URL is untrusted input naming a
//     destination, exactly like an archive entry.
//   - -c FILE is busybox's httpd.conf, without what would run a program: who may ask, from where and
//     with what password, -r naming what the password is for; see httpd_config.go.
//   - Its parser is the one here a network reaches, so its request line and header are
//     limited; see httpd_request.go, and httpd_serve.go for the server.

func newHttpdApplet() Applet {
	return simpleApplet{name: "httpd", runContext: func(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
		options, operands, err := parseAppletOptions(ctx, args, "fv", "phadecr")
		if err != nil {
			return err
		}
		if len(operands) > 0 {
			return fmt.Errorf("extra operand '%s'", operands[0])
		}
		// busybox's two other uses: a string decoded from a URL, or encoded for a page. Neither
		// ends its line, so the answer is the string and nothing else.
		if options.has('d') {
			_, err := io.WriteString(stdout, httpdDecode(options.value('d')))
			return err
		}
		if options.has('e') {
			_, err := io.WriteString(stdout, httpdEncode(options.value('e')))
			return err
		}
		config := &httpdConfig{home: options.value('h'), index: "index.html", realm: "Web Server Authentication",
			errorPages: map[int]string{}, types: map[string]string{}}
		if options.has('r') {
			config.realm = options.value('r')
		}
		if options.has('c') {
			if err := readHttpdConfig(ctx, options.value('c'), stdin, config); err != nil {
				return err
			}
		}
		home := config.home
		if home == "" {
			home = "."
		}
		root, err := resolveHostPath(ProcessViewFromContext(ctx), home)
		if err != nil {
			return operandFailure(home, err)
		}
		if info, err := os.Stat(root); err != nil || !info.IsDir() {
			return fmt.Errorf("%s is not a directory to serve", home)
		}
		address, err := httpdAddress(options)
		if err != nil {
			return err
		}
		return serveHTTP(ctx, &httpdHandler{root: root, verbose: options.has('v'), log: stderr, config: config}, address, stdout)
	}}
}

// httpdDecode is text with %XX the byte it names and + a blank. A % that names none is itself.
func httpdDecode(text string) string {
	var out strings.Builder
	for index := 0; index < len(text); index++ {
		char := text[index]
		if char == '+' {
			char = ' '
		} else if char == '%' && index+2 < len(text) {
			if value, err := strconv.ParseUint(text[index+1:index+3], 16, 8); err == nil {
				char = byte(value)
				index += 2
			}
		}
		out.WriteByte(char)
	}
	return out.String()
}

// httpdEncode is text with every byte but a letter or a digit as a character reference.
func httpdEncode(text string) string {
	var out strings.Builder
	for index := 0; index < len(text); index++ {
		if char := text[index]; isWordByte(char) && char != '_' {
			out.WriteByte(char)
		} else {
			fmt.Fprintf(&out, "&#%d;", char)
		}
	}
	return out.String()
}

// httpdAddress builds the bind address. The default host is loopback, and -a is
// how somebody asks for more on purpose.
func httpdAddress(options appletOptions) (string, error) {
	port := options.value('p')
	if port == "" {
		// Not 80: binding a privileged port is a second surprise on top of
		// listening at all, and 8080 is what every other quick server uses.
		port = "8080"
	}
	host := options.value('a')
	if host == "" {
		host = "127.0.0.1"
	}
	if strings.Contains(port, ":") {
		// busybox accepts `-p IP:PORT`, so that spelling still works.
		return port, nil
	}
	return netio.JoinHostPort(host, port), nil
}

func serveHTTP(ctx context.Context, handler *httpdHandler, address string, stdout io.Writer) error {
	host, port, err := netio.SplitHostPort(address)
	if err != nil {
		return err
	}
	listener, err := netio.Listen(host, port)
	if err != nil {
		return fmt.Errorf("cannot listen on %s: %v", address, err)
	}
	defer listener.Close()
	if _, err := fmt.Fprintf(stdout, "serving %s on http://%s/\n", handler.root, listener.Addr()); err != nil {
		return err
	}
	return serveHTTPOn(ctx, listener, handler)
}

type httpdHandler struct {
	root    string
	verbose bool
	log     io.Writer
	// config is what -c says, or nil in a test that needs none.
	config *httpdConfig
}

// resolve turns a request path into a file inside the root, or refuses.
//
// A URL is untrusted input that names a destination, exactly like an archive
// entry, so it goes through the same helper. Two different things happen to a
// hostile path, and the distinction is worth knowing.
func (h *httpdHandler) resolve(requestPath string) (string, error) {
	// Cleaned against "/" first, which *absorbs* a forward-slash traversal rather
	// than refusing it: `/../../etc/passwd` becomes `etc/passwd` and lands inside
	// the root. That is what net/http does and it is safe -- the escape is gone,
	// not merely reported.
	//
	// What cleaning cannot absorb is everything Windows-shaped: a drive letter, a
	// reserved device name, a component Windows would strip a character from, or a
	// backslash, which path.Clean does not treat as a separator at all. Those go
	// to the shared check below.
	cleaned := strings.TrimPrefix(path.Clean("/"+requestPath), "/")
	if cleaned == "" || cleaned == "." {
		return h.root, nil
	}
	safe, err := safeArchivePath(cleaned)
	if err != nil {
		return "", err
	}
	return filepath.Join(h.root, filepath.FromSlash(safe)), nil
}

// writeListing is the directory index: an index.html if there is one, otherwise
// the names.
func (h *httpdHandler) writeListing(out io.Writer, urlPath, target string, head bool) {
	var body string
	name := "index.html"
	if h.config != nil && h.config.index != "" {
		name = h.config.index
	}
	if index := filepath.Join(target, filepath.Base(name)); fileExists(index) {
		data, err := os.ReadFile(index)
		if err != nil {
			writeHTTPError(out, 404, "not found", head)
			return
		}
		body = string(data)
	} else {
		entries, err := os.ReadDir(target)
		if err != nil {
			writeHTTPError(out, 404, "not found", head)
			return
		}
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() {
				name += "/"
			}
			names = append(names, name)
		}
		sort.Strings(names)
		var listing strings.Builder
		fmt.Fprintf(&listing, "<html><body><h1>%s</h1>\n", htmlEscape(urlPath))
		for _, name := range names {
			fmt.Fprintf(&listing, "<a href=\"%s\">%s</a><br>\n", htmlEscape(listingHref(name)), htmlEscape(name))
		}
		listing.WriteString("</body></html>\n")
		body = listing.String()
	}
	fields := []string{"Content-Type: text/html; charset=utf-8", "Content-Length: " + strconv.Itoa(len(body))}
	if writeHTTPHead(out, 200, fields) == nil && !head {
		_, _ = io.WriteString(out, body)
	}
}

// listingHref is a listed name as a link to it: the name percent-encoded as one path segment, a
// directory's slash kept after it. A name is not a URL -- `#` in one began a fragment, `%` an
// escape -- so the listing's links to such names led nowhere.
func listingHref(name string) string {
	if directory, isDirectory := strings.CutSuffix(name, "/"); isDirectory {
		return url.PathEscape(directory) + "/"
	}
	return url.PathEscape(name)
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// htmlEscape is enough for a file name in a link. A name is attacker-controlled
// only in the sense that somebody put it on this disk, but a directory holding a
// file called `<script>` should not run it in the browser of whoever listed it.
func htmlEscape(text string) string {
	replacer := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")
	return replacer.Replace(text)
}
