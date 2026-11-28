package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"netbird-split/internal/apps"
	"netbird-split/internal/config"
	"netbird-split/internal/driver"
	"netbird-split/internal/netbird"
	"netbird-split/internal/network"
	"netbird-split/internal/service"
	"netbird-split/internal/system"
	"os"
	"path/filepath"
	"time"
	"unicode/utf16"
)

const usage = `nbst detect | stream-status | status | interfaces | diagnostics | processes | apps
nbst driver status | verify DIR | install DIR | uninstall
nbst rules | add EXE | remove EXE/ID | rule ID on/off
nbst adapters VPN-GUID/auto PHYSICAL-GUID/auto
nbst enable [--only EXE] | disable | reset`

func printJSON(v any) error {
	return writeJSON(os.Stdout, v)
}

func writeJSON(w io.Writer, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	// Windows PowerShell 5.1 может прочитать stdout EXE в OEM-кодировке.
	// JSON-экранирование сохраняет текст при чтении через любой ASCII-совместимый кодек.
	out := make([]byte, 0, len(data)+1)
	for _, r := range string(data) {
		switch {
		case r <= 127:
			out = append(out, byte(r))
		case r <= 0xffff:
			out = fmt.Appendf(out, `\u%04x`, r)
		default:
			hi, lo := utf16.EncodeRune(r)
			out = fmt.Appendf(out, `\u%04x\u%04x`, hi, lo)
		}
	}
	_, err = w.Write(append(out, '\n'))
	return err
}
func report(ctx context.Context, cmd string, p config.Profile) error {
	t, e := network.Read()
	if e != nil {
		return e
	}
	if cmd == "interfaces" {
		return printJSON(t.Adapters)
	}
	c, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	s := netbird.Detect(c)
	plan, err := network.Select(t, s, p.Network)
	out := map[string]any{
		"netbird": s, "plan": plan,
		"exitRouteConfirmed": plan.IPv4.ExitRouteConfirmed || plan.IPv6.ExitRouteConfirmed,
		"exclusionAvailable": err == nil,
	}
	if err != nil {
		out["unavailableReason"] = err.Error()
	}
	if cmd != "detect" {
		out["driver"] = driver.Inspect()
		out["configuredRules"] = len(p.Applications)
		st, _, e := system.Service(service.Name)
		if e != nil {
			return e
		}
		out["managerService"] = system.StateName(st)
		if system.StateName(st) == "running" {
			ipc, stop := context.WithTimeout(ctx, 2*time.Second)
			defer stop()
			live, e := service.Call(ipc, "status", nil)
			if e != nil {
				out["managerError"] = e.Error()
			} else {
				out["session"] = live
			}
		}
	}
	if cmd == "diagnostics" {
		out["network"] = t
	}
	return printJSON(out)
}
func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	cmd := args[0]
	a := args[1:]
	store, e := config.UserStore()
	if e != nil {
		return e
	}
	switch cmd {
	case "stream-status":
		if len(a) != 0 {
			break
		}
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		updates, e := netbird.Subscribe(c)
		if e != nil {
			return e
		}
		s, e := netbird.Next(c, updates)
		if e != nil {
			return e
		}
		return printJSON(s)
	case "help", "--help", "-h":
		fmt.Println(usage)
		return nil
	case "driver":
		if len(a) == 1 {
			switch a[0] {
			case "status":
				return printJSON(driver.Inspect())
			case "uninstall":
				_, e := service.Call(ctx, "driver-uninstall", nil)
				return e
			}
		}
		if len(a) == 2 {
			switch a[0] {
			case "verify":
				if e := driver.Verify(a[1]); e != nil {
					return e
				}
				return printJSON(map[string]string{"verified": "1.3.0.0", "arch": "amd64"})
			case "install":
				dir, e := filepath.Abs(a[1])
				if e != nil {
					return e
				}
				return service.InstallDriver(ctx, dir)
			}
		}
	case "processes", "apps":
		if len(a) != 0 {
			break
		}
		var list []apps.Entry
		if cmd == "processes" {
			list, e = apps.Processes()
		} else {
			list, e = apps.Installed()
		}
		if e != nil {
			return e
		}
		return printJSON(list)
	case "interfaces", "detect", "status", "diagnostics", "rules":
		if len(a) != 0 {
			break
		}
		if cmd == "interfaces" {
			return report(ctx, cmd, config.Default())
		}
		p, e := store.Load()
		if e != nil {
			if cmd == "rules" {
				return e
			}
			fmt.Fprintln(os.Stderr, e)
			p = config.Default()
		}
		if cmd == "rules" {
			return printJSON(p)
		}
		return report(ctx, cmd, p)
	case "add", "remove":
		if len(a) != 1 {
			break
		}
		return store.Update(func(p *config.Profile) error {
			if cmd == "add" {
				return p.Add(a[0])
			}
			return p.Remove(a[0])
		})
	case "rule":
		if len(a) != 2 || (a[1] != "on" && a[1] != "off") {
			break
		}
		return store.Update(func(p *config.Profile) error {
			for i, r := range p.Applications {
				if r.ID == a[0] {
					p.Applications[i].Enabled = a[1] == "on"
					return nil
				}
			}
			return errors.New("правило не найдено")
		})
	case "adapters":
		if len(a) != 2 {
			break
		}
		return store.Update(func(p *config.Profile) error {
			val := func(s string) string {
				if s == "auto" {
					return ""
				}
				return s
			}
			p.Network = network.Selection{VPN: val(a[0]), Physical: val(a[1])}
			return nil
		})
	case "enable", "disable", "reset":
		var profile *config.Profile
		if cmd == "enable" {
			var p config.Profile
			switch {
			case len(a) == 0:
				p, e = store.Load()
			case len(a) == 2 && a[0] == "--only":
				p = config.Default()
				e = p.Add(a[1])
			default:
				return errors.New(usage)
			}
			if e != nil {
				return e
			}
			profile = &p
		} else if len(a) != 0 {
			break
		}
		state, e := service.Call(ctx, cmd, profile)
		if e != nil {
			return e
		}
		return printJSON(state)
	}
	return errors.New(usage)
}
func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	if e := run(ctx, os.Args[1:]); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
