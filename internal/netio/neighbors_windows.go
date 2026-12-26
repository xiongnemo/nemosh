package netio

import (
	"net/netip"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ipHelper is the calls of iphlpapi x/sys has not.
var ipHelper struct {
	once              sync.Once
	neighbors, routed *windows.LazyProc
}

func loadIPHelper() {
	ipHelper.once.Do(func() {
		dll := windows.NewLazySystemDLL("iphlpapi.dll")
		ipHelper.neighbors, ipHelper.routed = dll.NewProc("GetIpNetTable2"), dll.NewProc("GetBestRoute2")
	})
}

// Counters is what an adapter has counted since it came up.
type Counters struct {
	InBytes, InPackets, InMulticast, InErrors, InDropped uint64
	OutBytes, OutPackets, OutErrors, OutDropped          uint64
}

// mibIfRowSize is a MIB_IF_ROW2's, whose counters begin at mibIfRowCounters. C aligns them to 8 on
// every architecture, where Go on windows/386 aligns a uint64 to 4 and x/sys' struct has them at four
// bytes less, so they are read where C puts them.
const (
	mibIfRowSize     = 1352
	mibIfRowIndex    = 8
	mibIfRowCounters = 1208
)

// CountersOf is the counters of the interface at index.
func CountersOf(index int) (Counters, error) {
	row := make([]uint64, mibIfRowSize/8)
	base := unsafe.Pointer(&row[0])
	*(*uint32)(unsafe.Add(base, mibIfRowIndex)) = uint32(index)
	if err := windows.GetIfEntry2Ex(0, (*windows.MibIfRow2)(base)); err != nil {
		return Counters{}, err
	}
	at := row[mibIfRowCounters/8:]
	return Counters{
		InBytes: at[0], InPackets: at[1] + at[2], InMulticast: at[2], InDropped: at[3], InErrors: at[4],
		OutBytes: at[9], OutPackets: at[10] + at[11], OutDropped: at[12], OutErrors: at[13],
	}, nil
}

// Neighbor is an address on a link and the hardware address that answers for it, GetIpNetTable2's.
type Neighbor struct {
	Address  netip.Addr
	Index    int
	Hardware []byte
	// State is NL_NEIGHBOR_STATE's: 0 unreachable, 1 incomplete, 2 probe, 3 delay, 4 stale, 5
	// reachable, 6 permanent.
	State  uint32
	Router bool
}

// A MIB_IPNET_ROW2, as C lays it out on every architecture.
const (
	mibNeighborRows     = 8
	mibNeighborRowSize  = 88
	mibNeighborIndex    = 28
	mibNeighborHardware = 40
	mibNeighborLength   = 72
	mibNeighborState    = 76
	mibNeighborFlags    = 80
)

// Neighbors is the neighbour table for family, windows.AF_INET or windows.AF_INET6.
func Neighbors(family uint16) ([]Neighbor, error) {
	loadIPHelper()
	var table unsafe.Pointer
	if code, _, _ := ipHelper.neighbors.Call(uintptr(family), uintptr(unsafe.Pointer(&table))); code != 0 {
		return nil, windows.Errno(code)
	}
	defer windows.FreeMibTable(table)
	count := int(*(*uint32)(table))
	neighbors := make([]Neighbor, 0, count)
	for at := range count {
		row := unsafe.Add(table, mibNeighborRows+at*mibNeighborRowSize)
		address, ok := inetAddress((*windows.RawSockaddrInet)(row))
		if !ok {
			continue
		}
		length := min(*(*uint32)(unsafe.Add(row, mibNeighborLength)), 32)
		neighbors = append(neighbors, Neighbor{
			Address:  address,
			Index:    int(*(*uint32)(unsafe.Add(row, mibNeighborIndex))),
			Hardware: append([]byte(nil), unsafe.Slice((*byte)(unsafe.Add(row, mibNeighborHardware)), length)...),
			State:    *(*uint32)(unsafe.Add(row, mibNeighborState)),
			Router:   *(*byte)(unsafe.Add(row, mibNeighborFlags))&1 != 0,
		})
	}
	return neighbors, nil
}

// RouteTo is the route Windows takes to an address, and the address it goes from.
func RouteTo(destination netip.Addr) (Route, netip.Addr, error) {
	loadIPHelper()
	var to, from windows.RawSockaddrInet
	if destination.Is4() {
		raw := (*windows.RawSockaddrInet4)(unsafe.Pointer(&to))
		raw.Family, raw.Addr = windows.AF_INET, destination.As4()
	} else {
		raw := (*windows.RawSockaddrInet6)(unsafe.Pointer(&to))
		raw.Family, raw.Addr = windows.AF_INET6, destination.As16()
	}
	// Room to spare on windows/386, where the row's first field, 64 bits, may be where C would not put it.
	var row struct {
		_    [0]uint64
		best windows.MibIpForwardRow2
		_    [8]byte
	}
	if code, _, _ := ipHelper.routed.Call(0, 0, 0, uintptr(unsafe.Pointer(&to)), 0, uintptr(unsafe.Pointer(&row.best)),
		uintptr(unsafe.Pointer(&from))); code != 0 {
		return Route{}, netip.Addr{}, windows.Errno(code)
	}
	route := Route{Index: int(row.best.InterfaceIndex), Metric: row.best.Metric, Protocol: row.best.Protocol, Origin: row.best.Origin}
	if prefix, ok := inetAddress(&row.best.DestinationPrefix.Prefix); ok {
		route.Destination = netip.PrefixFrom(prefix, int(row.best.DestinationPrefix.PrefixLength))
	}
	if hop, ok := inetAddress(&row.best.NextHop); ok && !hop.IsUnspecified() {
		route.NextHop = hop
	}
	source, _ := inetAddress(&from)
	return route, source, nil
}
