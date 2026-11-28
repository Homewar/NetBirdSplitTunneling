package system

import (
	"errors"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// Чтение SCM должно работать и у пользователя без повышения прав.
func Service(name string) (svc.State, string, error) {
	st, cfg, err := ServiceDetails(name)
	return st.State, cfg.BinaryPathName, err
}

func ServiceDetails(name string) (svc.Status, mgr.Config, error) {
	sc, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return svc.Status{}, mgr.Config{}, err
	}
	defer windows.CloseServiceHandle(sc)
	key, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return svc.Status{}, mgr.Config{}, err
	}
	h, err := windows.OpenService(sc, key, windows.SERVICE_QUERY_STATUS|windows.SERVICE_QUERY_CONFIG)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return svc.Status{}, mgr.Config{}, nil
	}
	if err != nil {
		return svc.Status{}, mgr.Config{}, err
	}
	s := mgr.Service{Handle: h}
	defer s.Close()
	st, err := s.Query()
	if err != nil {
		return svc.Status{}, mgr.Config{}, err
	}
	c, err := s.Config()
	return st, c, err
}
func StateName(s svc.State) string {
	names := map[svc.State]string{0: "absent", svc.Running: "running", svc.Stopped: "stopped", svc.StartPending: "starting", svc.StopPending: "stopping", svc.Paused: "paused"}
	if n, ok := names[s]; ok {
		return n
	}
	return "transition"
}
