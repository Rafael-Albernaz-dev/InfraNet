// Package netlocal inspects Linux routes and interfaces without exec or privileges.
package netlocal

import (
	"encoding/binary"
	"errors"
	"math/bits"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	defaultRoutePath = "/proc/net/route"
	defaultNetPath   = "/sys/class/net"
	rtfUp            = 0x1
	iffUp            = 0x1
	iffLoopback      = 0x8
	iffRunning       = 0x40
)

type routeEntry struct {
	iface   string
	dest    [4]byte
	mask    [4]byte
	gateway [4]byte
	flags   uint32
	metric  int
}

// Inspector reads /proc/net/route and /sys/class/net to satisfy pulse.LocalNetwork.
type Inspector struct {
	readRoutes func() (string, error)
	interfaces func() ([]net.Interface, error)
	byteOrder  binary.ByteOrder
}

// New returns the Linux LocalNetwork inspector.
func New() *Inspector {
	return &Inspector{
		readRoutes: func() (string, error) {
			raw, err := os.ReadFile(defaultRoutePath)
			return string(raw), err
		},
		interfaces: func() ([]net.Interface, error) { return readInterfaces(defaultNetPath) },
		byteOrder:  binary.NativeEndian,
	}
}

func readInterfaces(root string) ([]net.Interface, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	ifaces := make([]net.Interface, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		flags, err := readInterfaceFlags(filepath.Join(root, name))
		if errors.Is(err, os.ErrNotExist) {
			continue // A link may disappear between enumeration and reading its state.
		}
		if err != nil {
			return nil, err
		}
		ifaces = append(ifaces, net.Interface{Name: name, Flags: flags})
	}
	return ifaces, nil
}

func readInterfaceFlags(dir string) (net.Flags, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "flags"))
	if err != nil {
		return 0, err
	}
	flags, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 0, 32)
	if err != nil {
		return 0, err
	}
	var out net.Flags
	if flags&iffLoopback != 0 {
		out |= net.FlagLoopback
	}
	if flags&iffUp == 0 {
		return out, nil
	}
	out |= net.FlagUp
	if flags&iffRunning != 0 {
		return out | net.FlagRunning, nil
	}
	// Linux sysfs flags can omit volatile IFF_RUNNING. The kernel treats UP
	// and UNKNOWN operational states as running, including working PPP links.
	state, err := os.ReadFile(filepath.Join(dir, "operstate"))
	if err != nil {
		return 0, err
	}
	switch strings.TrimSpace(string(state)) {
	case "up", "unknown":
		out |= net.FlagRunning
	}
	return out, nil
}

func (i *Inspector) order() binary.ByteOrder {
	if i.byteOrder != nil {
		return i.byteOrder
	}
	return binary.NativeEndian
}

func ifaceActive(iface net.Interface) bool {
	return iface.Flags&net.FlagUp != 0 && iface.Flags&net.FlagRunning != 0
}

// Online reports whether the host has an active non-loopback interface with a default route.
func (i *Inspector) Online() bool {
	raw, err := i.readRoutes()
	if err != nil {
		return true
	}
	ifaces, err := i.interfaces()
	if err != nil {
		return true
	}
	active := map[string]bool{}
	for _, iface := range ifaces {
		if iface.Name != "lo" && iface.Flags&net.FlagLoopback == 0 && ifaceActive(iface) {
			active[iface.Name] = true
		}
	}
	if len(active) == 0 {
		return false
	}
	for _, r := range parseRoutes(raw, i.order()) {
		if r.isDefault() && active[r.iface] {
			return true
		}
	}
	return false
}

// Gateway returns the gateway of the preferred IPv4 default route.
func (i *Inspector) Gateway() string {
	raw, err := i.readRoutes()
	if err != nil {
		return ""
	}
	var best *routeEntry
	for _, route := range parseRoutes(raw, i.order()) {
		if route.isDefault() && (best == nil || route.metric < best.metric) {
			best = &route
		}
	}
	if best == nil || best.gateway == ([4]byte{}) {
		return ""
	}
	return netip.AddrFrom4(best.gateway).String()
}

func (r routeEntry) isDefault() bool {
	return r.flags&rtfUp != 0 && r.dest == ([4]byte{}) && r.mask == ([4]byte{})
}

// InterfaceUp reports whether the named interface exists and is currently up and running.
func (i *Inspector) InterfaceUp(name string) bool {
	if name == "" {
		return false
	}
	ifaces, err := i.interfaces()
	if err != nil {
		return true
	}
	for _, iface := range ifaces {
		if iface.Name == name {
			return ifaceActive(iface)
		}
	}
	return false
}

// RouteInterface returns the interface selected by the Linux IPv4 routing table for addr.
func (i *Inspector) RouteInterface(addr string) string {
	ip, err := netip.ParseAddr(addr)
	if err != nil {
		return ""
	}
	ip = ip.Unmap()
	if !ip.Is4() {
		return ""
	}
	raw, err := i.readRoutes()
	if err != nil {
		return ""
	}
	return bestRouteInterface(ip.As4(), parseRoutes(raw, i.order()))
}

func bestRouteInterface(ip [4]byte, routes []routeEntry) string {
	bestIface := ""
	bestPrefix := -1
	bestMetric := 0
	for _, r := range routes {
		if r.flags&rtfUp == 0 || !matchesRoute(ip, r.dest, r.mask) {
			continue
		}
		prefix := maskOnes(r.mask)
		if prefix > bestPrefix || (prefix == bestPrefix && r.metric < bestMetric) {
			bestIface = r.iface
			bestPrefix = prefix
			bestMetric = r.metric
		}
	}
	return bestIface
}

func matchesRoute(ip, dest, mask [4]byte) bool {
	for idx := range 4 {
		if ip[idx]&mask[idx] != dest[idx]&mask[idx] {
			return false
		}
	}
	return true
}

func maskOnes(mask [4]byte) int {
	return bits.OnesCount8(mask[0]) + bits.OnesCount8(mask[1]) + bits.OnesCount8(mask[2]) + bits.OnesCount8(mask[3])
}

func parseRoutes(raw string, order binary.ByteOrder) []routeEntry {
	lines := strings.Split(raw, "\n")
	out := make([]routeEntry, 0, len(lines))
	for idx, line := range lines {
		if idx == 0 {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 8 {
			continue
		}
		dest, ok1 := parseHexIPv4(fields[1], order)
		gateway, ok3 := parseHexIPv4(fields[2], order)
		flags, errF := strconv.ParseUint(fields[3], 16, 32)
		metric, errM := strconv.Atoi(fields[6])
		mask, ok2 := parseHexIPv4(fields[7], order)
		if !ok1 || !ok2 || !ok3 || errF != nil || errM != nil {
			continue
		}
		out = append(out, routeEntry{
			iface:   fields[0],
			dest:    dest,
			mask:    mask,
			gateway: gateway,
			flags:   uint32(flags),
			metric:  metric,
		})
	}
	return out
}

func parseHexIPv4(hex string, order binary.ByteOrder) ([4]byte, bool) {
	var out [4]byte
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return out, false
	}
	order.PutUint32(out[:], uint32(v))
	return out, true
}
