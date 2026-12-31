package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// hold opens path for this handle alone, as some scanners and backups do.
func hold(t *testing.T, path string) (release func()) {
	t.Helper()
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return func() { windows.CloseHandle(h) }
}

// A file held a moment by another program is read once it is let go of.
func TestReadWaitsForFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := WriteJSON(path, 7); err != nil {
		t.Fatal(err)
	}
	release := hold(t, path)
	if _, err := os.ReadFile(path); err == nil {
		release()
		t.Skip("a file held is read here all the same")
	}
	time.AfterFunc(50*time.Millisecond, release)
	var got int
	if err := ReadJSON(path, &got); err != nil || got != 7 {
		t.Fatalf("read %v, %v", got, err)
	}
}
