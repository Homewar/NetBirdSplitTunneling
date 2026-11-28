package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
	"io"
	"net"
	"netbird-split/internal/config"
	"netbird-split/internal/driver"
	"time"
)

const Name = "NetBirdSplitTunnel"
const pipe = `\\.\pipe\ProtectedPrefix\Administrators\NetBirdSplitTunnel.v1`
const statusPipe = pipe + ".status"
const localACL = "D:P(D;;GA;;;NU)(A;;GA;;;SY)(A;;GA;;;BA)"

// Интерактивным пользователям разрешены данные канала без FILE_CREATE_PIPE_INSTANCE.
const statusACL = localACL + "(A;;0x12019b;;;IU)"

type request struct {
	Command    string
	Profile    *config.Profile `json:",omitempty"`
	PackageDir string          `json:",omitempty"`
}
type reply struct {
	State State
	Error string `json:",omitempty"`
}

func serverPID() (uint32, error) {
	sc, e := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if e != nil {
		return 0, e
	}
	defer windows.CloseServiceHandle(sc)
	name, _ := windows.UTF16PtrFromString(Name)
	h, e := windows.OpenService(sc, name, windows.SERVICE_QUERY_STATUS)
	if e != nil {
		return 0, e
	}
	s := mgr.Service{Handle: h}
	defer s.Close()
	st, e := s.Query()
	if e != nil {
		return 0, e
	}
	if st.State != svc.Running || st.ProcessId == 0 {
		return 0, errors.New("служба управления остановлена")
	}
	return st.ProcessId, nil
}
func Call(ctx context.Context, cmd string, p *config.Profile) (State, error) {
	return call(ctx, request{Command: cmd, Profile: p})
}
func InstallDriver(ctx context.Context, dir string) error {
	_, err := call(ctx, request{Command: "driver-install", PackageDir: dir})
	return err
}
func call(ctx context.Context, req request) (State, error) {
	pid, e := serverPID()
	if e != nil {
		return State{}, e
	}
	path := pipe
	if req.Command == "status" {
		path = statusPipe
	}
	conn, e := winio.DialPipeAccessImpLevel(ctx, path, windows.FILE_GENERIC_READ|windows.FILE_WRITE_DATA, winio.PipeImpLevelAnonymous)
	if e != nil {
		return State{}, e
	}
	defer conn.Close()
	fd, ok := conn.(interface{ Fd() uintptr })
	if !ok {
		return State{}, errors.New("нет дескриптора канала")
	}
	var actual uint32
	if e = windows.GetNamedPipeServerProcessId(windows.Handle(fd.Fd()), &actual); e != nil {
		return State{}, e
	}
	if actual != pid {
		return State{}, errors.New("владелец канала отличается от SCM")
	}
	if deadline, ok := ctx.Deadline(); ok {
		if e = conn.SetDeadline(deadline); e != nil {
			return State{}, e
		}
	}
	if e = json.NewEncoder(conn).Encode(req); e != nil {
		return State{}, e
	}
	var r reply
	if e = json.NewDecoder(io.LimitReader(conn, 1<<20)).Decode(&r); e != nil {
		return State{}, e
	}
	if r.Error != "" {
		return r.State, errors.New(r.Error)
	}
	return r.State, nil
}
func listen(name, acl string) (net.Listener, error) {
	return winio.ListenPipe(name, &winio.PipeConfig{SecurityDescriptor: acl})
}
func handle(ctx context.Context, m *Manager, conn net.Conn, readOnly bool) error {
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	if e := conn.SetDeadline(time.Now().Add(60 * time.Second)); e != nil {
		return e
	}
	var req request
	var e error
	decoder := json.NewDecoder(io.LimitReader(conn, 1<<20))
	decoder.DisallowUnknownFields()
	e = decoder.Decode(&req)
	if e == nil && readOnly && req.Command != "status" {
		e = windows.ERROR_ACCESS_DENIED
	}
	if e == nil {
		switch req.Command {
		case "enable":
			if req.Profile == nil {
				e = errors.New("нет профиля")
			} else {
				e = m.Enable(ctx, *req.Profile)
			}
		case "disable":
			e = m.Disable()
		case "reset":
			c, cancel := context.WithTimeout(ctx, 30*time.Second)
			e = m.Reset(c)
			cancel()
		case "status":
		case "driver-install":
			c, cancel := context.WithTimeout(ctx, 50*time.Second)
			e = driver.Install(c, req.PackageDir)
			cancel()
		case "driver-uninstall":
			e = driver.Uninstall()
		default:
			e = fmt.Errorf("неизвестная команда %q", req.Command)
		}
	}
	r := reply{State: m.Status()}
	if e != nil {
		r.Error = e.Error()
	}
	return json.NewEncoder(conn).Encode(r)
}
