package service

import (
	"context"
	"errors"
	split "github.com/asciimoth/mullvad-split-tunnel-go"
	"log/slog"
	"netbird-split/internal/config"
	"netbird-split/internal/driver"
	"netbird-split/internal/netbird"
	"netbird-split/internal/network"
	"slices"
	"sync"
	"time"
)

type State struct {
	Active           bool
	RecoveryRequired bool
	LastError        string        `json:",omitempty"`
	Plan             *network.Plan `json:",omitempty"`
}
type Manager struct {
	readPlan  func(netbird.Status, network.Selection) (network.Plan, error)
	watch     func() (<-chan struct{}, func() error, error)
	subscribe func(context.Context) (<-chan netbird.Status, error)
	open      func(context.Context, split.Addresses, []string) (managedSession, error)
	commands  sync.Mutex
	mu        sync.Mutex
	state     State
	stop      context.CancelFunc
	done      chan struct{}
}

type managedSession interface {
	Update(context.Context, split.Addresses, []string) error
	Events(context.Context) error
	Close() error
}

func NewManager() *Manager {
	return &Manager{readPlan: inspect, watch: network.Watch, subscribe: netbird.Subscribe,
		open: func(ctx context.Context, a split.Addresses, paths []string) (managedSession, error) {
			return (driver.MullvadDriver{}).Open(ctx, a, paths)
		}}
}

func (m *Manager) Status() State { m.mu.Lock(); defer m.mu.Unlock(); return m.state }
func (m *Manager) set(s State)   { m.mu.Lock(); defer m.mu.Unlock(); m.state = s }
func inspect(s netbird.Status, sel network.Selection) (network.Plan, error) {
	t, e := network.Read()
	if e != nil {
		return network.Plan{}, e
	}
	return network.Select(t, s, sel)
}
func (m *Manager) Enable(ctx context.Context, p config.Profile) error {
	m.commands.Lock()
	defer m.commands.Unlock()
	if m.Status().Active {
		return errors.New("сессия уже активна; для изменения правил сначала выполните disable")
	}
	if err := p.Validate(); err != nil {
		return err
	}
	paths, e := p.Paths()
	if e != nil {
		return e
	}
	changes, unwatch, e := m.watch()
	if e != nil {
		return e
	}
	run, stop := context.WithCancel(ctx)
	updates, e := m.subscribe(run)
	if e != nil {
		stop()
		return errors.Join(e, unwatch())
	}
	initial, finish := context.WithTimeout(run, 5*time.Second)
	status, e := netbird.Next(initial, updates)
	finish()
	if e != nil {
		stop()
		return errors.Join(e, unwatch())
	}
	plan, e := m.readPlan(status, p.Network)
	if e != nil {
		stop()
		return errors.Join(e, unwatch())
	}
	setup, cancel := context.WithTimeout(ctx, 30*time.Second)
	session, e := m.open(setup, plan.Addresses, paths)
	cancel()
	if e != nil {
		stop()
		pending, err := driver.HasJournal()
		e = errors.Join(e, err, unwatch())
		m.set(State{RecoveryRequired: pending || err != nil, LastError: e.Error()})
		return e
	}
	m.stop = stop
	m.done = make(chan struct{})
	m.set(State{Active: true, Plan: &plan})
	slog.Info("сессия включена", "rules", len(paths), "vpnIndex", plan.VPNIndex)
	done := m.done
	go func() {
		e := m.monitor(run, session, p, paths, plan, status, changes, updates)
		cleanup := session.Close()
		e = errors.Join(e, cleanup, unwatch())
		stop()
		final := State{RecoveryRequired: cleanup != nil}
		if e != nil {
			final.LastError = e.Error()
			slog.Error("сессия завершена", "error", e)
		}
		m.set(final)
		if e == nil {
			slog.Info("сессия отключена")
		}
		close(done)
	}()
	return nil
}
func (m *Manager) monitor(ctx context.Context, s managedSession, p config.Profile, paths []string, plan network.Plan, status netbird.Status, changes <-chan struct{}, updates <-chan netbird.Status) error {
	reader, cancel := context.WithCancel(ctx)
	events := make(chan error, 1)
	go func() { events <- s.Events(reader); close(events) }()
	defer func() { cancel(); <-events }()
	tick := time.NewTicker(45 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case e := <-events:
			if ctx.Err() != nil {
				return nil
			}
			return e
		case <-changes:
		case updated, ok := <-updates:
			if ctx.Err() != nil {
				return nil
			}
			if !ok {
				return errors.New("поток статуса NetBird закрыт")
			}
			if updated.Error != "" {
				return errors.New(updated.Error)
			}
			status = updated
		case <-tick.C:
			checked, e := p.Paths()
			if e != nil {
				return e
			}
			if !slices.Equal(checked, paths) {
				return errors.New("изменился путь EXE")
			}
		}
		if ctx.Err() != nil {
			return nil
		}
		next, e := m.readPlan(status, p.Network)
		if e != nil {
			return e
		}
		if next != plan {
			change, cancel := context.WithTimeout(ctx, 10*time.Second)
			e = s.Update(change, next.Addresses, paths)
			cancel()
			if e != nil {
				return e
			}
			plan = next
			published := plan
			m.set(State{Active: true, Plan: &published})
		}
	}
}
func (m *Manager) Disable() error {
	m.commands.Lock()
	defer m.commands.Unlock()
	if m.stop != nil {
		m.stop()
		<-m.done
		m.stop = nil
	}
	if s := m.Status(); s.RecoveryRequired {
		if s.LastError != "" {
			return errors.New(s.LastError)
		}
		return errors.New("в журнале остались объекты WFP; требуется reset")
	}
	return nil
}
func (m *Manager) Reset(ctx context.Context) error {
	// Сервер обрабатывает управляющие команды последовательно.
	_ = m.Disable()
	if e := driver.Recover(ctx); e != nil {
		return e
	}
	m.set(State{})
	return nil
}
