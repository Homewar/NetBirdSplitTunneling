package network

import (
	"errors"
	"fmt"
	split "github.com/asciimoth/mullvad-split-tunnel-go"
	"net/netip"
	"netbird-split/internal/netbird"
	"slices"
	"strings"
)

type Selection struct {
	VPN      string `json:"vpnInterfaceGuid,omitempty"`
	Physical string `json:"physicalInterfaceGuid,omitempty"`
}
type Plan struct {
	VPN, Physical4, Physical6                string
	VPNIndex, PhysicalIndex4, PhysicalIndex6 uint32
	Addresses                                split.Addresses
	ExitPeer4, ExitPeer6                     string
	IPv4                                     FamilyPlan `json:"ipv4"`
	IPv6                                     FamilyPlan `json:"ipv6"`
}

type FamilyPlan struct {
	ExitRouteConfirmed bool       `json:"exitRouteConfirmed"`
	ExclusionAvailable bool       `json:"exclusionAvailable"`
	TunnelAdapter      string     `json:"tunnelAdapter,omitempty"`
	TunnelIndex        uint32     `json:"tunnelIndex,omitempty"`
	TunnelAddress      netip.Addr `json:"tunnelAddress"`
	PhysicalAddress    netip.Addr `json:"physicalAddress"`
	DriverPolicy       string     `json:"driverPolicy"`
	Reason             string     `json:"reason,omitempty"`
}

func (t Table) winner(prefix netip.Prefix) (uint32, bool) {
	var best uint64
	var idx uint32
	found := false
	for _, r := range t.Routes {
		if r.Prefix != prefix {
			continue
		}
		if !found || r.Metric < best {
			idx, best, found = r.Index, r.Metric, true
		} else if r.Metric == best && r.Index != idx {
			idx = 0
		}
	}
	return idx, found
}
func (t Table) covers(idx uint32, v4 bool) bool {
	halves := []string{"::/1", "8000::/1", "::/0"}
	if v4 {
		halves = []string{"0.0.0.0/1", "128.0.0.0/1", "0.0.0.0/0"}
	}
	def, _ := t.winner(netip.MustParsePrefix(halves[2]))
	for _, s := range halves[:2] {
		i, ok := t.winner(netip.MustParsePrefix(s))
		if !ok {
			i = def
		}
		if i != idx {
			return false
		}
	}
	return true
}
func (t Table) physical(v4 bool, manual string) (a Adapter, ip netip.Addr, err error) {
	found := false
	var metric uint64
	for _, r := range t.Routes {
		if r.Prefix.Bits() != 0 || r.Prefix.Addr().Is4() != v4 || r.Gateway.IsUnspecified() {
			continue
		}
		for _, candidate := range t.Adapters {
			if candidate.Index != r.Index || !candidate.Physical || !candidate.Up || manual != "" && !strings.EqualFold(manual, candidate.GUID) {
				continue
			}
			if !found || r.Metric < metric {
				a, metric, found = candidate, r.Metric, true
			} else if r.Metric == metric && a.Index != candidate.Index {
				a = Adapter{}
			}
		}
	}
	if !found {
		return
	}
	if a.Index == 0 {
		return a, ip, errors.New("равные метрики физических адаптеров: укажите GUID")
	}
	preferred := a.Preferred6
	if v4 {
		preferred = a.Preferred4
	}
	if preferred.IsGlobalUnicast() && preferred.Is4() == v4 && slices.Contains(a.Addresses, preferred) {
		return a, preferred, nil
	}
	for _, addr := range a.Addresses {
		if addr.Is4() == v4 && addr.IsGlobalUnicast() {
			if ip.IsValid() {
				return a, ip, fmt.Errorf("неоднозначный выбор исходного адреса %s", a.Name)
			}
			ip = addr
		}
	}
	if !ip.IsValid() {
		err = fmt.Errorf("нет исходного адреса на %s", a.Name)
	}
	return
}
func Select(t Table, s netbird.Status, sel Selection) (Plan, error) {
	p := Plan{IPv4: FamilyPlan{DriverPolicy: "system_routing"}, IPv6: FamilyPlan{DriverPolicy: "system_routing"}}
	if s.Error != "" || s.Connection != "Connected" || s.Service != "running" {
		reason := "требуется подключённая служба NetBird"
		p.IPv4.Reason, p.IPv6.Reason = reason, reason
		return p, errors.New(reason)
	}
	a4, ipv4 := t.family(true, s.IPv4, s.ExitPeer4, sel)
	a6, ipv6 := t.family(false, s.IPv6, s.ExitPeer6, sel)
	p.IPv4, p.IPv6 = ipv4, ipv6
	p.Physical4, p.PhysicalIndex4 = a4.GUID, a4.Index
	p.Physical6, p.PhysicalIndex6 = a6.GUID, a6.Index
	if p.IPv4.ExitRouteConfirmed {
		p.ExitPeer4 = s.ExitPeer4
	}
	if p.IPv6.ExitRouteConfirmed {
		p.ExitPeer6 = s.ExitPeer6
	}
	p.VPN, p.VPNIndex = p.IPv4.TunnelAdapter, p.IPv4.TunnelIndex
	if p.VPNIndex == 0 || !p.IPv4.ExclusionAvailable && p.IPv6.ExclusionAvailable {
		p.VPN, p.VPNIndex = p.IPv6.TunnelAdapter, p.IPv6.TunnelIndex
	}
	if !p.IPv4.ExclusionAvailable && !p.IPv6.ExclusionAvailable {
		return p, fmt.Errorf("исключения недоступны (IPv4 — %s, IPv6 — %s)", p.IPv4.Reason, p.IPv6.Reason)
	}
	p.Addresses.TunnelIPv4, p.Addresses.InternetIPv4 = p.IPv4.driverAddresses()
	p.Addresses.TunnelIPv6, p.Addresses.InternetIPv6 = p.IPv6.driverAddresses()
	return p, nil
}

func (f FamilyPlan) driverAddresses() (tunnel, physical netip.Addr) {
	if f.ExclusionAvailable {
		return f.TunnelAddress, f.PhysicalAddress
	}
	if f.DriverPolicy == "block_tunnel" {
		// ABI Mullvad блокирует туннельный трафик исключённых процессов,
		// когда задан только адрес туннеля этого семейства.
		return f.TunnelAddress, netip.Addr{}
	}
	return netip.Addr{}, netip.Addr{}
}

func (t Table) family(v4 bool, tunnel netip.Addr, peer string, sel Selection) (Adapter, FamilyPlan) {
	a, ip, err := t.physical(v4, sel.Physical)
	if err != nil {
		ip = netip.Addr{}
	}
	f := FamilyPlan{DriverPolicy: "system_routing", PhysicalAddress: ip}
	var tunnelAdapter Adapter
	for _, a := range t.Adapters {
		if !tunnel.IsValid() || tunnel.Is4() != v4 || !a.Up || a.Physical || sel.VPN != "" && !strings.EqualFold(a.GUID, sel.VPN) || !slices.Contains(a.Addresses, tunnel) {
			continue
		}
		if tunnelAdapter.Index != 0 {
			f.Reason = "несколько адаптеров с адресом NetBird"
			return a, f
		}
		tunnelAdapter = a
	}
	if tunnelAdapter.Index == 0 {
		f.Reason = "адрес семейства на адаптере NetBird не найден"
		return a, f
	}
	f.TunnelAddress, f.TunnelAdapter, f.TunnelIndex = tunnel, tunnelAdapter.GUID, tunnelAdapter.Index
	f.DriverPolicy = "block_tunnel"
	switch {
	case peer == "":
		f.Reason = "Exit Node семейства не обнаружен"
	case peer == "ambiguous":
		f.Reason = "несколько подключённых пиров объявляют Exit Node семейства"
	case !t.covers(tunnelAdapter.Index, v4):
		f.Reason = "эффективный маршрут семейства через NetBird не подтверждён"
	default:
		f.ExitRouteConfirmed = true
		switch {
		case err != nil:
			f.Reason = err.Error()
		case !ip.IsValid():
			f.Reason = "нет подходящего физического шлюза семейства"
		default:
			f.ExclusionAvailable = true
			f.DriverPolicy = "exclude"
		}
	}
	return a, f
}
