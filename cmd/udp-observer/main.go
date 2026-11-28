package main

import (
	"encoding/hex"
	"flag"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strings"
)

func run(bind string) error {
	a, e := netip.ParseAddrPort(bind)
	if e != nil {
		return e
	}
	if !a.Addr().IsValid() || a.Addr().IsUnspecified() || a.Port() == 0 {
		return fmt.Errorf("укажите конкретный IP и порт")
	}
	c, e := net.ListenUDP("udp", net.UDPAddrFromAddrPort(a))
	if e != nil {
		return e
	}
	defer c.Close()
	var buf [160]byte
	for {
		n, peer, e := c.ReadFromUDPAddrPort(buf[:])
		if e != nil {
			return e
		}
		f := strings.Fields(string(buf[:n]))
		if len(f) != 3 || f[0] != "NBST1" || len(f[1]) != 32 || f[2] != strings.Repeat(".", 64) {
			continue
		}
		if _, e := hex.DecodeString(f[1]); e != nil {
			continue
		}
		if _, e = c.WriteToUDPAddrPort([]byte("NBST1 "+f[1]+" "+peer.Addr().Unmap().String()), peer); e != nil {
			return e
		}
	}
}
func main() {
	bind := flag.String("listen", "", "адрес лабораторного UDP-наблюдателя IP:порт")
	flag.Parse()
	if e := run(*bind); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
