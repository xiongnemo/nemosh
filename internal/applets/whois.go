package applets

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/xiongnemo/nemosh/internal/netio"
)

// whois, busybox's (networking/whois.c): IANA is asked first, or the server -h names, and the
// registry its answer refers to after it, and so on to the last, whose answer alone is shown; with -i
// each on the way is too. Each query is said first, `[Querying whois.iana.org:43 'x.com']`. A server
// that answers `x.com` with no domain in it is asked again as `domain x.com`, which some want.
//
// The answer of the first server was printed and its referral left to the reader, -i taken and
// ignored, and a table of ten registries stood in for asking IANA.

const (
	whoisServer = "whois.iana.org"
	whoisPort   = "43"
	// whoisReferrals bounds a chain of servers that refer to each other, which busybox follows for
	// ever.
	whoisReferrals = 10
)

func newWhoisApplet() Applet {
	return simpleApplet{name: "whois", runContext: func(ctx context.Context, args []string, _ io.Reader, stdout, _ io.Writer) error {
		options, operands, err := parseAppletOptions(ctx, args, "i", "hp")
		if err != nil {
			return err
		}
		if len(operands) == 0 {
			return fmt.Errorf("a name to look up is required")
		}
		query := whoisQuery{output: stdout, all: options.has('i'), referralPort: whoisPort}
		server, port := whoisServer, whoisPort
		if options.has('h') {
			server = options.value('h')
		}
		if options.has('p') {
			port = options.value('p')
		}
		for _, name := range operands {
			if err := query.follow(ctx, server, port, name); err != nil {
				return err
			}
		}
		return nil
	}}
}

type whoisQuery struct {
	output io.Writer
	// all is -i: what each server on the way said, and not the last alone.
	all bool
	// referralPort is the port a referral is to, which is 43 but in a test.
	referralPort string
}

// follow asks server, and then whoever it refers to.
func (q whoisQuery) follow(ctx context.Context, server, port, name string) error {
	for range whoisReferrals {
		next, err := q.ask(ctx, server, port, name)
		if err != nil || next == "" {
			return err
		}
		if _, err := fmt.Fprintf(q.output, "[Redirected to %s]\n", next); err != nil {
			return err
		}
		server, port = next, q.referralPort
	}
	return errors.New("too many referrals")
}

// ask asks one server, prints its answer unless it refers to another, and answers with that other.
func (q whoisQuery) ask(ctx context.Context, server, port, name string) (string, error) {
	var answer []byte
	found, referral := false, ""
	for _, prefix := range [...]string{"", "domain "} {
		if _, err := fmt.Fprintf(q.output, "[Querying %s:%s '%s%s']\n", server, port, prefix, name); err != nil {
			return "", err
		}
		var err error
		if answer, err = whoisAnswer(ctx, server, port, prefix+name); err != nil {
			return "", err
		}
		if found, referral = readWhoisAnswer(answer); found {
			break
		}
	}
	// A server that names itself refers to nobody.
	if strings.EqualFold(referral, server) {
		referral = ""
	}
	if referral != "" && !q.all {
		return referral, nil
	}
	_, err := fmt.Fprintf(q.output, "[%s]\n%s", server, answer)
	return referral, err
}

// whoisAnswer is what a server says to one line. The protocol is that line in, everything back, close.
func whoisAnswer(ctx context.Context, server, port, line string) ([]byte, error) {
	connection, err := netio.Dial(ctx, server, port, netcatDialTimeout)
	if err != nil {
		return nil, fmt.Errorf("cannot reach %s: %v", netio.JoinHostPort(server, port), err)
	}
	defer connection.Close()
	if _, err := fmt.Fprintf(connection, "%s\r\n", line); err != nil {
		return nil, err
	}
	var answer bytes.Buffer
	lines := bufio.NewScanner(connection)
	lines.Buffer(make([]byte, 0, 4096), maxTextLine)
	for lines.Scan() {
		answer.WriteString(strings.TrimRight(lines.Text(), "\r"))
		answer.WriteByte('\n')
	}
	return answer.Bytes(), lines.Err()
}

// readWhoisAnswer is whether an answer is about a domain, or a range of addresses, which busybox does
// not look for, and the server it refers to: the first `whois:` or `whois server:` after its name.
func readWhoisAnswer(answer []byte) (found bool, referral string) {
	for _, line := range strings.Split(string(answer), "\n") {
		line = strings.ToLower(strings.TrimSpace(line))
		if !found {
			for _, prefix := range [...]string{"domain:", "domain name:", "inetnum:", "inet6num:"} {
				found = found || strings.HasPrefix(line, prefix)
			}
			continue
		}
		for _, prefix := range [...]string{"whois server:", "whois:"} {
			if server, ok := strings.CutPrefix(line, prefix); ok {
				return true, strings.TrimSpace(server)
			}
		}
	}
	return found, ""
}
