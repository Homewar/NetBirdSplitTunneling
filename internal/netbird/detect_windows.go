package netbird

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"net/netip"
	"netbird-split/internal/system"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type Status struct {
	Installed                                bool
	Executable, Version, Service, Connection string
	IPv4, IPv6                               netip.Addr
	ExitPeer4, ExitPeer6                     string `json:",omitempty"`
	Error                                    string `json:",omitempty"`
}
type output struct {
	CliVersion, DaemonStatus, NetbirdIP, NetbirdIPv6 string
	Peers                                            struct {
		Details []struct {
			Status, PublicKey string
			Networks          []string
		}
	}
}

func address(s string) netip.Addr {
	if p, e := netip.ParsePrefix(s); e == nil {
		return p.Addr()
	}
	a, _ := netip.ParseAddr(s)
	return a
}
func decode(data []byte, s *Status) error {
	var out output
	if err := json.Unmarshal(data, &out); err != nil {
		return err
	}
	if out.DaemonStatus == "" {
		return errors.New("netbird status: отсутствует daemonStatus")
	}
	s.Version = out.CliVersion
	s.Connection = out.DaemonStatus
	s.IPv4 = address(out.NetbirdIP)
	s.IPv6 = address(out.NetbirdIPv6)
	for _, p := range out.Peers.Details {
		s.peer(p.Status, p.PublicKey, p.Networks)
	}
	return nil
}
func (s *Status) peer(state, key string, networks []string) {
	if state != "Connected" || key == "" {
		return
	}
	for _, prefix := range networks {
		var dest *string
		switch prefix {
		case "0.0.0.0/0":
			dest = &s.ExitPeer4
		case "::/0":
			dest = &s.ExitPeer6
		default:
			continue
		}
		id := fmt.Sprintf("%x", sha256.Sum256([]byte(key)))
		if *dest != "" && *dest != id {
			*dest = "ambiguous"
		} else {
			*dest = id
		}
	}
}
func Detect(ctx context.Context) Status {
	var s Status
	state, command, e := system.Service("Netbird")
	if e != nil {
		s.Error = e.Error()
		return s
	}
	s.Service = system.StateName(state)
	if state != 0 {
		s.Installed = true
		args, err := windows.DecomposeCommandLine(command)
		if err != nil || len(args) == 0 {
			s.Error = "неверный ImagePath службы NetBird"
			return s
		}
		s.Executable = args[0]
	} else {
		dir, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
		if err != nil {
			s.Error = err.Error()
			return s
		}
		s.Executable = filepath.Join(dir, "NetBird", "netbird.exe")
	}
	if !filepath.IsAbs(s.Executable) || !strings.EqualFold(filepath.Base(s.Executable), "netbird.exe") {
		s.Error = "неизвестный путь службы NetBird"
		return s
	}
	if _, err := os.Stat(s.Executable); err != nil {
		if !errors.Is(err, os.ErrNotExist) || s.Installed {
			s.Error = err.Error()
		}
		return s
	}
	s.Installed = true
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	data, err := cliOutput(ctx, s.Executable, "status", "--json")
	if err == nil {
		err = decode(data, &s)
	}
	if err != nil {
		s.Error = err.Error()
		if v, e := cliOutput(ctx, s.Executable, "version"); e == nil {
			s.Version = strings.TrimSpace(string(v))
		}
	}
	return s
}

func cliOutput(ctx context.Context, path string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	return cmd.Output()
}
