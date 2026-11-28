package main

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

func TestUDPObservation(t *testing.T) {
	for _, tc := range []struct{ network, bind string }{{"udp4", "127.0.0.1:0"}, {"udp6", "[::1]:0"}} {
		t.Run(tc.network, func(t *testing.T) {
			c, e := net.ListenPacket(tc.network, tc.bind)
			if e != nil {
				t.Fatal(e)
			}
			defer c.Close()
			done := make(chan error, 1)
			go func() {
				var b [160]byte
				n, peer, e := c.ReadFrom(b[:])
				if e == nil {
					fields := strings.Fields(string(b[:n]))
					_, e = c.WriteTo([]byte("NBST1 "+fields[1]+" "+peer.(*net.UDPAddr).IP.String()), peer)
				}
				done <- e
			}()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			r, e := probe(ctx, tc.network, c.LocalAddr().String())
			if e != nil || !r.Observed.IsLoopback() {
				t.Fatal(r, e)
			}
			if e = <-done; e != nil {
				t.Fatal(e)
			}
		})
	}
}
