package app

import (
	"os"
	"testing"
)

// An unlimited image cache writes, reads, and retains pictures beyond its finite entry threshold.
func TestArtDiskUnlimitedKeepsPictures(t *testing.T) {
	dir := t.TempDir()
	disk := &artDisk{dir: dir, limit: -1, size: -1}
	url := "https://example.com/cover.jpg"
	want := []byte("picture bytes")
	disk.write(url, want)

	path := disk.path(dir, url)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("unlimited cache did not write the picture: %v", err)
	}
	disk.SetLimit(-1)
	got, ok := disk.read(url)
	if !ok || string(got) != string(want) {
		t.Fatalf("unlimited cache read %q, want %q", got, want)
	}
}

// Cache settings convert the unlimited sentinel to a negative byte limit and finite choices to bytes.
func TestCacheLimitBytes(t *testing.T) {
	for _, test := range []struct {
		mb   int
		want int64
	}{{0, 0}, {2048, 2048 << 20}, {cacheUnlimited, -1}} {
		if got := cacheLimitBytes(test.mb); got != test.want {
			t.Errorf("cacheLimitBytes(%d) = %d, want %d", test.mb, got, test.want)
		}
	}
}
