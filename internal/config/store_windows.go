package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"log/slog"
	"os"
	"path/filepath"
)

type Store struct{ Dir string }

func UserStore() (Store, error) {
	d, e := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	return Store{filepath.Join(d, "NetBirdSplitTunnel")}, e
}

var errVersion = errors.New("неподдерживаемая версия конфигурации")

func read(path string) (Profile, []byte, error) {
	b, e := os.ReadFile(path)
	if e != nil {
		return Profile{}, nil, e
	}
	var p Profile
	if e = json.Unmarshal(b, &p); e != nil {
		return p, nil, e
	}
	switch p.Version {
	case 1:
		for i := range p.Applications {
			p.Applications[i].Mode = p.Mode
		}
		p.Version = 2
	case 2:
	default:
		return p, nil, fmt.Errorf("%w: %d", errVersion, p.Version)
	}
	if e = p.Validate(); e != nil {
		return p, nil, fmt.Errorf("%w: %v", errVersion, e)
	}
	p.mergeJavaRules()
	return p, b, nil
}
func (s Store) load() (Profile, []byte, error) {
	path := filepath.Join(s.Dir, "rules.json")
	p, b, e := read(path)
	if e == nil || errors.Is(e, errVersion) {
		return p, b, e
	}
	backup, bb, be := read(path + ".bak")
	if be == nil {
		slog.Warn("профиль прочитан из резервной копии", "ошибка", e)
		return backup, bb, nil
	}
	if os.IsNotExist(e) && os.IsNotExist(be) {
		return Default(), nil, nil
	}
	return Profile{}, nil, errors.Join(e, be)
}
func (s Store) Load() (Profile, error) { p, _, e := s.load(); return p, e }
func replace(path string, b []byte) (err error) {
	f, e := os.CreateTemp(filepath.Dir(path), ".rules-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	if err = errors.Join(e, f.Close()); err != nil {
		return err
	}
	src, _ := windows.UTF16PtrFromString(f.Name())
	dst, _ := windows.UTF16PtrFromString(path)
	return windows.MoveFileEx(src, dst, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
func (s Store) Update(change func(*Profile) error) error {
	if err := os.MkdirAll(s.Dir, 0700); err != nil {
		return err
	}
	f, e := os.OpenFile(filepath.Join(s.Dir, "rules.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	var ov windows.Overlapped
	if e = windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, &ov); e != nil {
		return e
	}
	p, old, e := s.load()
	if e != nil {
		return e
	}
	if e = change(&p); e != nil {
		return e
	}
	if e = p.Validate(); e != nil {
		return e
	}
	b, e := json.MarshalIndent(p, "", "  ")
	if e != nil {
		return e
	}
	path := filepath.Join(s.Dir, "rules.json")
	if old != nil {
		if e = replace(path+".bak", old); e != nil {
			return e
		}
	}
	return replace(path, b)
}
