//go:build desktop

package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"netbird-split/internal/config"
	"netbird-split/internal/service"
)

const desktopName = "nbst-desktop.exe"
const profileLimit = 1 << 20

// SHELLEXECUTEINFOW, только Windows x64.
type shellExecuteInfo struct {
	size, mask            uint32
	hwnd                  windows.Handle
	verb, file, args, dir *uint16
	show                  int32
	instance              windows.Handle
	idList, class         uintptr
	classKey              windows.Handle
	hotKey                uint32
	icon, process         windows.Handle
}

var shellExecuteEx = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

func changeSession(ctx context.Context, command string, profile *config.Profile) error {
	if windows.GetCurrentProcessToken().IsElevated() {
		ctx, cancel := context.WithTimeout(ctx, 75*time.Second)
		defer cancel()
		_, e := service.Call(ctx, command, profile)
		return e
	}
	pf, e := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if e != nil {
		return e
	}
	dir := filepath.Join(pf, "NetBirdSplitTunnel")
	exe := filepath.Join(dir, desktopName)
	if _, e = os.Stat(exe); e != nil {
		return errors.New("установите компонент рабочего стола в Program Files командой service.ps1 InstallDesktop")
	}
	args := "--control " + command
	if profile != nil {
		f, e := os.CreateTemp("", "nbst-profile-*.json")
		if e != nil {
			return e
		}
		defer os.Remove(f.Name())
		if e = errors.Join(json.NewEncoder(f).Encode(profile), f.Close()); e != nil {
			return e
		}
		args += " " + syscall.EscapeArg(f.Name())
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	path, _ := windows.UTF16PtrFromString(exe)
	working, _ := windows.UTF16PtrFromString(dir)
	params, e := windows.UTF16PtrFromString(args)
	if e != nil {
		return e
	}
	info := shellExecuteInfo{mask: 0x00000040 | 0x00000400, verb: verb, file: path, args: params, dir: working, show: windows.SW_SHOWNORMAL}
	info.size = uint32(unsafe.Sizeof(info))
	ok, _, winErr := shellExecuteEx.Call(uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		if errors.Is(winErr, windows.ERROR_CANCELLED) {
			return errors.New("подтверждение UAC отменено")
		}
		if winErr == syscall.Errno(0) {
			return errors.New("не удалось открыть запрос UAC")
		}
		return winErr
	}
	if info.process == 0 {
		return errors.New("Windows не вернула дескриптор процесса")
	}
	defer windows.CloseHandle(info.process)
	if _, e = windows.WaitForSingleObject(info.process, windows.INFINITE); e != nil {
		return e
	}
	var code uint32
	if e = windows.GetExitCodeProcess(info.process, &code); e != nil {
		return e
	}
	if code != 0 {
		return errors.New("служба отклонила команду. Проверьте сообщение Windows и раздел «Диагностика»")
	}
	return nil
}

func runElevated(args []string) error {
	if !windows.GetCurrentProcessToken().IsElevated() || len(args) < 2 || args[0] != "--control" {
		return errors.New("управление службой требует повышение прав")
	}
	var profile *config.Profile
	switch args[1] {
	case "enable":
		if len(args) != 3 || !filepath.IsAbs(args[2]) {
			return errors.New("требуется снимок профиля")
		}
		f, e := os.Open(args[2])
		if e != nil {
			return e
		}
		defer f.Close()
		b, e := io.ReadAll(io.LimitReader(f, profileLimit+1))
		if e != nil {
			return e
		}
		if len(b) > profileLimit {
			return errors.New("снимок профиля слишком большой")
		}
		profile = new(config.Profile)
		if e = json.Unmarshal(b, profile); e != nil {
			return e
		}
	case "disable", "reset":
		if len(args) != 2 {
			return errors.New("лишние аргументы")
		}
	default:
		return errors.New("неизвестная команда")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	_, e := service.Call(ctx, args[1], profile)
	return e
}
