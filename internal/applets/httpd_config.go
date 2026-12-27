package applets

import (
	"bufio"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/netip"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// httpdConfig is busybox's httpd.conf, -c's FILE, a line each:
//
//	H:/serverroot      the directory served, over -h's
//	A:10.0.0.0/25      let these addresses in: an address, one with a mask or its length, or the
//	D:*                beginning of one, `172.20.`; D keeps them out, and D:* all that A does not name
//	E404:/e404.html    what to say in place of an error's own words
//	I:index.html       what is shown for a directory that has it
//	/adm:admin:setup   who may read what is under /adm: a line for each user
//	.au:audio/basic    the type of a file by its name's end
//
// A line that would run a program, *.php:/path/php, or stand before another server, P:/url:host, is
// refused, as no CGI is run here, and so is a password that is * or encrypted, there being no
// /etc/passwd and no crypt.
type httpdConfig struct {
	home, index, realm string
	rules              []httpdRule
	denyRest           bool
	errorPages         map[int]string
	accounts           []httpdAccount
	types              map[string]string
}

type httpdRule struct {
	allow  bool
	prefix netip.Prefix
}

type httpdAccount struct{ path, user, password string }

func readHttpdConfig(ctx context.Context, path string, stdin io.Reader, config *httpdConfig) error {
	return eachTextInput(ctx, []string{path}, stdin, func(reader io.Reader) error {
		scanner := bufio.NewScanner(reader)
		for number := 1; scanner.Scan(); number++ {
			line, _, _ := strings.Cut(scanner.Text(), "#")
			if line = strings.TrimSpace(line); line == "" {
				continue
			}
			if err := config.line(line); err != nil {
				return fmt.Errorf("config error '%s' in '%s' line %d", err, path, number)
			}
		}
		return scanner.Err()
	})
}

func (c *httpdConfig) line(line string) error {
	name, value, found := strings.Cut(line, ":")
	if !found || name == "" {
		return fmt.Errorf("%s", line)
	}
	switch first := name[0]; {
	case first == '/':
		user, password, ok := strings.Cut(value, ":")
		if !ok || user == "*" || password == "*" || strings.HasPrefix(password, "$") {
			return fmt.Errorf("%s: a user and a plain password are wanted", line)
		}
		c.accounts = append(c.accounts, httpdAccount{path: strings.TrimRight(name, "/"), user: user, password: password})
	case first == '.':
		c.types[strings.ToLower(name)] = value
	case first == '*' || first == 'P' || first == 'p':
		return fmt.Errorf("%s: no program is run here, nor another server asked", line)
	case first == 'H' || first == 'h':
		c.home = value
	case first == 'I' || first == 'i':
		c.index = value
	case first == 'E' || first == 'e':
		status, err := strconv.Atoi(strings.TrimSpace(name[1:]))
		if err != nil {
			return fmt.Errorf("%s", line)
		}
		c.errorPages[status] = value
	case first == 'A' || first == 'a' || first == 'D' || first == 'd':
		allow := first == 'A' || first == 'a'
		if value == "*" {
			c.denyRest = c.denyRest || !allow
			return nil
		}
		prefix, err := httpdAddressPrefix(value)
		if err != nil {
			return fmt.Errorf("%s: %v", line, err)
		}
		c.rules = append(c.rules, httpdRule{allow: allow, prefix: prefix})
	default:
		return fmt.Errorf("%s", line)
	}
	return nil
}

// httpdAddressPrefix reads an address, one with a mask, 255.255.0.0 or 16, or the beginning of one.
func httpdAddressPrefix(text string) (netip.Prefix, error) {
	address, mask, masked := strings.Cut(text, "/")
	bits := 32
	if parts := strings.Split(strings.TrimRight(address, "."), "."); !strings.Contains(address, ":") && len(parts) < 4 {
		bits = 8 * len(parts)
		address = strings.Join(parts, ".") + strings.Repeat(".0", 4-len(parts))
	}
	parsed, err := netip.ParseAddr(address)
	if err != nil {
		return netip.Prefix{}, fmt.Errorf("not an address")
	}
	if parsed.Is6() {
		bits = 128
	}
	if masked {
		if wide, err := netip.ParseAddr(mask); err == nil && wide.Is4() {
			bits = 0
			for _, part := range wide.As4() {
				for ; part&0x80 != 0; part <<= 1 {
					bits++
				}
			}
		} else if bits, err = xatouRange(mask, 0, parsed.BitLen()); err != nil {
			return netip.Prefix{}, err
		}
	}
	return parsed.Prefix(bits)
}

// admits is whether an address may ask: busybox's order, a rule that keeps it out before one that
// lets it in, and D:* last.
func (c *httpdConfig) admits(remote string) bool {
	text := remote
	if host, err := netip.ParseAddrPort(remote); err == nil {
		text = host.Addr().Unmap().WithZone("").String()
	}
	address, err := netip.ParseAddr(text)
	if err != nil {
		return len(c.rules) == 0 && !c.denyRest
	}
	allowed := false
	for _, rule := range c.rules {
		if !rule.prefix.Contains(address) {
			continue
		}
		if !rule.allow {
			return false
		}
		allowed = true
	}
	return allowed || !c.denyRest
}

// permits is whether what the request says of its user opens path: with no line about it anyone's
// does, and otherwise one of the lines about the longest beginning of it.
func (c *httpdConfig) permits(path, authorization string) bool {
	longest := -1
	for _, account := range c.accounts {
		if underHttpdPath(path, account.path) {
			longest = max(longest, len(account.path))
		}
	}
	if longest < 0 {
		return true
	}
	scheme, encoded, _ := strings.Cut(authorization, " ")
	given, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil || !strings.EqualFold(scheme, "Basic") {
		return false
	}
	permitted := false
	for _, account := range c.accounts {
		if len(account.path) == longest && underHttpdPath(path, account.path) && sameSecret(string(given), account.user+":"+account.password) {
			permitted = true
		}
	}
	return permitted
}

// permits is the configuration's answer for the path asked for, and for the one it turns out to be:
// Windows opens SECRET~1 for a directory whose name is longer, and a link inside the directory
// served may lead to one of its others.
func (h *httpdHandler) permits(request httpRequest) bool {
	if len(h.config.accounts) == 0 {
		return true
	}
	if !h.config.permits(path.Clean("/"+request.path), request.authorization) {
		return false
	}
	target, err := h.resolve(request.path)
	if err != nil {
		return true
	}
	root, rootErr := filepath.EvalSymlinks(h.root)
	real, err := filepath.EvalSymlinks(target)
	if err != nil || rootErr != nil {
		// Not there, which is what is said of it next.
		return true
	}
	under, err := filepath.Rel(root, real)
	if err != nil || strings.HasPrefix(under, "..") {
		return true
	}
	return h.config.permits(path.Clean("/"+filepath.ToSlash(under)), request.authorization)
}

// underHttpdPath is whether a request's path is an account's, or under it. Windows opens /ADM as /adm,
// and /adm. too, so the case is passed over and the path is the cleaned one.
func underHttpdPath(path, prefix string) bool {
	return len(path) >= len(prefix) && strings.EqualFold(path[:len(prefix)], prefix) && (len(path) == len(prefix) || path[len(prefix)] == '/')
}

// sameSecret compares two strings in a time that says nothing of where they differ.
func sameSecret(left, right string) bool {
	difference := len(left) ^ len(right)
	for index := range len(left) {
		difference |= int(left[index]) ^ int(right[index%max(len(right), 1)])
	}
	return difference == 0 && len(left) == len(right)
}

// errorPage is the file the configuration has for an error, or "".
func (c *httpdConfig) errorPage(root string, status int) string {
	name := c.errorPages[status]
	if name == "" {
		return ""
	}
	if filepath.IsAbs(name) {
		return name
	}
	page := filepath.Join(root, filepath.FromSlash(name))
	if _, err := os.Stat(page); err != nil {
		return ""
	}
	return page
}
