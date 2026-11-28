package service

import (
	"context"
	"errors"
	"golang.org/x/sys/windows/svc"
	"log/slog"
	"net"
	"netbird-split/internal/driver"
	"sync"
)

type Host struct{}

func (Host) Execute(_ []string, requests <-chan svc.ChangeRequest, states chan<- svc.Status) (bool, uint32) {
	states <- svc.Status{State: svc.StartPending}
	control, e := listen(pipe, localACL)
	if e != nil {
		slog.Error("открытие IPC", "error", e)
		return false, 1
	}
	status, e := listen(statusPipe, statusACL)
	if e != nil {
		control.Close()
		slog.Error("открытие канала статуса", "error", e)
		return false, 1
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := NewManager()
	if pending, err := driver.HasJournal(); pending || err != nil {
		state := State{RecoveryRequired: true}
		if err != nil {
			state.LastError = err.Error()
		}
		m.set(state)
	}
	finished := make(chan error, 2)
	var workers sync.WaitGroup
	serve := func(l net.Listener, readOnly bool) {
		defer workers.Done()
		for {
			conn, e := l.Accept()
			if e != nil {
				finished <- e
				return
			}
			if e = handle(ctx, m, conn, readOnly); e != nil {
				slog.Warn("IPC", "error", e)
			}
		}
	}
	workers.Add(2)
	go serve(control, false)
	go serve(status, true)
	live := svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown | svc.AcceptPowerEvent}
	states <- live
	running := true
	for running {
		select {
		case r, ok := <-requests:
			if !ok {
				running = false
				break
			}
			switch r.Cmd {
			case svc.Stop, svc.Shutdown:
				running = false
			case svc.Interrogate:
				states <- live
			case svc.PowerEvent:
				if r.EventType == 4 {
					if e := m.Disable(); e != nil {
						slog.Warn("приостановка системы", "error", e)
					}
				}
			}
		case e = <-finished:
			running = false
		}
	}
	states <- svc.Status{State: svc.StopPending}
	cancel()
	control.Close()
	status.Close()
	workers.Wait()
	if err := m.Disable(); err != nil {
		slog.Error("остановка", "error", err)
		return false, 1
	}
	if e != nil && !errors.Is(e, net.ErrClosed) {
		return false, 1
	}
	return false, 0
}
