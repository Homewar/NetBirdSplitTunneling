package driver

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	split "github.com/asciimoth/mullvad-split-tunnel-go"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
	"io"
	"netbird-split/internal/system"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unsafe"
)

const ServiceName = "NBSTSplitDriver"
const sysName = "mullvad-split-tunnel.sys"
const version = "1.3.0.0"

var hashes = map[string]string{
	sysName:                    "10cf25bbcfe51fd663a1fec88a98e9b858f3a579589bb2ec496b66e4fdd1b201",
	"mullvad-split-tunnel.inf": "3dd5905e5fb98d61a942a33e8c9a5ba07c3a2de1e4f319e1fec3e54df6591608",
	"mullvad-split-tunnel.cat": "c599926a0327d7ae06b534f4cd039db30392e1897bb9d03e4fec3631744a4e6d",
}

func verifyFile(path, want string, signature bool) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return err
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != want {
		return fmt.Errorf("SHA-256 не совпал: %s", path)
	}
	if !signature {
		return nil
	}
	name, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return e
	}
	fi := windows.WinTrustFileInfo{FilePath: name}
	fi.Size = uint32(unsafe.Sizeof(fi))
	d := windows.WinTrustData{UIChoice: windows.WTD_UI_NONE, RevocationChecks: windows.WTD_REVOKE_WHOLECHAIN, UnionChoice: windows.WTD_CHOICE_FILE, StateAction: windows.WTD_STATEACTION_VERIFY, FileOrCatalogOrBlobOrSgnrOrCert: unsafe.Pointer(&fi)}
	d.Size = uint32(unsafe.Sizeof(d))
	e = windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, &d)
	d.StateAction = windows.WTD_STATEACTION_CLOSE
	return errors.Join(e, windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, &d))
}
func Verify(dir string) error {
	if runtime.GOARCH != "amd64" {
		return errors.New("пакет зафиксирован только для Windows x64")
	}
	for n, h := range hashes {
		if e := verifyFile(filepath.Join(dir, n), h, !strings.HasSuffix(n, ".inf")); e != nil {
			return fmt.Errorf("%s: %w", n, e)
		}
	}
	return nil
}
func sysPath() (string, error) {
	d, e := windows.GetSystemDirectory()
	return filepath.Join(d, "drivers", "NBSTSplitDriver.sys"), e
}

// SCM добавляет префикс NT к абсолютному пути образа kernel service.
// Для операций с файлом возвращаем только заранее известный Win32-путь.
func registeredImage(path, expected string) (string, error) {
	if strings.EqualFold(strings.TrimPrefix(path, `\??\`), expected) {
		return expected, nil
	}
	return "", fmt.Errorf("неожиданный путь службы драйвера: %q", path)
}
func conflict() error {
	for _, name := range []string{"mullvad-split-tunnel", "MullvadVPN"} {
		s, _, e := system.Service(name)
		if e != nil {
			return e
		}
		if s != 0 {
			return fmt.Errorf("обнаружена сторонняя служба %s", name)
		}
	}
	const amnezia = "AmneziaVPNSplitTunnel"
	state, _, err := system.Service(amnezia)
	if err != nil {
		return err
	}
	if state != 0 && state != svc.Stopped {
		return fmt.Errorf("служба %s использует то же устройство Mullvad (%s)", amnezia, system.StateName(state))
	}
	return nil
}

type Info struct {
	Service, Image, VerifiedVersion string
	SCMImage                        string `json:",omitempty"`
	Win32ExitCode                   uint32 `json:",omitempty"`
	DeviceTarget                    string `json:",omitempty"`
	OwnershipJournal                bool
	Conflict, Error                 string `json:",omitempty"`
}

func Inspect() Info {
	var i Info
	ok, err := HasJournal()
	if err != nil {
		i.Error = err.Error()
		return i
	}
	i.OwnershipJournal = ok
	if e := conflict(); e != nil {
		i.Conflict = e.Error()
	}
	st, cfg, e := system.ServiceDetails(ServiceName)
	i.Service, i.SCMImage = system.StateName(st.State), cfg.BinaryPathName
	i.Win32ExitCode = st.Win32ExitCode
	if e != nil {
		i.Error = e.Error()
		return i
	}
	if st.State != svc.Running {
		i.DeviceTarget = deviceTarget()
		if i.DeviceTarget != "" && i.Conflict == "" {
			i.Conflict = fmt.Sprintf("имя устройства %s уже занято (%s), собственный драйвер не запущен", split.DevicePath, i.DeviceTarget)
		}
	}
	if st.State != 0 {
		i.Image, e = verifyRegistration(cfg)
		if e == nil {
			e = verifyFile(i.Image, hashes[sysName], true)
		}
		if e != nil {
			i.Error = e.Error()
		} else {
			i.VerifiedVersion = version
		}
	}
	return i
}

func verifyRegistration(cfg mgr.Config) (string, error) {
	if cfg.ServiceType != windows.SERVICE_KERNEL_DRIVER || cfg.StartType != mgr.StartManual {
		return "", errors.New("ожидалась служба драйвера ядра с запуском по требованию")
	}
	expected, e := sysPath()
	if e != nil {
		return "", e
	}
	return registeredImage(cfg.BinaryPathName, expected)
}

func deviceTarget() string {
	name, _ := windows.UTF16PtrFromString(strings.TrimPrefix(split.DevicePath, `\\.\`))
	var buf [1024]uint16
	if _, err := windows.QueryDosDevice(name, &buf[0], uint32(len(buf))); err != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:])
}

func driverStartError(err error) error {
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		if target := deviceTarget(); target != "" {
			return fmt.Errorf("SCM не запустил драйвер (183): имя устройства %s уже видно как %s: %w", split.DevicePath, target, err)
		}
		return fmt.Errorf("SCM не запустил драйвер (183): возможен конфликт имени объекта драйвера; проверьте журнал System: %w", err)
	}
	return fmt.Errorf("SCM не запустил драйвер: %w", err)
}
func copyNew(src, dst string) (err error) {
	f, e := os.Open(src)
	if e != nil {
		return e
	}
	defer f.Close()
	out, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = io.Copy(out, f)
	err = errors.Join(e, out.Close())
	if err != nil {
		return errors.Join(err, os.Remove(dst))
	}
	return nil
}
func Install(ctx context.Context, dir string) (err error) {
	vol := filepath.VolumeName(dir)
	if !filepath.IsAbs(dir) || len(vol) != 2 || vol[1] != ':' {
		return errors.New("требуется локальный каталог пакета")
	}
	root, err := windows.UTF16PtrFromString(vol + `\`)
	if err != nil || windows.GetDriveType(root) != windows.DRIVE_FIXED {
		return errors.New("каталог пакета должен находиться на фиксированном томе")
	}
	if err = conflict(); err != nil {
		return err
	}
	if err = Verify(dir); err != nil {
		return err
	}
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	dst, err := sysPath()
	if err != nil {
		return err
	}
	st, cfg, e := system.ServiceDetails(ServiceName)
	if e != nil {
		return e
	}
	if st.State != 0 {
		path, e := verifyRegistration(cfg)
		if e == nil {
			e = verifyFile(path, hashes[sysName], true)
		}
		if e != nil {
			return fmt.Errorf("существующая регистрация драйвера не прошла проверку: %w", e)
		}
		return nil
	}
	// Установка читает проверенные байты из каталога с системными ACL.
	tmp, err := os.MkdirTemp(filepath.Dir(dst), "NBST-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	for n := range hashes {
		if err = copyNew(filepath.Join(dir, n), filepath.Join(tmp, n)); err != nil {
			return err
		}
	}
	if err = Verify(tmp); err != nil {
		return err
	}
	sysDir, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	if out, e := exec.CommandContext(ctx, filepath.Join(sysDir, "pnputil.exe"), "/add-driver", filepath.Join(tmp, "mullvad-split-tunnel.inf")).CombinedOutput(); e != nil {
		return fmt.Errorf("Driver Store: %s: %w", out, e)
	}
	if err = copyNew(filepath.Join(tmp, sysName), dst); err != nil {
		return err
	}
	s, e := m.CreateService(ServiceName, dst, mgr.Config{ServiceType: windows.SERVICE_KERNEL_DRIVER, StartType: mgr.StartManual, DisplayName: "NetBird Split Tunnel PoC driver", ErrorControl: mgr.ErrorNormal})
	if e != nil {
		return errors.Join(e, os.Remove(dst))
	}
	return s.Close()
}
func Uninstall() error {
	i := Inspect()
	if i.Error != "" || i.Conflict != "" || i.Service != "stopped" || i.VerifiedVersion == "" {
		return fmt.Errorf("удаление требует проверенную остановленную собственную службу: %+v", i)
	}
	if ok, e := HasJournal(); e != nil || ok {
		return errors.Join(errors.New("сначала выполните reset"), e)
	}
	m, e := mgr.Connect()
	if e != nil {
		return e
	}
	defer m.Disconnect()
	s, e := m.OpenService(ServiceName)
	if e != nil {
		return e
	}
	defer s.Close()
	if e = s.Delete(); e != nil {
		return e
	}
	return os.Remove(i.Image)
}
func startDriver(ctx context.Context) error {
	i := Inspect()
	if i.Error != "" || i.Conflict != "" || i.VerifiedVersion == "" {
		return fmt.Errorf("драйвер недоступен: %+v", i)
	}
	if i.Service == "running" {
		return nil
	}
	if i.Service != "stopped" {
		return errors.New("переходное состояние драйвера")
	}
	m, e := mgr.Connect()
	if e != nil {
		return e
	}
	defer m.Disconnect()
	s, e := m.OpenService(ServiceName)
	if e != nil {
		return e
	}
	defer s.Close()
	if e = s.Start(); e != nil {
		return driverStartError(e)
	}
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		st, e := s.Query()
		if e != nil {
			return e
		}
		if st.State == svc.Running {
			return nil
		}
		if st.State != svc.StartPending {
			if st.Win32ExitCode == 0 {
				return fmt.Errorf("драйвер перешёл в состояние %s", system.StateName(st.State))
			}
			return driverStartError(windows.Errno(st.Win32ExitCode))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
