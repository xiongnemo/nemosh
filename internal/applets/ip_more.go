package applets

import (
	"fmt"
	"io"
	"net/netip"
	"strings"

	"github.com/xiongnemo/nemosh/internal/netio"
)

// ip -s, ip neigh and ip route get: what an adapter has counted, who answers on a link, and the way to
// an address, as iproute2's ipaddress.c, ipneigh.c and iproute.c print them.

// ipCounters is print_stats64: a line of names and one of numbers for what came in and what went out, a
// column as wide as its widest. Windows keeps no count of what was missed, of a carrier lost or of a
// collision, and - stands for each.
func ipCounters(counters netio.Counters) string {
	widths := [...]int{len("*X errors:"), len("packets"), len("errors"), len("dropped"), len("heartbt"), len("overrun")}
	in := [...]string{fmt.Sprint(counters.InBytes), fmt.Sprint(counters.InPackets), fmt.Sprint(counters.InErrors),
		fmt.Sprint(counters.InDropped), "-", fmt.Sprint(counters.InMulticast)}
	out := [...]string{fmt.Sprint(counters.OutBytes), fmt.Sprint(counters.OutPackets), fmt.Sprint(counters.OutErrors),
		fmt.Sprint(counters.OutDropped), "-", "-"}
	for index := range widths {
		widths[index] = max(widths[index], len(in[index]), len(out[index]))
	}
	var lines strings.Builder
	for _, half := range []struct {
		name    string
		names   [6]string
		numbers [6]string
	}{{"RX", [6]string{"bytes", "packets", "errors", "dropped", "missed", "mcast"}, in},
		{"TX", [6]string{"bytes", "packets", "errors", "dropped", "carrier", "collsns"}, out}} {
		lines.WriteString("    " + half.name + ":")
		for index, name := range half.names {
			width := widths[index]
			if index == 0 {
				width -= 4
			}
			fmt.Fprintf(&lines, " %*s", width, name)
		}
		// compressed's column, which has no name while nothing was.
		lines.WriteString(strings.Repeat(" ", 1+len("compressed")) + "\n    ")
		for index, number := range half.numbers {
			fmt.Fprintf(&lines, "%*s ", widths[index], number)
		}
		lines.WriteByte('\n')
	}
	return lines.String()
}

// writeIpNeighbors is `ip neigh`: each neighbour of a family or of both, on one adapter or on all. The
// loopback's and the multicast ones, which are fixed, are Linux's NOARP ones, left out there too.
func writeIpNeighbors(stdout io.Writer, source ipSource, settings ipSettings, words []string) error {
	device, only := "", netip.Prefix{}
	for index := 0; index < len(words); index++ {
		switch word := words[index]; {
		case word == "dev" && index+1 < len(words):
			index++
			device = words[index]
		default:
			if word == "to" && index+1 < len(words) {
				index++
				word = words[index]
			}
			prefix, err := netip.ParsePrefix(word)
			if address, single := netip.ParseAddr(word); err != nil && single == nil {
				prefix, err = address.Prefix(address.BitLen())
			}
			if err != nil {
				return fmt.Errorf(`any valid prefix is expected rather than "%s".`, word)
			}
			only = prefix
		}
	}
	interfaces, err := source.interfaces()
	if err != nil {
		return err
	}
	if _, err := ipDevice(interfaces, device); err != nil {
		return err
	}
	var out strings.Builder
	for _, family := range []struct {
		number int
		inet   uint16
	}{{4, 2}, {6, 23}} {
		if settings.family != 0 && settings.family != family.number {
			continue
		}
		neighbors, err := source.neighbors(family.inet)
		if err != nil {
			return err
		}
		for _, neighbor := range neighbors {
			for _, adapter := range interfaces {
				if adapter.Index != neighbor.Index || adapter.Loopback || device != "" && adapter.Name != device ||
					ipFixedNeighbor(neighbor, adapter) || only.IsValid() && !only.Contains(neighbor.Address) {
					continue
				}
				out.WriteString(ipNeighborLine(neighbor, adapter, device == "", settings))
			}
		}
	}
	_, err = io.WriteString(stdout, out.String())
	return err
}

// ipFixedNeighbor is whether a neighbour is one Windows has for every adapter: a multicast address or a
// broadcast.
func ipFixedNeighbor(neighbor netio.Neighbor, adapter netio.Interface) bool {
	address := neighbor.Address
	if address.IsMulticast() || address == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
		return true
	}
	for _, own := range adapter.Addresses {
		if own.Prefix.Addr().Is4() && address.Is4() && own.Prefix.Bits() < 31 && ipBroadcast(own.Prefix) == address {
			return true
		}
	}
	return false
}

var ipNeighborStates = [...]string{"FAILED", "INCOMPLETE", "PROBE", "DELAY", "STALE", "REACHABLE", "PERMANENT"}

func ipNeighborLine(neighbor netio.Neighbor, adapter netio.Interface, named bool, settings ipSettings) string {
	state := "FAILED"
	if int(neighbor.State) < len(ipNeighborStates) {
		state = ipNeighborStates[neighbor.State]
	}
	hardware := ""
	for index, octet := range neighbor.Hardware {
		if index > 0 {
			hardware += ":"
		}
		hardware += fmt.Sprintf("%02x", octet)
	}
	// Windows keeps the zeros it began with for one that did not answer.
	if neighbor.State < 2 {
		hardware = ""
	}
	if settings.brief {
		return fmt.Sprintf("%-39s %-16s %s \n", neighbor.Address, adapter.Name, hardware)
	}
	line := neighbor.Address.String() + " "
	if named {
		line += "dev " + adapter.Name + " "
	}
	if hardware != "" {
		line += "lladdr " + hardware + " "
	}
	if neighbor.Router {
		line += "router "
	}
	return line + state + " \n"
}

// writeIpRouteTo is `ip route get ADDRESS`: the hop, the adapter and the address Windows would send
// from, local for one of this machine's own.
func writeIpRouteTo(stdout io.Writer, source ipSource, words []string) error {
	if len(words) > 0 && words[0] == "to" {
		words = words[1:]
	}
	if len(words) == 0 {
		return fmt.Errorf("need at least a destination address")
	}
	if len(words) > 1 {
		return fmt.Errorf(`"%s" is not read here: ip route get takes an address`, words[1])
	}
	text, _, _ := strings.Cut(words[0], "/")
	destination, err := netip.ParseAddr(text)
	if err != nil {
		return fmt.Errorf(`any valid prefix is expected rather than "%s".`, words[0])
	}
	interfaces, err := source.interfaces()
	if err != nil {
		return err
	}
	route, from, err := source.routeTo(destination)
	if err != nil {
		return fmt.Errorf("RTNETLINK answers: Network is unreachable")
	}
	name, local := fmt.Sprintf("if%d", route.Index), destination.IsLoopback()
	for _, adapter := range interfaces {
		if adapter.Index == route.Index {
			name = adapter.Name
		}
		for _, own := range adapter.Addresses {
			local = local || own.Prefix.Addr() == destination
		}
	}
	line, cache := destination.String(), "    cache "
	if local {
		line, cache = "local "+line, cache+"<local> "
	}
	if route.NextHop.IsValid() && !local {
		line += " via " + route.NextHop.String()
	}
	line += " dev " + name
	if from.IsValid() {
		line += " src " + from.String()
	}
	_, err = fmt.Fprintf(stdout, "%s \n%s\n", line, cache)
	return err
}
