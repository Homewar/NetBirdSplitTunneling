package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestWindowsPowerShellJSON(t *testing.T) {
	want := map[string]string{"reason": "Беспроводная сеть", "path": `C:\Программы\Пример🚀.exe`}
	var out bytes.Buffer
	if err := writeJSON(&out, want); err != nil {
		t.Fatal(err)
	}
	for _, b := range out.Bytes() {
		if b >= 128 {
			t.Fatal("output depends on Windows code page")
		}
	}
	var got map[string]string
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("%s: got %q, want %q", k, got[k], v)
		}
	}
}
