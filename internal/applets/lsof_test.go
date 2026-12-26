package applets

import (
	"bytes"
	"context"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/xiongnemo/nemosh/internal/netio"
	"github.com/xiongnemo/nemosh/internal/proc"
)

// lsofFixture is a machine with a web server, a browser and a resolver, and a file two of them have open.
func lsofFixture(t *testing.T) (lsofSource, string) {
	t.Helper()
	address := func(text string) netip.AddrPort { return netip.MustParseAddrPort(text) }
	file := filepath.Join(t.TempDir(), "log.txt")
	if err := os.WriteFile(file, []byte("12345"), 0o600); err != nil {
		t.Fatal(err)
	}
	return lsofSource{
		sockets: func() ([]netio.Socket, error) {
			return []netio.Socket{
				{Protocol: "tcp", Local: address("192.168.1.5:50000"), Peer: address("140.82.112.4:443"), State: netio.TCPEstablished, PID: 3000},
				{Protocol: "tcp", Local: address("0.0.0.0:8080"), Peer: address("0.0.0.0:0"), State: netio.TCPListen, PID: 1200},
				{Protocol: "tcp", Local: address("[::]:8080"), Peer: address("[::]:0"), State: netio.TCPListen, PID: 1200},
				{Protocol: "tcp", Local: address("127.0.0.1:8080"), Peer: address("127.0.0.1:50001"), State: netio.TCPEstablished, PID: 1200},
				{Protocol: "tcp", Local: address("192.168.1.5:50009"), Peer: address("140.82.112.4:443"), State: netio.TCPTimeWait},
				{Protocol: "udp", Local: address("0.0.0.0:5353"), Peer: address("0.0.0.0:0"), PID: 2000},
			}, nil
		},
		processes: func() (map[int]string, error) {
			return map[int]string{1200: "web server.exe", 3000: "chrome.exe", 2000: "svchost.exe"}, nil
		},
		owner:    func(pid int) string { return map[int]string{1200: "ann", 3000: "ann"}[pid] },
		services: func(port uint16, _ string) string { return map[uint16]string{443: "https"}[port] },
		lookup: func(_ context.Context, host string) ([]netip.Addr, error) {
			if host == "localhost" {
				host = "127.0.0.1"
			}
			found, err := netip.ParseAddr(host)
			return []netip.Addr{found}, err
		},
		users: func(string) ([]int, error) { return []int{3000, 1200}, nil },
	}, file
}

// `lsof -i :PORT` is who has a port, and `lsof FILE` who has a file, in lsof's columns, so that
// `lsof -i :3000 | awk 'NR>1{print $2}'` and `kill $(lsof -t -i:3000)` do what they do elsewhere.
// There was no lsof.
func TestLsof_saysWhoHasAPortOrAFile(t *testing.T) {
	source, file := lsofFixture(t)
	for _, test := range []struct {
		args string
		want string
		fail bool
	}{
		{args: "-i :8080", want: "web\\x20server.exe 1200 ann - IPv4 - - TCP *:8080 (LISTEN)\n" +
			"web\\x20server.exe 1200 ann - IPv6 - - TCP *:8080 (LISTEN)\n" +
			"web\\x20server.exe 1200 ann - IPv4 - - TCP 127.0.0.1:8080->127.0.0.1:50001 (ESTABLISHED)\n"},
		{args: "-i:443", want: "chrome.exe 3000 ann - IPv4 - - TCP 192.168.1.5:50000->140.82.112.4:https (ESTABLISHED)\n"},
		{args: "-nPi :https", want: "chrome.exe 3000 ann - IPv4 - - TCP 192.168.1.5:50000->140.82.112.4:443 (ESTABLISHED)\n"},
		{args: "-iUDP", want: "svchost.exe 2000 - - IPv4 - - UDP *:5353\n"},
		{args: "-i 6tcp:8000-9000", want: "web\\x20server.exe 1200 ann - IPv6 - - TCP *:8080 (LISTEN)\n"},
		{args: "-i @localhost:1,8080", want: "web\\x20server.exe 1200 ann - IPv4 - - TCP 127.0.0.1:8080->127.0.0.1:50001 (ESTABLISHED)\n"},
		{args: "-i @[::]:8080", want: "web\\x20server.exe 1200 ann - IPv6 - - TCP *:8080 (LISTEN)\n"},
		{args: "-t -i:8080 -i:443", want: "1200\n3000\n"},
		{args: "-t -i", want: "1200\n2000\n3000\n"},
		{args: "-ti -sTCP:LISTEN", want: "1200\n2000\n"},
		{args: "-t -iTCP -sTCP:^LISTEN,^CLOSE", want: "1200\n3000\n"},
		{args: "-a -t -i -p 3000,2000", want: "2000\n3000\n"},
		{args: "-a -t -i -p ^3000", want: "1200\n2000\n"},
		{args: "-a -t -i -c CHR", want: "3000\n"},
		{args: "-a -t -i -u ann", want: "1200\n3000\n"},
		{args: "FILE", want: "web\\x20server.exe 1200 ann - REG - 5 - FILE\nchrome.exe 3000 ann - REG - 5 - FILE\n"},
		{args: "-t FILE", want: "1200\n3000\n"},
		{args: "-t -i:8080 -i:9", want: "1200\n", fail: true},
		{args: "-t -i:9", fail: true},
		{args: "-i:9", fail: true},
	} {
		var args []string
		for _, word := range strings.Fields(test.args) {
			args = append(args, strings.ReplaceAll(word, "FILE", file))
		}
		var stdout, stderr bytes.Buffer
		err := runLsof(context.Background(), args, source, &stdout, &stderr)
		var got []string
		for index, line := range strings.SplitAfter(stdout.String(), "\n") {
			if fields := strings.Fields(line); len(fields) > 0 {
				if index == 0 && fields[0] == "COMMAND" {
					continue
				}
				got = append(got, strings.Join(fields, " ")+"\n")
			}
		}
		if text := strings.ReplaceAll(strings.Join(got, ""), file, "FILE"); text != test.want || (err != nil) != test.fail || stderr.Len() > 0 {
			t.Errorf("lsof %s printed\n%s%v %s\nwant\n%s", test.args, text, err, stderr.String(), test.want)
		}
	}
	var stdout bytes.Buffer
	if err := runLsof(context.Background(), []string{"-i:443"}, source, &stdout, &stdout); err != nil {
		t.Fatal(err)
	}
	want := "COMMAND     PID USER FD TYPE DEVICE SIZE/OFF NODE NAME\n" +
		"chrome.exe 3000  ann  - IPv4      -        -  TCP 192.168.1.5:50000->140.82.112.4:https (ESTABLISHED)\n"
	if stdout.String() != want {
		t.Errorf("the columns are\n%swant\n%s", stdout.String(), want)
	}
}

func TestLsof_refusesWhatWindowsDoesNotTell(t *testing.T) {
	source, file := lsofFixture(t)
	for args, want := range map[string]string{
		"": "only an administrator's tools", "-p 1200": "only an administrator's tools", "-i -p 1200": "only an administrator's tools",
		"-i sctp": "unknown protocol name (sctp)", "-i :nosuch": "unacceptable port specification", "-i :9-1": "unacceptable port specification",
		"-i :70000": "unacceptable port specification", "-i @nohost": "can't find the address of nohost", "-s -i": "-sTCP:LISTEN",
		"+D .": "only the options with a dash", "-F": "unknown option -- F", "-a -i -p": "option requires an argument -- p",
	} {
		var stdout, stderr bytes.Buffer
		if err := runLsof(context.Background(), strings.Fields(args), source, &stdout, &stderr); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("lsof %s: %v, want %q", args, err, want)
		}
	}
	for name, want := range map[string]string{file + ".no": "status error on", filepath.Dir(file): "who has a directory open"} {
		var stdout, stderr bytes.Buffer
		err := runLsof(context.Background(), []string{name}, source, &stdout, &stderr)
		if status, ok := StatusCode(err); !ok || status != 1 || !strings.Contains(stderr.String(), want) {
			t.Errorf("lsof %s: %v, %q; want status 1 and %q", name, err, stderr.String(), want)
		}
	}
}

// The Restart Manager names this process for a file it has open, and nobody once it is closed.
func TestLsof_findsAFileThisProcessHasOpen(t *testing.T) {
	name := filepath.Join(t.TempDir(), "open.txt")
	file, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	pids, err := proc.FileUsers(name)
	file.Close()
	if err != nil || len(pids) != 1 || pids[0] != os.Getpid() {
		t.Errorf("an open file's users are %v, %v; want %s", pids, err, strconv.Itoa(os.Getpid()))
	}
	if pids, err = proc.FileUsers(name); err != nil || len(pids) != 0 {
		t.Errorf("a closed file's users are %v, %v; want none", pids, err)
	}
}
