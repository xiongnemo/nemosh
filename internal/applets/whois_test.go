package applets

import (
	"bufio"
	"bytes"
	"context"
	"net"
	"strings"
	"testing"
)

// whoisServerAt answers each query with what answer says, and gives the port it is at.
func whoisServerAt(t *testing.T, answer func(query string) string) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			line, _ := bufio.NewReader(connection).ReadString('\n')
			_, _ = connection.Write([]byte(answer(strings.TrimSpace(line))))
			connection.Close()
		}
	}()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	return port
}

// Each output is busybox-w32's, measured against such a server: a referral is followed and only the
// last answer shown, or every one with -i, and a server that finds no domain is asked again.
func TestWhois_followsAReferral(t *testing.T) {
	registry := whoisServerAt(t, func(query string) string {
		return "Domain Name: " + strings.ToUpper(query) + "\r\nstatus: ok\r\n"
	})
	root := whoisServerAt(t, func(query string) string {
		return "domain: COM\r\nwhois: localhost\r\n"
	})
	for all, want := range map[bool]string{
		false: "[Querying 127.0.0.1:" + root + " 'x.com']\n[Redirected to localhost]\n[Querying localhost:" + registry + " 'x.com']\n" +
			"[localhost]\nDomain Name: X.COM\nstatus: ok\n",
		true: "[Querying 127.0.0.1:" + root + " 'x.com']\n[127.0.0.1]\ndomain: COM\nwhois: localhost\n[Redirected to localhost]\n" +
			"[Querying localhost:" + registry + " 'x.com']\n[localhost]\nDomain Name: X.COM\nstatus: ok\n",
	} {
		var output bytes.Buffer
		query := whoisQuery{output: &output, all: all, referralPort: registry}
		if err := query.follow(context.Background(), "127.0.0.1", root, "x.com"); err != nil || output.String() != want {
			t.Errorf("all %v: %q, %v; want %q", all, output.String(), err, want)
		}
	}
	shy := whoisServerAt(t, func(query string) string {
		if !strings.HasPrefix(query, "domain ") {
			return "nothing\r\n"
		}
		return "domain: x\r\n"
	})
	whois, _ := DefaultRegistry.Lookup("whois")
	var output bytes.Buffer
	err := whois.Run(context.Background(), []string{"-h", "127.0.0.1", "-p", shy, "x"}, strings.NewReader(""), &output, &output)
	want := "[Querying 127.0.0.1:" + shy + " 'x']\n[Querying 127.0.0.1:" + shy + " 'domain x']\n[127.0.0.1]\ndomain: x\n"
	if err != nil || output.String() != want {
		t.Errorf("whois -h: %q, %v; want %q", output.String(), err, want)
	}
	// Two servers that refer to each other are not followed for ever.
	circle := whoisServerAt(t, func(string) string { return "domain: x\nwhois: localhost.\n" })
	query := whoisQuery{output: &output, referralPort: circle}
	if err := query.follow(context.Background(), "127.0.0.1", circle, "x"); err != nil {
		t.Errorf("a server that refers to itself: %v", err)
	}
}
