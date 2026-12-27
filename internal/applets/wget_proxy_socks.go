package applets

import (
	"fmt"
	"io"
	"net/netip"
	"net/url"
	"strconv"

	"github.com/xiongnemo/nemosh/internal/netio"
)

// openProxy makes conn, just opened to proxy, the connection a request to host goes over: TLS to an
// https:// proxy, and through a socks5:// one the way to the host itself, which direct says.
func (r wgetRequest) openProxy(conn netio.Conn, proxy *url.URL, host, port string) (opened netio.Conn, direct bool, err error) {
	switch proxy.Scheme {
	case "https":
		opened, err = netio.Client(conn, proxy.Hostname())
		return opened, false, err
	case "socks5", "socks5h":
		return conn, true, r.socksConnect(conn, proxy, host, port)
	}
	return conn, false, nil
}

// socksReplies are RFC 1928's reasons, from 1.
var socksReplies = [...]string{"general failure", "connection not allowed", "network unreachable", "host unreachable",
	"connection refused", "TTL expired", "command not supported", "address type not supported"}

// socksConnect asks a SOCKS 5 proxy (RFC 1928) for a connection to host, which the proxy looks up,
// with the user and password of its URL (RFC 1929) if it has them.
func (r wgetRequest) socksConnect(conn netio.Conn, proxy *url.URL, host, port string) error {
	reader := &timedReader{conn: conn, timeout: r.timeout}
	// Read to the byte: what follows the answer is the server's.
	read := func(count int) ([]byte, error) {
		reply := make([]byte, count)
		if _, err := io.ReadFull(reader, reply); err != nil {
			return nil, fmt.Errorf("SOCKS proxy: %v", err)
		}
		return reply, nil
	}
	exchange := func(request []byte, answer int) ([]byte, error) {
		if _, err := conn.Write(request); err != nil {
			return nil, err
		}
		return read(answer)
	}
	greeting := []byte{5, 1, 0}
	if proxy.User != nil {
		greeting = []byte{5, 2, 0, 2}
	}
	chosen, err := exchange(greeting, 2)
	if err != nil {
		return err
	}
	switch {
	case chosen[0] != 5:
		return fmt.Errorf("the proxy does not speak SOCKS 5")
	case chosen[1] == 2 && proxy.User != nil:
		user := proxy.User.Username()
		password, _ := proxy.User.Password()
		if len(user) > 255 || len(password) > 255 {
			return fmt.Errorf("the SOCKS proxy's user or password is too long")
		}
		request := append([]byte{1, byte(len(user))}, user...)
		request = append(append(request, byte(len(password))), password...)
		if verdict, err := exchange(request, 2); err != nil {
			return err
		} else if verdict[1] != 0 {
			return fmt.Errorf("the SOCKS proxy refused the user or the password")
		}
	case chosen[1] != 0:
		return fmt.Errorf("the SOCKS proxy wants a user and a password")
	}
	request := []byte{5, 1, 0}
	switch address, err := netip.ParseAddr(host); {
	case err == nil && address.Unmap().Is4():
		request = append(append(request, 1), address.Unmap().AsSlice()...)
	case err == nil:
		request = append(append(request, 4), address.AsSlice()...)
	case len(host) > 255:
		return fmt.Errorf("the host's name is too long for a SOCKS proxy")
	default:
		request = append(append(request, 3, byte(len(host))), host...)
	}
	number, err := strconv.ParseUint(port, 10, 16)
	if err != nil {
		return fmt.Errorf("bad port %q", port)
	}
	reply, err := exchange(append(request, byte(number>>8), byte(number)), 5)
	if err != nil {
		return err
	}
	if code := int(reply[1]); code != 0 {
		reason := fmt.Sprintf("error %d", code)
		if code <= len(socksReplies) {
			reason = socksReplies[code-1]
		}
		return fmt.Errorf("SOCKS proxy: %s", reason)
	}
	// The address it connected from, whose first byte is read, and its port.
	rest := 3
	switch reply[3] {
	case 3:
		rest = int(reply[4])
	case 4:
		rest = 15
	}
	_, err = read(rest + 2)
	return err
}
