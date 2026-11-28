package driver

import (
	"context"
	"errors"
	split "github.com/asciimoth/mullvad-split-tunnel-go"
	"slices"
	"testing"
)

type mockDriver struct {
	SplitTunnelDriver
	calls []string
	fail  string
	state split.State
}

func (d *mockDriver) step(s string) error {
	d.calls = append(d.calls, s)
	if d.fail == s {
		return errors.New("injected")
	}
	return nil
}
func (d *mockDriver) Initialize(context.Context, split.Sublayers) error { return d.step("init") }
func (d *mockDriver) RegisterProcesses(context.Context, []split.Process) error {
	return d.step("snapshot")
}
func (d *mockDriver) SetAddresses(context.Context, split.Addresses) error { return d.step("addresses") }
func (d *mockDriver) SetExcludedPaths(context.Context, []string) error    { return d.step("paths") }
func (d *mockDriver) State(context.Context) (split.State, error)          { return d.state, d.step("state") }
func (d *mockDriver) Reset(context.Context) error                         { return d.step("reset") }
func (d *mockDriver) Close() error                                        { return d.step("close") }
func TestSetupOrder(t *testing.T) {
	snap := func() (split.Snapshot, error) { return split.Snapshot{}, nil }
	for _, tc := range []struct {
		fail string
		want []string
	}{{"", []string{"init", "snapshot", "addresses", "paths", "state"}}, {"addresses", []string{"init", "snapshot", "addresses"}}} {
		d := mockDriver{state: split.StateEngaged, fail: tc.fail}
		e := configure(context.Background(), &d, split.Sublayers{}, split.Addresses{}, nil, snap)
		if (e != nil) != (tc.fail != "") || !slices.Equal(d.calls, tc.want) {
			t.Fatal(d.calls, e)
		}
	}
}
func TestFailedResetPreservesLayers(t *testing.T) {
	d := mockDriver{fail: "reset"}
	s := Session{device: &d}
	if e := s.Close(); e == nil || !slices.Equal(d.calls, []string{"reset", "close"}) {
		t.Fatal(d.calls, e)
	}
}
func TestWrongStateAfterReset(t *testing.T) {
	d := mockDriver{state: split.StateEngaged}
	s := Session{device: &d}
	if e := s.Close(); e == nil || !slices.Equal(d.calls, []string{"reset", "state", "close"}) {
		t.Fatal(d.calls, e)
	}
}
func TestRejectMissingPackage(t *testing.T) {
	if Verify(t.TempDir()) == nil {
		t.Fatal("missing package accepted")
	}
}
