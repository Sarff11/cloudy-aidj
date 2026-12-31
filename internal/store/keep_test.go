package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A file that did not parse has a copy beside it before it is written over;
// one that did, or was not there, has none.
func TestBrokenFileIsKept(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history.json")
	var got []int
	if err := ReadJSON(path, &got); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing file: %v", err)
	}
	if err := WriteJSON(path, []int{1, 2}); err != nil {
		t.Fatal(err)
	}
	if err := ReadJSON(path, &got); err != nil {
		t.Fatal(err)
	}
	if err := WriteJSON(path, []int{1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".bad"); !os.IsNotExist(err) {
		t.Fatalf("a good file set aside: %v", err)
	}
	if err := os.WriteFile(path, []byte("[1, 2, "), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ReadJSON(path, &got); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("broken file: %v", err)
	}
	for _, v := range [][]int{{4}, {4, 5}} { // the second write leaves the copy alone
		if err := WriteJSON(path, v); err != nil {
			t.Fatal(err)
		}
	}
	if b, err := os.ReadFile(path + ".bad"); err != nil || string(b) != "[1, 2, " {
		t.Fatalf("kept %q, %v", b, err)
	}
}

// One that cannot be read is not written over with what was made without it, nor
// is its older copy, until it was read.
func TestUnreadFileIsNotWritten(t *testing.T) {
	dir := t.TempDir()
	Use(dir, Report{Schema: 2, Files: map[string]FileMigration{}})
	t.Cleanup(func() { Use("", Report{}) })
	path := filepath.Join(dir, "history.json")
	if err := Save(path, []int{1, 2}, []int{1}); err != nil {
		t.Fatal(err)
	}
	dest := Path(path)
	if dest == path {
		t.Fatal("not a v2 file")
	}
	// A directory in its place is there, and is not read, on any system.
	if err := errors.Join(os.Rename(dest, dest+".away"), os.Mkdir(dest, 0o700)); err != nil {
		t.Fatal(err)
	}
	var got []int
	err := ReadJSON(dest, &got)
	if err == nil || errors.Is(err, ErrCorrupt) || errors.Is(err, os.ErrNotExist) {
		t.Fatalf("read a directory: %v", err)
	}
	if err := errors.Join(os.Remove(dest), os.Rename(dest+".away", dest)); err != nil {
		t.Fatal(err)
	}
	if err := Save(path, []int{9}, []int{9}); !errors.Is(err, ErrUnread) {
		t.Fatalf("saved: %v", err)
	}
	for p, want := range map[string]string{dest: "[1,2]", path: "[1]"} {
		if b, _ := os.ReadFile(p); string(b) != want {
			t.Errorf("%s holds %s, not %s", p, b, want)
		}
	}
	if err := ReadJSON(dest, &got); err != nil || len(got) != 2 {
		t.Fatalf("read %v, %v", got, err)
	}
	if err := Save(path, []int{1, 2, 3}, []int{1}); err != nil {
		t.Fatal(err)
	}
}
