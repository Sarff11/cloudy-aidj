package plugin

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// What a plugin keeps, once broken, has a copy before it is written over.
func TestBrokenSettingsAreKept(t *testing.T) {
	dir, data := write(t, `{"id": "kept", "name": "Kept", "main": "index.js"}`, `export function search() { return [] }`)
	p, err := Load(dir, data, Host{})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(p.data, "settings.json")
	err = p.keepSetting("quality", "lossless")
	p.Close()
	const half = `{"quality": "lossl`
	if err := errors.Join(err, os.WriteFile(path, []byte(half), 0o600)); err != nil {
		t.Fatal(err)
	}
	if p, err = Load(dir, data, Host{}); err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err := p.keepSetting("signIn", "web"); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path + ".bad"); err != nil || string(b) != half {
		t.Fatalf("kept %q, %v", b, err)
	}
}
