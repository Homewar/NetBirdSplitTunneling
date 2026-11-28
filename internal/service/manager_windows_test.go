package service

import (
	"context"
	"errors"
	split "github.com/asciimoth/mullvad-split-tunnel-go"
	"net/netip"
	"netbird-split/internal/config"
	"netbird-split/internal/netbird"
	"netbird-split/internal/network"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type observedSession struct {
	applied      chan split.Addresses
	closed       chan struct{}
	cleanupError error
}

func (s *observedSession) Update(ctx context.Context, a split.Addresses, _ []string) error {
	select {
	case s.applied <- a:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (s *observedSession) Events(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
func (s *observedSession) Close() error                     { close(s.closed); return s.cleanupError }

func TestManagerAcrossNetworkChanges(t *testing.T) {
	for _, tc := range []struct {
		name    string
		cleanup error
	}{{"disconnect", nil}, {"failed reset", errors.New("reset failed")}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			src, e := os.Executable()
			if e != nil {
				t.Fatal(e)
			}
			b, e := os.ReadFile(src)
			if e != nil {
				t.Fatal(e)
			}
			exe := filepath.Join(t.TempDir(), "test-probe.exe")
			if e = os.WriteFile(exe, b, 0600); e != nil {
				t.Fatal(e)
			}
			profile := config.Default()
			if e = profile.Add(exe); e != nil {
				t.Fatal(e)
			}
			updates := make(chan netbird.Status, 2)
			physical := make(chan struct{}, 1)
			initial := netbird.Status{Connection: "Connected", IPv4: netip.MustParseAddr("100.64.1.1")}
			updates <- initial
			s := &observedSession{make(chan split.Addresses, 1), make(chan struct{}), tc.cleanup}
			m := NewManager()
			unwatched := make(chan struct{})
			m.watch = func() (<-chan struct{}, func() error, error) {
				return physical, func() error { close(unwatched); return nil }, nil
			}
			m.subscribe = func(context.Context) (<-chan netbird.Status, error) { return updates, nil }
			m.readPlan = func(status netbird.Status, _ network.Selection) (network.Plan, error) {
				if status.Connection != "Connected" {
					return network.Plan{}, errors.New("lost exit")
				}
				return network.Plan{VPN: "test", Addresses: split.Addresses{TunnelIPv4: status.IPv4}}, nil
			}
			m.open = func(_ context.Context, a split.Addresses, paths []string) (managedSession, error) {
				if a.TunnelIPv4 != initial.IPv4 || len(paths) != 1 {
					return nil, errors.New("unexpected initial plan")
				}
				return s, nil
			}
			if e = m.Enable(ctx, profile); e != nil {
				t.Fatal(e)
			}
			if !m.Status().Active {
				t.Fatal("inactive after enable")
			}
			next := initial
			next.IPv4 = netip.MustParseAddr("100.64.1.9")
			updates <- next
			select {
			case a := <-s.applied:
				if a.TunnelIPv4 != next.IPv4 {
					t.Fatal(a)
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			updates <- netbird.Status{Connection: "Disconnected"}
			select {
			case <-m.done:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			<-s.closed
			<-unwatched
			final := m.Status()
			if final.Active || final.LastError == "" || final.RecoveryRequired != (tc.cleanup != nil) {
				t.Fatal(final)
			}
			if e = m.Disable(); (e != nil) != (tc.cleanup != nil) {
				t.Fatal(e)
			}
		})
	}
}
