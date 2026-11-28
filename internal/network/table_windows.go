package network

import (
	"golang.org/x/sys/windows"
	w "golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"
	"net/netip"
	"unsafe"
)

type Adapter struct {
	Name, GUID             string
	LUID                   uint64
	Index                  uint32
	Up, Physical           bool
	Addresses              []netip.Addr
	Preferred4, Preferred6 netip.Addr
}
type Route struct {
	Index   uint32
	Prefix  netip.Prefix
	Gateway netip.Addr
	Metric  uint64
}
type Table struct {
	Adapters []Adapter
	Routes   []Route
}

var getBestRoute = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetBestRoute2")

// Windows выбирает исходный адрес внутри заданного интерфейса без отправки пакета.
func preferred(index uint32, target netip.Addr) netip.Addr {
	var dst, src w.RawSockaddrInet
	if e := dst.SetAddr(target); e != nil {
		return netip.Addr{}
	}
	var row w.MibIPforwardRow2
	rc, _, _ := getBestRoute.Call(0, uintptr(index), 0, uintptr(unsafe.Pointer(&dst)), 0, uintptr(unsafe.Pointer(&row)), uintptr(unsafe.Pointer(&src)))
	if rc != 0 {
		return netip.Addr{}
	}
	return src.Addr().WithZone("")
}

func Read() (Table, error) {
	var t Table
	rows, err := w.GetIfTable2Ex(w.MibIfEntryNormalWithoutStatistics)
	if err != nil {
		return t, err
	}
	ips, err := w.GetUnicastIPAddressTable(windows.AF_UNSPEC)
	if err != nil {
		return t, err
	}
	for _, row := range rows {
		physical := row.InterfaceAndOperStatusFlags&w.IAOSFHardwareInterface != 0 && (row.Type == w.IfTypeEthernetCSMACD || row.Type == w.IfTypeIEEE80211)
		a := Adapter{Name: row.Alias(), GUID: row.InterfaceGUID.String(), Index: row.InterfaceIndex, LUID: uint64(row.InterfaceLUID), Up: row.OperStatus == w.IfOperStatusUp, Physical: physical}
		for _, ip := range ips {
			if ip.InterfaceLUID == row.InterfaceLUID && !ip.SkipAsSource && ip.DadState == w.DadStatePreferred && ip.ValidLifetime > 0 {
				a.Addresses = append(a.Addresses, ip.Address.Addr().WithZone(""))
			}
		}
		if a.Up && a.Physical {
			a.Preferred4 = preferred(a.Index, netip.MustParseAddr("192.0.2.1"))
			a.Preferred6 = preferred(a.Index, netip.MustParseAddr("2001:db8::1"))
		}
		t.Adapters = append(t.Adapters, a)
	}
	metrics, err := w.GetIPInterfaceTable(windows.AF_UNSPEC)
	if err != nil {
		return t, err
	}
	routes, err := w.GetIPForwardTable2(windows.AF_UNSPEC)
	if err != nil {
		return t, err
	}
	for _, r := range routes {
		for _, m := range metrics {
			if r.InterfaceLUID == m.InterfaceLUID && r.DestinationPrefix.RawPrefix.Family == m.Family && m.Connected && r.ValidLifetime > 0 {
				t.Routes = append(t.Routes, Route{r.InterfaceIndex, r.DestinationPrefix.Prefix(), r.NextHop.Addr(), uint64(r.Metric) + uint64(m.Metric)})
				break
			}
		}
	}
	return t, nil
}
