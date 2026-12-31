package app

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/download"
	"github.com/nya-owo/cloudy/internal/music"
)

func testPNG(t *testing.T) []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	return b.Bytes()
}

// A cover chosen for a song stays in Cloudy: the file is not written to,
// the song shows it through a rescan, and the one before comes back.
func TestOwnCoverForSong(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	dir := t.TempDir()
	a.settings.path = filepath.Join(dir, "settings.json")
	song := filepath.Join(dir, "music", "a.mp3")
	os.MkdirAll(filepath.Dir(song), 0o700)
	os.WriteFile(song, []byte("audio"), 0o644)
	a.dl.items = []download.Item{{Path: song, Track: fixtureTrack(-1, music.Track{Name: "A", Album: music.Album{ImageURL: "C:/embedded.jpg"}})}}
	key := ownSongKey(song)
	if err := a.setOwnCover(key, song, testPNG(t), ".png"); err != nil {
		t.Fatal(err)
	}
	own := a.dl.items[0].Track.Album.ImageURL
	if own == "C:/embedded.jpg" || filepath.Dir(own) != a.ownCoversDir() {
		t.Fatalf("song shows %q", own)
	}
	if b, _ := os.ReadFile(song); string(b) != "audio" {
		t.Fatal("the song's file was written to")
	}
	// Read again from the folder, it shows the listener's still.
	a.dl.items = []download.Item{{Path: song, Track: fixtureTrack(-1, music.Track{Album: music.Album{ImageURL: "C:/embedded.jpg"}})}}
	a.ownCovers = ownCovers{}
	a.noteDownloads()
	if a.dl.items[0].Track.Album.ImageURL != own {
		t.Fatalf("after a rescan the song shows %q", a.dl.items[0].Track.Album.ImageURL)
	}
	if len(a.ownCoverActions(key, song)) != 2 {
		t.Fatal("no row to have the old cover back")
	}
	a.resetOwnCover(key, song)
	if got := a.dl.items[0].Track.Album.ImageURL; got != "C:/embedded.jpg" {
		t.Fatalf("reset to %q", got)
	}
	if _, err := os.Stat(own); err == nil {
		t.Error("the copy stayed")
	}
}

// A playlist's chosen cover is the one it shows everywhere.
func TestOwnCoverForPlaylist(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	pl := new(fixtureList(music.Playlist{ID: "42", ImageURL: "https://p1.music.126.net/x.jpg"}))
	if err := a.setOwnCover(ownPlaylistKey(neteaseRef(42)), "", testPNG(t), ".png"); err != nil {
		t.Fatal(err)
	}
	if got := a.playlistCover(neteaseRef(42), pl); filepath.Dir(got) != a.ownCoversDir() {
		t.Fatalf("playlist shows %q", got)
	}
	other := music.Ref{Source: "other", ID: "42"}
	if a.playlistCover(other, pl) != pl.ImageURL {
		t.Fatal("cover crossed sources")
	}
	if err := a.setOwnCover(ownPlaylistKey(other), "", testPNG(t), ".png"); err != nil {
		t.Fatal(err)
	}
	if got := a.playlistCover(other, pl); filepath.Dir(got) != a.ownCoversDir() || got == a.playlistCover(neteaseRef(42), pl) {
		t.Fatal(got)
	}
	a.resetOwnCover(ownPlaylistKey(neteaseRef(42)), "")
	if a.playlistCover(neteaseRef(42), pl) != "https://p1.music.126.net/x.jpg" {
		t.Fatal("not back to NetEase's")
	}
}

// The picture a cover had goes only once the files that named it are written:
// a crash in between left covers with no picture.
func TestOwnCoverGoesAfterItsRecord(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	dir := t.TempDir()
	a.settings.path = filepath.Join(dir, "settings.json")
	key := ownPlaylistKey(neteaseRef(42))
	if err := a.setOwnCover(key, "", testPNG(t), ".png"); err != nil {
		t.Fatal(err)
	}
	was := a.ownCoverMap()[key].Path
	recordWrites.now = false
	defer func() { recordWrites.now = true }()
	held := make(chan struct{})
	recordWrites.save("slow", func() { <-held })
	if err := a.setOwnCover(key, "", testPNG(t), ".png"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(was); err != nil {
		t.Error("the picture went before the record naming the new one was written:", err)
	}
	close(held)
	recordWrites.finish(time.Minute)
	if _, err := os.Stat(was); err == nil {
		t.Error("the picture stayed")
	}
	if _, err := os.Stat(a.ownCoverMap()[key].Path); err != nil {
		t.Error(err)
	}
}

// A cover changed for the song playing shows there, in the queue and among
// the songs played too, none left with one that is gone.
func TestOwnCoverWhileItPlays(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	dir := t.TempDir()
	useRecords(t, dir)
	defer swapPath(&listenDir, filepath.Join(dir, "listening"))()
	a.settings.path = filepath.Join(dir, "settings.json")
	path := filepath.Join(dir, "a.mp3")
	os.WriteFile(path, []byte("audio"), 0o644)
	song := fixtureTrack(-1, music.Track{Name: "A", LocalPath: path, Album: music.Album{ImageURL: "C:/embedded.jpg"}})
	other := fixtureTrack(-2, music.Track{Name: "B", LocalPath: filepath.Join(dir, "b.mp3"), Album: music.Album{ImageURL: "C:/b.jpg"}})
	a.dl.items = []download.Item{{Path: path, Track: song}}
	a.pl.Cue([]music.Track{song, other})
	a.recent.loaded = true
	a.recent.played = []playedSong{{Track: saved(song)}, {Track: saved(other)}}
	a.keepPlay(listenEntry{Track: saved(song), At: time.Now().UnixMilli(), Secs: 50})
	key := ownSongKey(path)
	check := func(step string) {
		t.Helper()
		want := a.dl.items[0].Track.Album.ImageURL
		if kept, _ := readLedger(a.listenAccount()); len(kept) != 1 || kept[0].Track.Album.ImageURL != want {
			t.Errorf("%s: the listening ledger has %+v, want %q", step, kept, want)
		}
		if got := []string{a.pl.Current().Album.ImageURL, a.pl.Queue()[0].Album.ImageURL, a.recent.played[0].Track.Album.ImageURL}; got[0] != want || got[1] != want || got[2] != want {
			t.Errorf("%s: shows %q, want %q", step, got, want)
		}
		if a.pl.Queue()[1].Album.ImageURL != "C:/b.jpg" || a.recent.played[1].Track.Album.ImageURL != "C:/b.jpg" {
			t.Errorf("%s: the other song's cover changed", step)
		}
	}
	for _, step := range []string{"changed", "changed again"} {
		if err := a.setOwnCover(key, path, testPNG(t), ".png"); err != nil {
			t.Fatal(err)
		}
		check(step)
		if _, err := os.Stat(a.pl.Current().Album.ImageURL); err != nil {
			t.Errorf("%s: %v", step, err)
		}
	}
	a.resetOwnCover(key, path)
	check("reset")
	if left, _ := os.ReadDir(a.ownCoversDir()); len(left) > 0 {
		t.Errorf("%d pictures left", len(left))
	}
}
