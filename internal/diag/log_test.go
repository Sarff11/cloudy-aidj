package diag

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Past its size, the log moves aside and starts again, keeping one before.
func TestDiagLogRotates(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(Open(dir))
	path := filepath.Join(dir, "cloudy.log")
	if Path() != path {
		t.Fatal(Path())
	}
	line := strings.Repeat("x", 1000)
	for range int(diag.max)/1000 + 10 {
		Note("%s", line)
	}
	old, err := os.Stat(path + ".1")
	if err != nil {
		t.Fatal(err)
	}
	cur, _ := os.Stat(path)
	if old.Size() <= diag.max || cur.Size() >= diag.max {
		t.Errorf("sizes after rotating: %d and %d", old.Size(), cur.Size())
	}
}

// The lines on memory go to a log of their own, which starts again sooner.
func TestPerfLogApart(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(Open(dir))
	line := strings.Repeat("x", 1000)
	for range int(perf.max)/1000 + 10 {
		Perf("%s", line)
	}
	if _, err := os.Stat(filepath.Join(dir, "perf.log.1")); err != nil {
		t.Error(err)
	}
	if st, err := os.Stat(filepath.Join(dir, "cloudy.log")); err != nil || st.Size() != 0 {
		t.Errorf("cloudy.log took lines on memory: %v %v", st, err)
	}
}
