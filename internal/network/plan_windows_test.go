package network

import (
	"net/netip"
	"netbird-split/internal/netbird"
	"testing"
)

func fixture() (Table, netbird.Status) {
	addr := netip.MustParseAddr
	t := Table{Adapters: []Adapter{
		{Name: "renamed", GUID: "vpn", Index: 20, LUID: 200, Up: true, Addresses: []netip.Addr{addr("100.100.1.2")}},
		{Name: "Wi-Fi", GUID: "wifi", Index: 5, Up: true, Physical: true, Addresses: []netip.Addr{addr("192.168.1.3")}},
		{Name: "virtual", GUID: "fake", Index: 9, Up: true, Addresses: []netip.Addr{addr("172.16.0.2")}},
	}, Routes: []Route{
		{20, netip.MustParsePrefix("0.0.0.0/1"), addr("0.0.0.0"), 20},
		{20, netip.MustParsePrefix("128.0.0.0/1"), addr("0.0.0.0"), 20},
		{5, netip.MustParsePrefix("0.0.0.0/0"), addr("192.168.1.1"), 35},
		{9, netip.MustParsePrefix("0.0.0.0/0"), addr("172.16.0.1"), 2},
	}}
	return t, netbird.Status{Installed: true, Connection: "Connected", Service: "running", IPv4: addr("100.100.1.2"), ExitPeer4: "peer"}
}
func TestRouteEvidence(t *testing.T) {
	table, s := fixture()
	p, e := Select(table, s, Selection{})
	if e != nil || p.VPNIndex != 20 || p.PhysicalIndex4 != 5 {
		t.Fatal(p, e)
	}
	for _, tc := range []struct {
		name  string
		alter func(*Table, *netbird.Status)
	}{
		{"no netbird", func(_ *Table, s *netbird.Status) { *s = netbird.Status{} }},
		{"disconnected", func(_ *Table, s *netbird.Status) { s.Connection = "Disconnected" }},
		{"no exit", func(_ *Table, s *netbird.Status) { s.ExitPeer4 = "" }},
		{"only one half", func(t *Table, _ *netbird.Status) { t.Routes = t.Routes[1:] }},
		{"competing VPN", func(t *Table, _ *netbird.Status) {
			r := t.Routes[0]
			r.Index = 9
			r.Metric = 1
			t.Routes = append(t.Routes, r)
		}},
		{"removed adapter", func(t *Table, _ *netbird.Status) { t.Adapters = t.Adapters[1:] }},
		{"equal metrics", func(t *Table, _ *netbird.Status) { t.Adapters[2].Physical = true; t.Routes[3].Metric = 35 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tbl, s := fixture()
			tc.alter(&tbl, &s)
			if _, e := Select(tbl, s, Selection{}); e == nil {
				t.Fatal("ambiguous plan accepted")
			}
		})
	}
}

func TestFamiliesAreIndependent(t *testing.T) {
	for _, tc := range []struct {
		name, peer, policy                              string
		hasTunnel, hasRoute, hasPhysical, exit, exclude bool
	}{
		{name: "IPv6 absent", policy: "system_routing"},
		{name: "IPv6 direct only", policy: "system_routing", hasPhysical: true},
		{name: "IPv6 mesh only", policy: "block_tunnel", hasTunnel: true, hasPhysical: true},
		{name: "IPv6 ambiguous exit without physical gateway", peer: "ambiguous", policy: "block_tunnel", hasTunnel: true, hasRoute: true},
		{name: "IPv6 ambiguous exit with gateway", peer: "ambiguous", policy: "block_tunnel", hasTunnel: true, hasRoute: true, hasPhysical: true},
		{name: "IPv6 exit without physical gateway", peer: "peer", policy: "block_tunnel", hasTunnel: true, hasRoute: true, exit: true},
		{name: "dual stack", peer: "peer", policy: "exclude", hasTunnel: true, hasRoute: true, hasPhysical: true, exit: true, exclude: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			table, s := fixture()
			if tc.hasTunnel {
				s.IPv6 = netip.MustParseAddr("fd00::2")
				table.Adapters[0].Addresses = append(table.Adapters[0].Addresses, s.IPv6)
			}
			if tc.hasRoute {
				table.Routes = append(table.Routes, Route{20, netip.MustParsePrefix("::/0"), netip.IPv6Unspecified(), 6})
			}
			if tc.hasPhysical {
				table.Adapters[1].Addresses = append(table.Adapters[1].Addresses, netip.MustParseAddr("2001:db8::5"))
				table.Routes = append(table.Routes, Route{5, netip.MustParsePrefix("::/0"), netip.MustParseAddr("fe80::1"), 35})
			}
			s.ExitPeer6 = tc.peer
			p, e := Select(table, s, Selection{})
			if e != nil || !p.IPv4.ExclusionAvailable || p.IPv6.DriverPolicy != tc.policy || p.IPv6.ExitRouteConfirmed != tc.exit || p.IPv6.ExclusionAvailable != tc.exclude ||
				p.Addresses.TunnelIPv6.IsValid() != tc.hasTunnel || p.Addresses.InternetIPv6.IsValid() != tc.exclude {
				t.Fatalf("%+v %v", p, e)
			}
		})
	}
}

func TestIPv6Only(t *testing.T) {
	table, s := fixture()
	s.IPv4 = netip.Addr{}
	s.ExitPeer4 = ""
	s.IPv6 = netip.MustParseAddr("fd00::2")
	s.ExitPeer6 = "peer"
	table.Adapters[0].Addresses = []netip.Addr{s.IPv6}
	table.Adapters[1].Addresses = []netip.Addr{netip.MustParseAddr("2001:db8::5")}
	table.Routes = []Route{
		{20, netip.MustParsePrefix("::/1"), netip.IPv6Unspecified(), 6},
		{20, netip.MustParsePrefix("8000::/1"), netip.IPv6Unspecified(), 6},
		{5, netip.MustParsePrefix("::/0"), netip.MustParseAddr("fe80::1"), 35},
	}
	p, e := Select(table, s, Selection{})
	if e != nil || p.IPv4.ExclusionAvailable || !p.IPv6.ExclusionAvailable || p.Addresses.TunnelIPv4.IsValid() || p.Addresses.InternetIPv4.IsValid() {
		t.Fatal(p, e)
	}
}
func TestManualAndReconnect(t *testing.T) {
	tbl, s := fixture()
	tbl.Adapters[2].Physical = true
	tbl.Routes[3].Metric = 35
	p, e := Select(tbl, s, Selection{Physical: "wifi"})
	if e != nil || p.PhysicalIndex4 != 5 {
		t.Fatal(p, e)
	}
	tbl.Adapters[0].Index = 30
	tbl.Adapters[0].GUID = "recreated"
	tbl.Routes[0].Index = 30
	tbl.Routes[1].Index = 30
	p, e = Select(tbl, s, Selection{Physical: "wifi"})
	if e != nil || p.VPNIndex != 30 {
		t.Fatal(p, e)
	}
	if _, e = Select(tbl, s, Selection{VPN: "vpn", Physical: "wifi"}); e == nil {
		t.Fatal("stale GUID accepted")
	}
}
