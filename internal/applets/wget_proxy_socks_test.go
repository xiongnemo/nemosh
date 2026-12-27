package applets

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
)

// A socks5:// proxy is asked for the host by name, with the user and password its URL has, and what
// the server says comes back through it.
func TestWget_goesThroughASocksProxy(t *testing.T) {
	for _, test := range []struct {
		name, environ, url string
		method, reply      byte
		asked, want, says  string
	}{
		{name: "a name", environ: "http_proxy=socks5://%s", url: "http://example.invalid:81/x", asked: "\x05\x01\x00\x03\x0fexample.invalid\x00Q", want: "through\n"},
		{name: "an address", environ: "http_proxy=socks5h://%s", url: "http://192.0.2.7/x", asked: "\x05\x01\x00\x01\xc0\x00\x02\x07\x00P", want: "through\n"},
		{name: "an IPv6 address", environ: "http_proxy=socks5://%s", url: "http://[2001:db8::1]/x", asked: "\x05\x01\x00\x04\x20\x01\x0d\xb8" + strings.Repeat("\x00", 11) + "\x01\x00P", want: "through\n"},
		{name: "a user", environ: "http_proxy=socks5://who:secret@%s", url: "http://example.invalid/x", method: 2, asked: "\x01\x03who\x06secret\x05\x01\x00\x03\x0fexample.invalid\x00P", want: "through\n"},
		{name: "refused", environ: "http_proxy=socks5://%s", url: "http://example.invalid/x", reply: 5, asked: "\x05\x01\x00\x03\x0fexample.invalid\x00P", says: "SOCKS proxy: connection refused"},
		{name: "wanting a user", environ: "http_proxy=socks5://%s", url: "http://example.invalid/x", method: 2, says: "the SOCKS proxy wants a user and a password"},
	} {
		t.Run(test.name, func(t *testing.T) {
			asked := make(chan string, 1)
			proxy := fakeSocks(t, test.method, test.reply, strings.Contains(test.environ, "@"), len(test.asked), asked)
			out, err := runWgetWith(t, []string{fmt.Sprintf(test.environ, proxy)}, "-q", "-O", "-", test.url)
			if test.says != "" {
				if err == nil || !strings.Contains(err.Error(), test.says) {
					t.Fatalf("got %v, want %q", err, test.says)
				}
			} else if err != nil || out != test.want {
				t.Fatalf("got %q, %v, want %q", out, err, test.want)
			}
			if got := <-asked; got != test.asked {
				t.Fatalf("the proxy was asked %q, want %q", got, test.asked)
			}
		})
	}
}

// fakeSocks is a SOCKS proxy for one connection: it chooses method, reads length bytes of what it is
// asked, answers reply, and is itself the server behind it.
func fakeSocks(t *testing.T, method, reply byte, users bool, length int, asked chan<- string) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			asked <- err.Error()
			return
		}
		defer conn.Close()
		reader := bufio.NewReader(conn)
		greeting := 3
		if users {
			greeting = 4
		}
		_, _ = io.CopyN(io.Discard, reader, int64(greeting))
		_, _ = conn.Write([]byte{5, method})
		request := make([]byte, length)
		if method == 2 && users {
			// The user's part, and its verdict, before the request itself.
			part := 3 + len("who") + len("secret")
			_, _ = io.ReadFull(reader, request[:part])
			_, _ = conn.Write([]byte{1, 0})
			request = request[:part+copy(request[part:], readExactly(reader, length-part))]
		} else {
			request = readExactly(reader, length)
		}
		asked <- string(request)
		if length == 0 {
			return
		}
		_, _ = conn.Write(append([]byte{5, reply, 0, 3, 4}, "host\x00\x01"...))
		if reply != 0 {
			return
		}
		for line, err := reader.ReadString('\n'); err == nil && line != "\r\n"; line, err = reader.ReadString('\n') {
		}
		fmt.Fprint(conn, "HTTP/1.0 200 OK\r\nContent-Length: 8\r\n\r\nthrough\n")
	}()
	return listener.Addr().String()
}

func readExactly(reader io.Reader, count int) []byte {
	read := make([]byte, count)
	n, _ := io.ReadFull(reader, read)
	return read[:n]
}
