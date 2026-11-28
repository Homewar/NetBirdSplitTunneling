package config

import (
	"crypto/rand"
	"debug/pe"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"netbird-split/internal/network"
	"os"
	"path/filepath"
	"strings"
)

type Rule struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Path            string `json:"path"`
	Enabled         bool   `json:"enabled"`
	IncludeChildren bool   `json:"includeChildren"`
	Mode            string `json:"mode"`
}
type Profile struct {
	Version      int               `json:"version"`
	Mode         string            `json:"mode"`
	Network      network.Selection `json:"network"`
	Applications []Rule            `json:"applications"`
}

func Default() Profile { return Profile{Version: 2, Mode: "exclude", Applications: []Rule{}} }
func local(p string) bool {
	v := filepath.VolumeName(p)
	return len(v) == 2 && v[1] == ':' && filepath.IsAbs(p) && !strings.ContainsAny(p[len(v):], ":*?\"")
}
func Canonical(path string) (string, error) {
	if !local(path) || !strings.EqualFold(filepath.Ext(path), ".exe") {
		return "", errors.New("требуется абсолютный локальный путь к EXE")
	}
	path, err := filepath.EvalSymlinks(filepath.Clean(path))
	if err != nil {
		return "", err
	}
	if !local(path) {
		return "", errors.New("сетевые тома не поддерживаются")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	buf := make([]uint16, 32768)
	n, err := windows.GetFinalPathNameByHandle(windows.Handle(f.Fd()), &buf[0], uint32(len(buf)), 0)
	if err != nil {
		return "", err
	}
	if n >= uint32(len(buf)) {
		return "", errors.New("слишком длинный путь")
	}
	path = strings.TrimPrefix(windows.UTF16ToString(buf[:n]), `\\?\`)
	if !local(path) || !strings.EqualFold(filepath.Ext(path), ".exe") {
		return "", errors.New("том или конечный путь EXE не поддерживается")
	}
	root, _ := windows.UTF16PtrFromString(filepath.VolumeName(path) + `\`)
	if windows.GetDriveType(root) != windows.DRIVE_FIXED {
		return "", errors.New("поддерживается локальный фиксированный том")
	}
	sys, err := windows.GetWindowsDirectory()
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(sys, path)
	if err == nil && rel != ".." && !strings.HasPrefix(rel, `..\`) {
		return "", errors.New("системный EXE запрещён")
	}
	for _, n := range []string{"netbird.exe", "netbird-ui.exe", "nbst.exe", "nbst-service.exe", "mullvad-daemon.exe"} {
		if strings.EqualFold(filepath.Base(path), n) {
			return "", fmt.Errorf("управляющий компонент %s", n)
		}
	}
	var i windows.ByHandleFileInformation
	if err = windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &i); err != nil {
		return "", err
	}
	if i.NumberOfLinks != 1 {
		return "", errors.New("EXE с несколькими жёсткими ссылками не поддерживается")
	}
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	own, e := os.Stat(self)
	info, e2 := f.Stat()
	if e != nil || e2 != nil {
		return "", errors.Join(e, e2)
	}
	if os.SameFile(own, info) {
		return "", errors.New("управляющий процесс запрещён")
	}
	image, err := pe.NewFile(f)
	if err != nil {
		return "", err
	}
	defer image.Close()
	if image.Characteristics&pe.IMAGE_FILE_EXECUTABLE_IMAGE == 0 || image.Characteristics&pe.IMAGE_FILE_DLL != 0 {
		return "", errors.New("файл не является исполняемым образом")
	}
	return path, nil
}
func (p *Profile) Add(path string) error {
	path, err := Canonical(path)
	if err != nil {
		return err
	}
	companion := javaCompanion(path)
	for _, r := range p.Applications {
		if strings.EqualFold(r.Path, path) {
			return errors.New("правило уже существует")
		}
		if companion != "" && strings.EqualFold(r.Path, companion) {
			return nil // Обе точки входа принадлежат одному правилу Java.
		}
	}
	var b [16]byte
	if _, err = rand.Read(b[:]); err != nil {
		return err
	}
	name := filepath.Base(path)
	if companion != "" {
		name = javaRuleName
	}
	p.Applications = append(p.Applications, Rule{ID: fmt.Sprintf("%x", b), Name: name, Path: path, Enabled: true, IncludeChildren: true, Mode: "exclude"})
	return nil
}
func (p *Profile) Remove(path string) error {
	clean := filepath.Clean(path)
	if real, err := filepath.EvalSymlinks(clean); err == nil {
		clean = real
	}
	for i, r := range p.Applications {
		if strings.EqualFold(clean, r.Path) || strings.EqualFold(path, r.ID) || strings.EqualFold(clean, javaCompanion(r.Path)) {
			p.Applications = append(p.Applications[:i], p.Applications[i+1:]...)
			return nil
		}
	}
	return errors.New("правило не найдено")
}
func (p Profile) Paths() ([]string, error) {
	var paths []string
	seen := make(map[string]bool)
	for _, r := range p.Applications {
		if r.Enabled {
			path, err := Canonical(r.Path)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", r.Name, err)
			}
			executables, err := rulePaths(path)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", r.Name, err)
			}
			for _, exe := range executables {
				key := strings.ToLower(exe)
				if !seen[key] {
					seen[key] = true
					paths = append(paths, exe)
				}
			}
		}
	}
	if len(paths) == 0 {
		return nil, errors.New("список активных правил пуст")
	}
	return paths, nil
}
func (p Profile) Validate() error {
	if p.Version != 2 || p.Mode != "exclude" {
		return errors.New("версия профиля или режим не поддерживается")
	}
	for _, guid := range []string{p.Network.VPN, p.Network.Physical} {
		if guid != "" {
			if _, err := windows.GUIDFromString(guid); err != nil {
				return err
			}
		}
	}
	ids, paths := map[string]bool{}, map[string]bool{}
	if len(p.Applications) > 256 {
		return errors.New("максимум 256 правил")
	}
	for _, r := range p.Applications {
		path := strings.ToLower(filepath.Clean(r.Path))
		if r.Mode != "exclude" || !local(r.Path) || !strings.EqualFold(filepath.Ext(path), ".exe") || r.ID == "" || ids[r.ID] || paths[path] || !r.IncludeChildren {
			return errors.New("недопустимое или повторное правило")
		}
		ids[r.ID], paths[path] = true, true
	}
	return nil
}
