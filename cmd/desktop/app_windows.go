//go:build desktop

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"netbird-split/internal/apps"
	"netbird-split/internal/config"
	"netbird-split/internal/driver"
	"netbird-split/internal/netbird"
	"netbird-split/internal/network"
	"netbird-split/internal/service"
	"netbird-split/internal/system"
)

type App struct{ ctx context.Context }
type Snapshot struct {
	NetBird                                           netbird.Status
	Driver                                            driver.Info
	Plan                                              network.Plan
	Profile                                           config.Profile
	Session                                           service.State
	Manager, NetworkError, SessionError, ProfileError string
}

func (a *App) Status() Snapshot {
	ctx, cancel := context.WithTimeout(a.ctx, 8*time.Second)
	defer cancel()
	s := Snapshot{NetBird: netbird.Detect(ctx)}
	table, e := network.Read()
	if e == nil {
		s.Plan, e = network.Select(table, s.NetBird, network.Selection{})
	}
	if e != nil {
		s.NetworkError = e.Error()
	}
	store, e := config.UserStore()
	if e == nil {
		s.Profile, e = store.Load()
	}
	if e != nil {
		s.ProfileError = e.Error()
	} else if table.Adapters != nil && s.Profile.Network != (network.Selection{}) {
		s.Plan, e = network.Select(table, s.NetBird, s.Profile.Network)
		s.NetworkError = ""
		if e != nil {
			s.NetworkError = e.Error()
		}
	}
	state, _, e := system.Service(service.Name)
	s.Manager = system.StateName(state)
	if e != nil {
		s.SessionError = e.Error()
	}
	if s.Manager == "running" {
		read, stop := context.WithTimeout(ctx, 2*time.Second)
		defer stop()
		s.Session, e = service.Call(read, "status", nil)
		if e != nil {
			s.SessionError = e.Error()
		}
	}
	s.Driver = driver.Inspect()
	return s
}

func (a *App) Choose() error {
	files, e := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{Title: "Выберите приложения", Filters: []runtime.FileFilter{{DisplayName: "Приложения Windows", Pattern: "*.exe"}}})
	if e != nil || len(files) == 0 {
		return e
	}
	return a.Add(files)
}
func (a *App) Add(paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	store, e := config.UserStore()
	if e != nil {
		return e
	}
	return store.Update(func(p *config.Profile) error {
		for _, path := range paths {
			if e := p.Add(path); e != nil {
				return fmt.Errorf("%s: %w", path, e)
			}
		}
		return nil
	})
}
func (a *App) Remove(id string) error {
	store, e := config.UserStore()
	if e != nil {
		return e
	}
	return store.Update(func(p *config.Profile) error { return p.Remove(id) })
}
func (a *App) SetRule(id string, on bool) error {
	store, e := config.UserStore()
	if e != nil {
		return e
	}
	return store.Update(func(p *config.Profile) error {
		for i, r := range p.Applications {
			if r.ID == id {
				p.Applications[i].Enabled = on
				return nil
			}
		}
		return errors.New("правило не найдено")
	})
}
func (a *App) Browse(kind string) ([]apps.Entry, error) {
	switch kind {
	case "processes":
		return apps.Processes()
	case "installed":
		return apps.Installed()
	default:
		return nil, errors.New("неизвестный список приложений")
	}
}
func (a *App) Adapters() (network.Table, error) { return network.Read() }
func (a *App) SelectAdapters(vpn, physical string) error {
	store, e := config.UserStore()
	if e != nil {
		return e
	}
	return store.Update(func(p *config.Profile) error { p.Network = network.Selection{VPN: vpn, Physical: physical}; return nil })
}
func (a *App) Control(command string) error {
	switch command {
	case "enable":
		store, e := config.UserStore()
		if e != nil {
			return e
		}
		profile, e := store.Load()
		if e != nil {
			return e
		}
		if _, e = profile.Paths(); e != nil {
			return e
		}
		return changeSession(a.ctx, command, &profile)
	case "disable", "reset":
		return changeSession(a.ctx, command, nil)
	default:
		return errors.New("неизвестная команда")
	}
}
func (a *App) Export() error {
	path, e := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "Сохранить диагностику", DefaultFilename: "netbird-split.json", Filters: []runtime.FileFilter{{DisplayName: "JSON", Pattern: "*.json"}}})
	if e != nil || path == "" {
		return e
	}
	if !strings.HasSuffix(strings.ToLower(path), ".json") {
		path += ".json"
	}
	table, tableErr := network.Read()
	data := map[string]any{"status": a.Status(), "network": table}
	if tableErr != nil {
		data["networkReadError"] = tableErr.Error()
	}
	b, e := json.MarshalIndent(data, "", "  ")
	if e != nil {
		return e
	}
	return os.WriteFile(path, append(b, '\n'), 0600)
}
