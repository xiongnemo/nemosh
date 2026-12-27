package applets

import "strings"

// httpdTypes is what a file is served as, by how its name ends: busybox's httpd's table and the
// types of a web page's parts and of what is most often downloaded. They were the mime package's,
// which on Windows reads the registry for them, where any program that has been installed may have
// said that .js is text/plain, and a browser runs no script that is served as that.
var httpdTypes = [...]struct{ endings, kind string }{
	{".htm.html", "text/html; charset=utf-8"},
	{".css", "text/css; charset=utf-8"},
	{".js.mjs", "text/javascript; charset=utf-8"},
	{".json.map", "application/json"},
	{".xml", "text/xml; charset=utf-8"},
	{".txt.h.c.cc.cpp", "text/plain; charset=utf-8"},
	{".csv", "text/csv; charset=utf-8"},
	{".wasm", "application/wasm"},
	{".pdf", "application/pdf"},
	{".png", "image/png"},
	{".jpg.jpeg", "image/jpeg"},
	{".gif", "image/gif"},
	{".svg", "image/svg+xml"},
	{".webp", "image/webp"},
	{".avif", "image/avif"},
	{".bmp", "image/bmp"},
	{".ico", "image/x-icon"},
	{".woff", "font/woff"},
	{".woff2", "font/woff2"},
	{".ttf", "font/ttf"},
	{".otf", "font/otf"},
	{".mp3", "audio/mpeg"},
	{".wav", "audio/wav"},
	{".ogg", "audio/ogg"},
	{".mid.midi", "audio/midi"},
	{".mp4", "video/mp4"},
	{".webm", "video/webm"},
	{".avi", "video/x-msvideo"},
	{".qt.mov", "video/quicktime"},
	{".mpe.mpeg", "video/mpeg"},
	{".zip", "application/zip"},
	{".gz.tgz", "application/gzip"},
	{".tar", "application/x-tar"},
}

// typeOfExtension is the type of a name that ends in extension, its dot with it, or "".
func typeOfExtension(extension string) string {
	if len(extension) < 2 {
		return ""
	}
	extension = strings.ToLower(extension) + "."
	for _, row := range httpdTypes {
		if strings.Contains(row.endings+".", extension) {
			return row.kind
		}
	}
	return ""
}
