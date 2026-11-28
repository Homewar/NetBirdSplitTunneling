package driver

import (
	"context"
	"errors"
	"fmt"
	split "github.com/asciimoth/mullvad-split-tunnel-go"
	"log/slog"
	"time"
)

type SplitTunnelDriver interface {
	State(context.Context) (split.State, error)
	Initialize(context.Context, split.Sublayers) error
	RegisterProcesses(context.Context, []split.Process) error
	SetAddresses(context.Context, split.Addresses) error
	SetExcludedPaths(context.Context, []string) error
	ReadEvent(context.Context) (split.Event, error)
	Reset(context.Context) error
	Close() error
}
type MullvadDriver struct{}
type Session struct {
	device SplitTunnelDriver
	keys   layerKeys
}

func configure(ctx context.Context, d SplitTunnelDriver, l split.Sublayers, a split.Addresses, paths []string, snapshot func() (split.Snapshot, error)) error {
	if e := d.Initialize(ctx, l); e != nil {
		return e
	}
	snap, e := snapshot()
	if e != nil {
		return e
	}
	for _, w := range snap.Warnings {
		slog.Debug("снимок процессов", "pid", w.PID, "operation", w.Operation, "error", w.Err)
	}
	if e = d.RegisterProcesses(ctx, snap.Processes); e != nil {
		return e
	}
	if e = d.SetAddresses(ctx, a); e != nil {
		return e
	}
	if e = d.SetExcludedPaths(ctx, paths); e != nil {
		return e
	}
	state, e := d.State(ctx)
	if e != nil {
		return e
	}
	if state != split.StateEngaged {
		return fmt.Errorf("состояние драйвера после настройки: %s", state)
	}
	return nil
}
func (MullvadDriver) Open(ctx context.Context, a split.Addresses, paths []string) (*Session, error) {
	if e := startDriver(ctx); e != nil {
		return nil, e
	}
	d, e := split.Open()
	if e != nil {
		return nil, e
	}
	state, e := d.State(ctx)
	if e != nil || state != split.StateStarted {
		return nil, errors.Join(fmt.Errorf("невозможно начать собственную сессию, состояние %v", state), e, d.Close())
	}
	keys, e := reserve()
	if e != nil {
		return nil, errors.Join(e, d.Close())
	}
	// При неопределённом результате транзакции ключи остаются для reset.
	if e = keys.change(true); e != nil {
		return nil, errors.Join(e, d.Close())
	}
	l, e := keys.protocol()
	if e != nil {
		return nil, errors.Join(e, keys.cleanup(), d.Close())
	}
	s := &Session{d, keys}
	if e = configure(ctx, d, l, a, paths, split.SnapshotProcesses); e != nil {
		return nil, errors.Join(e, s.Close())
	}
	return s, nil
}
func (s *Session) Update(ctx context.Context, a split.Addresses, paths []string) error {
	if e := s.device.SetExcludedPaths(ctx, nil); e != nil {
		return e
	}
	if e := s.device.SetAddresses(ctx, a); e != nil {
		return e
	}
	if e := s.device.SetExcludedPaths(ctx, paths); e != nil {
		return e
	}
	st, e := s.device.State(ctx)
	if e != nil {
		return e
	}
	if st != split.StateEngaged {
		return fmt.Errorf("повторная настройка: %s", st)
	}
	return nil
}
func (s *Session) Events(ctx context.Context) error {
	for {
		event, e := s.device.ReadEvent(ctx)
		if e != nil {
			return e
		}
		if event.ID.IsSplittingError() || event.ID == split.EventErrorMessage {
			return fmt.Errorf("ошибка драйвера %v, NTSTATUS %x: %s", event.ID, event.NTStatus, event.Message)
		}
		slog.Debug("событие драйвера", "id", event.ID, "pid", event.PID)
	}
}
func (s *Session) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	e := s.device.Reset(ctx)
	if e == nil {
		var state split.State
		state, e = s.device.State(ctx)
		if e == nil && state != split.StateStarted {
			e = fmt.Errorf("сброс оставил состояние %s", state)
		}
	}
	if e == nil {
		e = s.keys.cleanup()
	}
	return errors.Join(e, s.device.Close())
}
func Recover(ctx context.Context) error {
	keys, ok, e := recorded()
	if e != nil || !ok {
		return e
	}
	i := Inspect()
	if i.Error != "" || i.Conflict != "" || i.VerifiedVersion == "" {
		return fmt.Errorf("не удалось проверить владельца драйвера: %+v", i)
	}
	if i.Service == "stopped" {
		return keys.cleanup()
	}
	if i.Service != "running" {
		return fmt.Errorf("состояние SCM: %s", i.Service)
	}
	d, e := split.Open()
	if e != nil {
		return e
	}
	defer d.Close()
	st, e := d.State(ctx)
	if e != nil {
		return e
	}
	if st != split.StateStarted {
		return fmt.Errorf("оставшееся состояние %s: перезагрузите тестовую VM перед очисткой журнала", st)
	}
	return keys.cleanup()
}
