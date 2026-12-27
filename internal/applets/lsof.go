package applets

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/rivo/uniseg"

	"github.com/xiongnemo/nemosh/internal/netio"
	"github.com/xiongnemo/nemosh/internal/proc"
)

// lsof, Victor Abell's, for the two questions people put to it: who has this port, `lsof -i :3000`,
// and who has this file, `lsof FILE`. busybox-w32 has no lsof.
//
//   - -i with nothing takes every socket, and -i [46][PROTOCOL][@HOST][:PORTS] those with an end that
//     matches, PORTS being numbers, ranges and names with commas between; several -i are any of them.
//     The sockets are ss's, from Windows' tables, and one no process owns, a TIME-WAIT, is not listed.
//   - -sTCP:STATE[,STATE] keeps the sockets in those states, or with ^ before one those that are not.
//   - FILE is asked of the Restart Manager; see proc.FileUsers.
//   - -t prints the pids alone, `kill $(lsof -t -i:3000)`; -P ports as numbers. -n is so already: no
//     address is looked up.
//   - -p, -c and -u narrow what is listed, and only under -a. Without it lsof lists every file of the
//     process, which Windows tells an administrator's tools alone, so that is refused, as is lsof
//     with nothing asked.
//
// FD, DEVICE and SIZE/OFF are - for a socket: there is no descriptor to name. The status is 1 when
// something asked for is not found, lsof's.
type lsofSource struct {
	sockets   func() ([]netio.Socket, error)
	processes func() (map[int]string, error)
	owner     func(pid int) string
	services  func(port uint16, protocol string) string
	lookup    func(ctx context.Context, host string) ([]netip.Addr, error)
	users     func(native string) ([]int, error)
}

func newLsofApplet() Applet {
	return simpleApplet{name: "lsof", runContext: func(ctx context.Context, args []string, _ io.Reader, stdout, stderr io.Writer) error {
		details := proc.NewDetailCache()
		return runLsof(ctx, args, lsofSource{
			sockets: netio.Sockets, processes: ssProcesses, services: ssServices, lookup: netio.LookupHost, users: proc.FileUsers,
			owner: func(pid int) string { return details.Lookup(proc.Process{PID: pid}).User },
		}, stdout, stderr)
	}}
}

// lsofRow is one line, less what is the process's own.
type lsofRow struct {
	pid                    int
	kind, size, node, name string
}

func runLsof(ctx context.Context, args []string, source lsofSource, stdout, stderr io.Writer) error {
	request, err := parseLsof(ctx, args, source)
	if err != nil {
		return err
	}
	names, err := source.processes()
	if err != nil {
		return err
	}
	var rows []lsofRow
	missing := false
	if len(request.addresses) > 0 {
		sockets, err := source.sockets()
		if err != nil {
			return err
		}
		found := make([]bool, len(request.addresses))
		for _, socket := range sockets {
			if socket.PID == 0 || !request.inState(socket) {
				continue
			}
			listed := false
			for index, address := range request.addresses {
				if address.matches(socket) {
					found[index], listed = true, true
				}
			}
			if listed && request.takes(socket.PID, names[socket.PID], source.owner) {
				rows = append(rows, request.socketRow(socket, source.services))
			}
		}
		missing = slices.Contains(found, false)
	}
	for _, name := range request.files {
		taken, err := request.fileRows(ctx, name, names, source)
		if err != nil {
			fmt.Fprintf(stderr, "lsof: %v\n", err)
		}
		missing = missing || len(taken) == 0
		rows = append(rows, taken...)
	}
	sort.SliceStable(rows, func(a, b int) bool { return rows[a].pid < rows[b].pid })
	if err := request.write(stdout, rows, names, source.owner); err != nil {
		return err
	}
	if missing || len(rows) == 0 {
		return ExitStatus(1)
	}
	return nil
}

// fileRows is a line for each process that has the file open.
func (r *lsofRequest) fileRows(ctx context.Context, name string, names map[int]string, source lsofSource) ([]lsofRow, error) {
	native, err := resolveHostPath(ProcessViewFromContext(ctx), name)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(native)
	if err != nil {
		return nil, fmt.Errorf("status error on %s: %s", name, causeText(err))
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%s: Windows does not say who has a directory open", name)
	}
	pids, err := source.users(native)
	if err != nil {
		return nil, operandFailure(name, err)
	}
	var rows []lsofRow
	for _, pid := range pids {
		if r.takes(pid, names[pid], source.owner) {
			rows = append(rows, lsofRow{pid: pid, kind: "REG", size: strconv.FormatInt(info.Size(), 10), node: "-", name: name})
		}
	}
	return rows, nil
}

func (r *lsofRequest) socketRow(socket netio.Socket, services func(uint16, string) string) lsofRow {
	row := lsofRow{pid: socket.PID, kind: "IPv4", size: "-", node: strings.ToUpper(socket.Protocol)}
	if socket.Local.Addr().Is6() {
		row.kind = "IPv6"
	}
	end := func(end netip.AddrPort) string {
		address, port := ssEnd(end, socket.Protocol, r.numericPorts, services)
		if end.Addr().IsUnspecified() {
			address = "*:"
		}
		return address + port
	}
	row.name = end(socket.Local)
	if socket.Protocol != "tcp" {
		return row
	}
	if socket.Peer.Port() != 0 {
		row.name += "->" + end(socket.Peer)
	}
	row.name += " (" + lsofState(socket.State) + ")"
	return row
}

// lsofState is a TCP state by lsof's name for it.
func lsofState(state uint32) string {
	states := [...]string{"UNKNOWN", "CLOSE", "LISTEN", "SYN_SENT", "SYN_RECV", "ESTABLISHED", "FIN_WAIT1", "FIN_WAIT2", "CLOSE_WAIT", "CLOSING", "LAST_ACK", "TIME_WAIT"}
	if int(state) < len(states) {
		return states[state]
	}
	return states[0]
}

// write prints the rows in columns as wide as what is in them, or under -t each pid once. A blank in a
// program's name is `\x20`, as lsof writes it, so awk's second field is the pid.
func (r *lsofRequest) write(stdout io.Writer, rows []lsofRow, names map[int]string, owner func(int) string) error {
	out := bufio.NewWriter(stdout)
	if r.terse {
		last := -1
		for _, row := range rows {
			if row.pid != last {
				fmt.Fprintln(out, row.pid)
			}
			last = row.pid
		}
		return out.Flush()
	}
	if len(rows) == 0 {
		return nil
	}
	table := [][]string{{"COMMAND", "PID", "USER", "FD", "TYPE", "DEVICE", "SIZE/OFF", "NODE", "NAME"}}
	for _, row := range rows {
		table = append(table, []string{
			strings.ReplaceAll(cmp.Or(names[row.pid], "-"), " ", `\x20`), strconv.Itoa(row.pid),
			strings.ReplaceAll(cmp.Or(owner(row.pid), "-"), " ", `\x20`), "-", row.kind, "-", row.size, row.node, row.name,
		})
	}
	widths := make([]int, len(table[0]))
	for _, cells := range table {
		for column, cell := range cells {
			widths[column] = max(widths[column], uniseg.StringWidth(cell))
		}
	}
	for _, cells := range table {
		for column, cell := range cells {
			padding := strings.Repeat(" ", widths[column]-uniseg.StringWidth(cell))
			switch column {
			case 0:
				out.WriteString(cell + padding)
			case len(cells) - 1:
				out.WriteString(" " + cell + "\n")
			default:
				out.WriteString(" " + padding + cell)
			}
		}
	}
	return out.Flush()
}

var errLsofEverything = errors.New("Windows tells only an administrator's tools every file a process has open: ask of a port, -i :PORT, or a FILE, and narrow it with -a -p PID")
