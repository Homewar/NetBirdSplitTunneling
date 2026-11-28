package apps

import (
	"errors"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unsafe"
)

type Entry struct {
	Name, Path string
	PID        uint32 `json:",omitempty"`
}

func Processes() ([]Entry, error) {
	h, e := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if e != nil {
		return nil, e
	}
	defer windows.CloseHandle(h)
	var p windows.ProcessEntry32
	p.Size = uint32(unsafe.Sizeof(p))
	entries := []Entry{}
	for e = windows.Process32First(h, &p); e == nil; e = windows.Process32Next(h, &p) {
		item := Entry{Name: windows.UTF16ToString(p.ExeFile[:]), PID: p.ProcessID}
		proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, p.ProcessID)
		if err == nil {
			buf := make([]uint16, 32768)
			n := uint32(len(buf))
			if windows.QueryFullProcessImageName(proc, 0, &buf[0], &n) == nil {
				item.Path = windows.UTF16ToString(buf[:n])
			}
			windows.CloseHandle(proc)
		}
		entries = append(entries, item)
	}
	if !errors.Is(e, windows.ERROR_NO_MORE_FILES) {
		return nil, e
	}
	return entries, nil
}
func Installed() ([]Entry, error) {
	result := []Entry{}
	seen := map[string]bool{}
	for _, hive := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		for _, view := range []uint32{registry.WOW64_32KEY, registry.WOW64_64KEY} {
			k, e := registry.OpenKey(hive, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths`, registry.READ|view)
			if errors.Is(e, registry.ErrNotExist) {
				continue
			}
			if e != nil {
				return nil, e
			}
			names, e := k.ReadSubKeyNames(-1)
			if e != nil {
				k.Close()
				return nil, e
			}
			for _, n := range names {
				sub, e := registry.OpenKey(k, n, registry.QUERY_VALUE|view)
				if e != nil {
					continue
				}
				p, kind, e := sub.GetStringValue("")
				sub.Close()
				if e != nil {
					continue
				}
				if kind == registry.EXPAND_SZ {
					p, e = registry.ExpandString(p)
					if e != nil {
						continue
					}
				}
				p = strings.Trim(p, "\"")
				key := strings.ToLower(p)
				if seen[key] || !filepath.IsAbs(p) || !strings.EqualFold(filepath.Ext(p), ".exe") {
					continue
				}
				if info, e := os.Stat(p); e == nil && info.Mode().IsRegular() {
					result = append(result, Entry{Name: n, Path: p})
					seen[key] = true
				}
			}
			k.Close()
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Path < result[j].Path })
	return result, nil
}
