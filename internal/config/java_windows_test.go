package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func javaRuntime(t *testing.T) (console, windowed string) {
	t.Helper()
	root := t.TempDir()
	data, err := os.ReadFile(executable(t))
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "bin")
	if err = os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	console, windowed = filepath.Join(bin, "java.exe"), filepath.Join(bin, "javaw.exe")
	for _, path := range []string{console, windowed} {
		if err = os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err = os.WriteFile(filepath.Join(root, "release"), []byte(`JAVA_VERSION="25"`), 0600); err != nil {
		t.Fatal(err)
	}
	return console, windowed
}

func TestJavaRuleIncludesBothExecutables(t *testing.T) {
	console, windowed := javaRuntime(t)
	other, _ := javaRuntime(t)
	p := Default()
	for _, path := range []string{windowed, console, other} {
		if err := p.Add(path); err != nil {
			t.Fatal(err)
		}
	}
	if len(p.Applications) != 2 {
		t.Fatal(p.Applications)
	}
	paths, err := p.Paths()
	if err != nil || len(paths) != 4 || !strings.EqualFold(paths[0], windowed) || !strings.EqualFold(paths[1], console) {
		t.Fatal(paths, err)
	}
	p.Applications[0].Enabled = false
	paths, err = p.Paths()
	if err != nil || len(paths) != 2 || !strings.EqualFold(paths[0], other) {
		t.Fatal(paths, err)
	}
	if err := p.Remove(console); err != nil || len(p.Applications) != 1 {
		t.Fatal(p.Applications, err)
	}
}

func TestLoadMergesExistingJavaRules(t *testing.T) {
	console, windowed := javaRuntime(t)
	store := Store{t.TempDir()}
	p := Default()
	p.Applications = []Rule{
		{ID: "first", Name: "javaw.exe", Path: windowed, IncludeChildren: true, Mode: "exclude"},
		{ID: "second", Name: "java.exe", Path: console, IncludeChildren: true, Mode: "exclude", Enabled: true},
	}
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(store.Dir, "rules.json"), b, 0600); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load()
	if err != nil || len(got.Applications) != 1 || !got.Applications[0].Enabled || got.Applications[0].ID != "first" {
		t.Fatal(got.Applications, err)
	}
}
