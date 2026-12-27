package applets

import "testing"

// A page's parts are served as what a browser takes them for, whatever the registry has been told of
// their extensions, and a name httpd does not know is left to what its bytes look like.
func TestTypeOfExtension(t *testing.T) {
	for extension, want := range map[string]string{
		".html": "text/html; charset=utf-8", ".HTM": "text/html; charset=utf-8",
		".js": "text/javascript; charset=utf-8", ".mjs": "text/javascript; charset=utf-8", ".json": "application/json",
		".css": "text/css; charset=utf-8", ".c": "text/plain; charset=utf-8", ".cc": "text/plain; charset=utf-8",
		".svg": "image/svg+xml", ".jpeg": "image/jpeg", ".woff": "font/woff", ".woff2": "font/woff2",
		".mov": "video/quicktime", ".gz": "application/gzip",
		"": "", ".": "", ".ht": "", ".s": "", ".docx": "", ".tm": "",
	} {
		if got := typeOfExtension(extension); got != want {
			t.Errorf("typeOfExtension(%q) = %q, want %q", extension, got, want)
		}
	}
}
