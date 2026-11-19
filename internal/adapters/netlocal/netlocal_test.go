package netlocal

import (
	"encoding/binary"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestInterfacesReadLinuxSysfs(t *testing.T) {
	root := t.TempDir()
	for name, files := range map[string]map[string]string{
		"lo":     {"flags": "0x9\n", "operstate": "unknown\n"},
		"qaeth0": {"flags": "0x1003\n", "operstate": "up\n"},
		"qadown": {"flags": "0x1003\n", "operstate": "down\n"},
		"qappp0": {"flags": "0x1091\n", "operstate": "unknown\n"},
	} {
		dir := filepath.Join(root, name)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		for file, content := range files {
			if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	routes := "Iface Destination Gateway Flags RefCnt Use Metric Mask\nqaeth0 00000000 00000000 0001 0 0 100 00000000\n"
	ins := testInspector(routes, nil)
	ins.interfaces = func() ([]net.Interface, error) { return readInterfaces(root) }
	if !ins.Online() || !ins.InterfaceUp("qappp0") || ins.InterfaceUp("qadown") {
		t.Fatal("expected default route up, PPP up with unknown operstate, and inactive link down")
	}
	if err := os.RemoveAll(filepath.Join(root, "qappp0")); err != nil {
		t.Fatal(err)
	}
	if !ins.Online() || ins.InterfaceUp("qappp0") {
		t.Fatal("PPP disappearance must leave the host online via the default route")
	}
}

const sampleRoutes = "Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\tMTU\tWindow\tIRTT\n" +
	"enp3s0\t00000000\t0101A8C0\t0003\t0\t0\t100\t00000000\t0\t0\t0\n" +
	"ppp0\t0000000A\t00000000\t0001\t0\t0\t50\t000000FF\t0\t0\t0\n" +
	"enp3s0\t0001A8C0\t00000000\t0001\t0\t0\t100\t00FFFFFF\t0\t0\t0\n" +
	"eth1\t0000000A\t00000000\t0001\t0\t0\t200\t000000FF\t0\t0\t0\n"

func testInspector(routes string, ifaces []net.Interface) *Inspector {
	return &Inspector{
		readRoutes: func() (string, error) { return routes, nil },
		interfaces: func() ([]net.Interface, error) { return ifaces, nil },
		byteOrder:  binary.LittleEndian,
	}
}

func TestRouteInterfaceUsesLongestPrefixAndLowestMetric(t *testing.T) {
	ins := testInspector(sampleRoutes, nil)
	if got := ins.RouteInterface("10.255.255.0"); got != "ppp0" {
		t.Fatalf("10.255.255.0 route = %q, want ppp0", got)
	}
	if got := ins.RouteInterface("192.168.1.50"); got != "enp3s0" {
		t.Fatalf("192.168.1.50 route = %q, want enp3s0", got)
	}
	if got := ins.RouteInterface("198.51.100.1"); got != "enp3s0" {
		t.Fatalf("default route = %q, want enp3s0", got)
	}
	if got := ins.RouteInterface("not-an-ip"); got != "" {
		t.Fatalf("invalid addr = %q, want empty", got)
	}
}

func TestOnlineDetectsMissingDefaultRouteOrInactiveInterfaces(t *testing.T) {
	up := net.FlagUp | net.FlagRunning
	ifaces := []net.Interface{
		{Name: "lo", Flags: up | net.FlagLoopback},
		{Name: "enp3s0", Flags: up},
		{Name: "ppp0", Flags: up},
	}
	if !testInspector(sampleRoutes, ifaces).Online() {
		t.Fatal("expected Online with active default route")
	}
	noDefault := "Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\tMTU\tWindow\tIRTT\n" +
		"enp3s0\t0001A8C0\t00000000\t0001\t0\t0\t100\t00FFFFFF\t0\t0\t0\n"
	if testInspector(noDefault, ifaces).Online() {
		t.Fatal("expected offline without default route")
	}
	onlyLoopback := []net.Interface{{Name: "lo", Flags: up | net.FlagLoopback}}
	if testInspector(sampleRoutes, onlyLoopback).Online() {
		t.Fatal("expected offline when only lo is active")
	}
	noCarrier := []net.Interface{
		{Name: "lo", Flags: up | net.FlagLoopback},
		{Name: "enp3s0", Flags: net.FlagUp},
	}
	if testInspector(sampleRoutes, noCarrier).Online() {
		t.Fatal("expected offline when default-route interface has no carrier")
	}
}

func TestInterfaceUpAndConservativeReadErrors(t *testing.T) {
	up := net.FlagUp | net.FlagRunning
	ins := testInspector(sampleRoutes, []net.Interface{
		{Name: "enp3s0", Flags: up},
		{Name: "eth1", Flags: net.FlagUp},
	})
	if !ins.InterfaceUp("enp3s0") {
		t.Fatal("enp3s0 should be up")
	}
	if ins.InterfaceUp("ppp0") {
		t.Fatal("missing ppp0 should be down")
	}
	if ins.InterfaceUp("eth1") {
		t.Fatal("no-carrier eth1 should be down")
	}
	broken := &Inspector{
		readRoutes: func() (string, error) { return "", errors.New("unreadable") },
		interfaces: func() ([]net.Interface, error) { return nil, errors.New("unreadable") },
	}
	if !broken.Online() || !broken.InterfaceUp("ppp0") {
		t.Fatal("read errors must stay conservative and never claim verified offline/down")
	}
}
