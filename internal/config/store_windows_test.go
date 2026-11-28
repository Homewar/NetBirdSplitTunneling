package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func executable(t *testing.T) string {
	t.Helper()
	s, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(s)
	if e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(t.TempDir(), "Тест проба.exe")
	if e = os.WriteFile(p, b, 0600); e != nil {
		t.Fatal(e)
	}
	return p
}
func TestRuleRoundTrip(t *testing.T) {
	store := Store{t.TempDir()}
	exe := executable(t)
	if e := store.Update(func(p *Profile) error { return p.Add(exe) }); e != nil {
		t.Fatal(e)
	}
	if e := store.Update(func(p *Profile) error { return p.Add(exe) }); e == nil {
		t.Fatal("duplicate accepted")
	}
	p, e := store.Load()
	if e != nil || len(p.Applications) != 1 {
		t.Fatal(p, e)
	}
	if e = os.Remove(exe); e != nil {
		t.Fatal(e)
	}
	if _, e = p.Paths(); e == nil {
		t.Fatal("missing EXE accepted")
	}
	if e = store.Update(func(p *Profile) error { return p.Remove(exe) }); e != nil {
		t.Fatal(e)
	}
	p, e = store.Load()
	if e != nil || len(p.Applications) != 0 {
		t.Fatal(p, e)
	}
	if e = os.WriteFile(filepath.Join(store.Dir, "rules.json"), []byte("{"), 0600); e != nil {
		t.Fatal(e)
	}
	p, e = store.Load()
	if e != nil || len(p.Applications) != 1 {
		t.Fatal("backup", p, e)
	}
}
func TestMigrateAndRefuseFuture(t *testing.T) {
	store := Store{t.TempDir()}
	file := filepath.Join(store.Dir, "rules.json")
	v1 := `{"version":1,"mode":"exclude","applications":[{"id":"a","name":"Tool","path":"C:\\Tool.exe","enabled":true,"includeChildren":true}]}`
	if e := os.WriteFile(file, []byte(v1), 0600); e != nil {
		t.Fatal(e)
	}
	p, e := store.Load()
	if e != nil || p.Version != 2 || p.Applications[0].Mode != "exclude" {
		t.Fatal(p, e)
	}
	if e = store.Update(func(*Profile) error { return nil }); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(file + ".bak")
	if e != nil || string(b) != v1 {
		t.Fatal(string(b), e)
	}
	if e = os.WriteFile(file, []byte(`{"version":99}`), 0600); e != nil {
		t.Fatal(e)
	}
	if e = store.Update(func(*Profile) error { return nil }); !errors.Is(e, errVersion) {
		t.Fatal(e)
	}
}
func TestConcurrentWriters(t *testing.T) {
	store := Store{t.TempDir()}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- store.Update(func(p *Profile) error {
				p.Applications = append(p.Applications, Rule{ID: fmt.Sprint(i), Name: "tool", Path: fmt.Sprintf(`C:\Tools\p%d.exe`, i), IncludeChildren: true, Mode: "exclude"})
				return nil
			})
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	p, e := store.Load()
	if e != nil || len(p.Applications) != 8 {
		t.Fatal(p, e)
	}
}
func TestUnsupportedProfile(t *testing.T) {
	p := Default()
	p.Mode = "include"
	if e := p.Validate(); e == nil {
		t.Fatal("include accepted")
	}
	p = Default()
	p.Applications = []Rule{{ID: "1", Path: `C:\Apps\app.exe`, IncludeChildren: true, Mode: "include"}}
	if e := p.Validate(); e == nil {
		t.Fatal("per-app include accepted")
	}
}
func TestSystemPaths(t *testing.T) {
	for _, s := range []string{`C:\Windows\System32\cmd.exe`, `\\host\share\app.exe`, "relative.exe"} {
		if _, e := Canonical(s); e == nil {
			t.Fatal(s)
		}
	}
}
