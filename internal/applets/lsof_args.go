package applets

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/xiongnemo/nemosh/internal/netio"
)

type lsofRequest struct {
	addresses           []lsofAddress
	files               []string
	terse, numericPorts bool
	// states is -s's list for each protocol, and pids, commands and owners -p's, -c's and -u's.
	states                 map[string]lsofList
	pids, commands, owners lsofList
}

// lsofList is a list with commas, whose names with ^ before them are kept out.
type lsofList struct{ in, out []string }

func (l *lsofList) add(text string) {
	for _, item := range strings.Split(text, ",") {
		if name, not := strings.CutPrefix(item, "^"); not {
			l.out = append(l.out, name)
		} else if item != "" {
			l.in = append(l.in, item)
		}
	}
}

// takes is whether a name is in the list, by the match given.
func (l lsofList) takes(matches func(item string) bool) bool {
	return !slices.ContainsFunc(l.out, matches) && (len(l.in) == 0 || slices.ContainsFunc(l.in, matches))
}

// takes is whether -p, -c and -u let a process through. A command is matched at its beginning, as
// lsof's -c has it, in any case, as Windows runs it.
func (r *lsofRequest) takes(pid int, command string, owner func(int) string) bool {
	return r.pids.takes(func(item string) bool { return item == strconv.Itoa(pid) }) &&
		r.commands.takes(func(item string) bool { return strings.HasPrefix(strings.ToLower(command), strings.ToLower(item)) }) &&
		r.owners.takes(func(item string) bool { return strings.EqualFold(item, owner(pid)) })
}

func (r *lsofRequest) inState(socket netio.Socket) bool {
	list, asked := r.states[socket.Protocol]
	return !asked || list.takes(func(item string) bool { return strings.EqualFold(item, lsofState(socket.State)) })
}

// parseLsof reads the options. -i takes what follows it in its word or the next word, unless that is an
// option too, as lsof has it: `lsof -i -P` is every socket.
func parseLsof(ctx context.Context, args []string, source lsofSource) (*lsofRequest, error) {
	request := &lsofRequest{states: map[string]lsofList{}}
	all, narrowed := false, false
	for index := 0; index < len(args); index++ {
		word := args[index]
		if word == "--" {
			request.files = append(request.files, args[index+1:]...)
			break
		}
		if strings.HasPrefix(word, "+") && len(word) > 1 {
			return nil, fmt.Errorf("%s: only the options with a dash are here", word)
		}
		if len(word) < 2 || word[0] != '-' {
			request.files = append(request.files, word)
			continue
		}
		for at := 1; at < len(word); at++ {
			letter, value := word[at], word[at+1:]
			if strings.IndexByte("ispcu", letter) >= 0 {
				if at = len(word); value == "" && index+1 < len(args) && !strings.HasPrefix(args[index+1], "-") {
					index++
					value = args[index]
				}
			}
			switch letter {
			case 'n', 'w':
			case 't':
				request.terse = true
			case 'P':
				request.numericPorts = true
			case 'a':
				all = true
			case 'i':
				address, err := parseLsofAddress(ctx, value, source)
				if err != nil {
					return nil, err
				}
				request.addresses = append(request.addresses, address)
			case 's':
				protocol, states, ok := strings.Cut(value, ":")
				if protocol = strings.ToLower(protocol); !ok || protocol != "tcp" {
					return nil, errors.New("-s takes TCP:STATE[,STATE], as -sTCP:LISTEN")
				}
				list := request.states[protocol]
				list.add(states)
				request.states[protocol] = list
			case 'p', 'c', 'u':
				if value == "" {
					return nil, missingOptionArgument(string(letter))
				}
				narrowed = true
				map[byte]*lsofList{'p': &request.pids, 'c': &request.commands, 'u': &request.owners}[letter].add(value)
			default:
				return nil, invalidOption(letter)
			}
		}
	}
	if len(request.addresses)+len(request.files) == 0 || narrowed && !all {
		return nil, errLsofEverything
	}
	return request, nil
}

// lsofAddress is one -i: what of it was given.
type lsofAddress struct {
	version   byte
	protocol  string
	addresses []netip.Addr
	ports     [][2]uint16
}

// parseLsofAddress reads [46][PROTOCOL][@HOST][:PORTS].
func parseLsofAddress(ctx context.Context, text string, source lsofSource) (lsofAddress, error) {
	var address lsofAddress
	rest := text
	if rest != "" && (rest[0] == '4' || rest[0] == '6') {
		address.version, rest = rest[0], rest[1:]
	}
	end := strings.IndexAny(rest, "@:")
	if end < 0 {
		end = len(rest)
	}
	address.protocol, rest = strings.ToLower(rest[:end]), rest[end:]
	if address.protocol != "" && address.protocol != "tcp" && address.protocol != "udp" {
		return address, fmt.Errorf("unknown protocol name (%s) in: -i %s", address.protocol, text)
	}
	if host, there := strings.CutPrefix(rest, "@"); there {
		if bracketed, inside := strings.CutPrefix(host, "["); inside {
			host, rest, inside = strings.Cut(bracketed, "]")
			if !inside {
				return address, fmt.Errorf("unacceptable Internet address in: -i %s", text)
			}
		} else if colon := strings.IndexByte(host, ':'); colon >= 0 {
			host, rest = host[:colon], host[colon:]
		} else {
			rest = ""
		}
		found, err := source.lookup(ctx, host)
		if err != nil {
			return address, fmt.Errorf("can't find the address of %s in: -i %s", host, text)
		}
		address.addresses = found
	}
	if rest == "" {
		return address, nil
	}
	ports, there := strings.CutPrefix(rest, ":")
	if !there || ports == "" {
		return address, fmt.Errorf("unacceptable port specification in: -i %s", text)
	}
	for _, item := range strings.Split(ports, ",") {
		span, ok := lsofPorts(item, address.protocol, source.services)
		if !ok {
			return address, fmt.Errorf("unacceptable port specification in: -i %s", text)
		}
		address.ports = append(address.ports, span)
	}
	return address, nil
}

// lsofPorts is a port, a range of them, or a service's name in the services file.
func lsofPorts(text, protocol string, services func(uint16, string) string) ([2]uint16, bool) {
	first, last, ranged := strings.Cut(text, "-")
	if !ranged {
		last = first
	}
	low, lowErr := strconv.ParseUint(first, 10, 16)
	high, highErr := strconv.ParseUint(last, 10, 16)
	if lowErr == nil && highErr == nil {
		return [2]uint16{uint16(low), uint16(high)}, low <= high
	}
	for port := 1; port <= 0xffff && text != ""; port++ {
		if protocol != "udp" && services(uint16(port), "tcp") == text || protocol != "tcp" && services(uint16(port), "udp") == text {
			return [2]uint16{uint16(port), uint16(port)}, true
		}
	}
	return [2]uint16{}, false
}

// matches is whether an end of the socket is the address and the port asked for, both of one end.
func (a lsofAddress) matches(socket netio.Socket) bool {
	if a.protocol != "" && a.protocol != socket.Protocol || a.version == '4' && !socket.Local.Addr().Is4() || a.version == '6' && !socket.Local.Addr().Is6() {
		return false
	}
	end := func(end netip.AddrPort) bool {
		return (a.addresses == nil || slices.Contains(a.addresses, end.Addr())) &&
			(a.ports == nil || slices.ContainsFunc(a.ports, func(span [2]uint16) bool { return end.Port() >= span[0] && end.Port() <= span[1] }))
	}
	return end(socket.Local) || socket.Protocol == "tcp" && end(socket.Peer)
}
