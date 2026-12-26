package netio

import (
	"net/netip"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Where the counters are read from is where x/sys' struct has them on the architectures whose Go lays
// a struct out as C does.
func TestCounters_areWhereCPutsThem(t *testing.T) {
	var row windows.MibIfRow2
	if unsafe.Sizeof(uintptr(0)) == 8 && (unsafe.Offsetof(row.InOctets) != mibIfRowCounters || unsafe.Sizeof(row) != mibIfRowSize ||
		unsafe.Offsetof(row.OutOctets) != mibIfRowCounters+9*8 || unsafe.Offsetof(row.InterfaceIndex) != mibIfRowIndex) {
		t.Errorf("InOctets is at %d of %d bytes", unsafe.Offsetof(row.InOctets), unsafe.Sizeof(row))
	}
	interfaces, err := Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, adapter := range interfaces {
		if _, err := CountersOf(adapter.Index); err != nil {
			t.Errorf("%s has no counters: %v", adapter.Name, err)
		}
	}
	if _, err := CountersOf(1 << 30); err == nil {
		t.Error("an adapter that is not there has counters")
	}
}

// The way to an address of this machine is to itself, on the loopback, from that address; and each
// neighbour is an address on an adapter, in a state there is.
func TestRouteTo_andNeighbors(t *testing.T) {
	for _, address := range []string{"127.0.0.1", "::1"} {
		route, from, err := RouteTo(netip.MustParseAddr(address))
		if err != nil {
			if address == "::1" {
				continue
			}
			t.Fatal(err)
		}
		if from.String() != address || route.Index == 0 || route.NextHop.IsValid() || !route.Destination.Contains(from) {
			t.Errorf("the way to %s is %+v from %s", address, route, from)
		}
	}
	for _, family := range []uint16{windows.AF_INET, windows.AF_INET6} {
		neighbors, err := Neighbors(family)
		if err != nil {
			t.Fatal(err)
		}
		for _, neighbor := range neighbors {
			if !neighbor.Address.IsValid() || neighbor.State > 6 || neighbor.Index == 0 {
				t.Errorf("%+v is no neighbour", neighbor)
			}
		}
	}
}
