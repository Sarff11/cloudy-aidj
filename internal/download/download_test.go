package download

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/nya-owo/cloudy/internal/music"
)

func testTrack() music.Track {
	return music.Track{
		Source:  "netease",
		ID:      "2652820720",
		Name:    "晴天",
		Artists: []music.Artist{{Name: "测试歌手"}},
		Album:   music.Album{Name: "叶惠美"},
	}
}

// stream is a source's download leave, as a function.
type stream func(id, level string) (*music.Stream, error)

func (f stream) Stream(_ context.Context, id, level string) (*music.Stream, error) {
	return f(id, level)
}

// A song arrives as a file named for it, with its bytes and size kept.
func TestFetchSavesSong(t *testing.T) {
	payload := append([]byte("ID3"), bytes.Repeat([]byte{0x55}, 4096)...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Referer") != "https://music.test/" {
			t.Errorf("referer %q", r.Header.Get("Referer"))
		}
		w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
		w.Write(payload)
	}))
	defer srv.Close()
	src := stream(func(id, level string) (*music.Stream, error) {
		return &music.Stream{URL: srv.URL + "/song.mp3", Type: "mp3", Quality: "exhigh", Size: int64(len(payload)), Headers: map[string]string{"Referer": "https://music.test/"}}, nil
	})
	dir := t.TempDir()
	var lastDone, lastTotal int64
	item, err := Fetch(context.Background(), src, testTrack(), "exhigh", dir, func(done, total int64) {
		lastDone, lastTotal = done, total
	})
	if err != nil {
		t.Fatal(err)
	}
	if item.Path != filepath.Join(dir, "测试歌手 - 晴天.mp3") {
		t.Fatalf("path %q", item.Path)
	}
	if item.Size != int64(len(payload)) || item.Level != "exhigh" {
		t.Fatalf("item %+v", item)
	}
	b, err := os.ReadFile(item.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b, payload) {
		t.Error("the file is not what was served")
	}
	// Others on the computer can read it: WriteTags keeps that.
	if info, err := os.Stat(item.Path); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o644 {
		t.Errorf("the song's file is %v, %v", info.Mode(), err)
	}
	if lastDone != int64(len(payload)) || lastTotal != int64(len(payload)) {
		t.Errorf("progress %d / %d", lastDone, lastTotal)
	}
}

// A lossless stream is kept as FLAC, under that extension.
func TestFetchSavesFLAC(t *testing.T) {
	payload := append([]byte("fLaC"), bytes.Repeat([]byte{0x77}, 2048)...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(payload)
	}))
	defer srv.Close()
	src := stream(func(id, level string) (*music.Stream, error) {
		return &music.Stream{URL: srv.URL + "/song.flac", Type: "flac", Quality: "lossless", Size: int64(len(payload))}, nil
	})
	item, err := Fetch(context.Background(), src, testTrack(), "lossless", t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(item.Path, ".flac") || item.Level != "lossless" {
		t.Fatalf("item %+v", item)
	}
	b, err := os.ReadFile(item.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b, payload) {
		t.Error("the FLAC is not what was served")
	}
}

// A second song of the same name does not write over the first.
func TestFetchKeepsBothOfTheSameName(t *testing.T) {
	payload := append([]byte("ID3"), bytes.Repeat([]byte{0x66}, 128)...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(payload)
	}))
	defer srv.Close()
	src := stream(func(id, level string) (*music.Stream, error) {
		return &music.Stream{URL: srv.URL + "/song.mp3", Type: "mp3", Quality: "exhigh"}, nil
	})
	dir := t.TempDir()
	first, err := Fetch(context.Background(), src, testTrack(), "exhigh", dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Fetch(context.Background(), src, testTrack(), "exhigh", dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if first.Path == second.Path || !strings.Contains(second.Path, " (2).mp3") {
		t.Fatalf("paths %q and %q", first.Path, second.Path)
	}
	for _, path := range []string{first.Path, second.Path} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s: %v", path, err)
		}
	}
}

// A page served where the song should be is not kept as a song.
func TestFetchRejectsWhatIsNotAudio(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<!doctype html><title>not a song</title>"))
	}))
	defer srv.Close()
	src := stream(func(id, level string) (*music.Stream, error) {
		return &music.Stream{URL: srv.URL + "/song.mp3", Type: "mp3", Quality: "exhigh"}, nil
	})
	dir := t.TempDir()
	if _, err := Fetch(context.Background(), src, testTrack(), "exhigh", dir, nil); err == nil {
		t.Fatal("kept a page as a song")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("left %d files behind", len(entries))
	}
}

// A name a file system refuses has those characters taken out.
func TestFileName(t *testing.T) {
	tr := testTrack()
	tr.Name = "晴:天?"
	tr.Artists = []music.Artist{{Name: "A/B"}}
	if got, want := FileName(tr, "flac"), "A-B - 晴-天-.flac"; got != want {
		t.Errorf("name %q, want %q", got, want)
	}
	tr.Name, tr.Artists = "", nil
	if got, want := FileName(tr, "mp3"), "未知歌手 - 未知歌曲.mp3"; got != want {
		t.Errorf("name %q, want %q", got, want)
	}
	tr.Name, tr.Artists = "晴天", nil
	if got, want := FileName(tr, "mp3"), "未知歌手 - 晴天.mp3"; got != want {
		t.Errorf("name %q, want %q", got, want)
	}
}

// The index comes back as it was written, and a missing one is no songs.
func TestStoreRoundTrip(t *testing.T) {
	store := Store{Path: filepath.Join(t.TempDir(), "downloads.json")}
	if items, err := store.Load(); err != nil || len(items) != 0 {
		t.Fatalf("missing: %v, %d", err, len(items))
	}
	items := []Item{{
		Track: music.Track{ID: "2652820720", Source: "netease", Name: "晴天"},
		Path:  filepath.Join("C:", "Music", "晴天.mp3"),
		Level: "exhigh",
		Size:  1234,
		At:    time.Date(2026, 11, 6, 9, 30, 0, 0, time.UTC),
	}}
	if err := store.Save(items); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Track.Name != "晴天" || got[0].Track.Ref() != items[0].Track.Ref() || got[0].Path != items[0].Path || got[0].Size != 1234 {
		t.Fatalf("loaded %+v", got)
	}
	// The index keeps the song as 1.5 wrote it: NetEase's numbers.
	if b, _ := os.ReadFile(store.Path); !strings.Contains(string(b), `"id": 2652820720`) {
		t.Fatalf("index = %s", b)
	}
}

// A download sent on to another host leaves the source's token behind.
func TestFetchTokenStaysWithItsServer(t *testing.T) {
	if client.CheckRedirect == nil {
		t.Fatal("redirects take every header along")
	}
}

// A name goes by the bytes Linux counts, whole letters kept; cut only where
// it has to be.
func TestLongNameFitsBytes(t *testing.T) {
	old := nameBytes
	defer func() { nameBytes = old }()
	nameBytes = 240
	long := strings.Repeat("长", 108)
	if got := truncate(long, 120); got != strings.Repeat("长", 80) {
		t.Errorf("%d bytes kept of a long name", len(got))
	}
	for _, name := range []string{"晴天", strings.Repeat("a", 120), strings.Repeat("长", 80)} {
		if got := truncate(name, 120); got != name {
			t.Errorf("%q cut to %q", name, got)
		}
	}
	nameBytes = math.MaxInt
	if got := truncate(long, 120); got != long {
		t.Errorf("cut to %d letters on Windows", utf8.RuneCountInString(got))
	}
}
