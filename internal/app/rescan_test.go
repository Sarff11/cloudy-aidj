package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nya-owo/cloudy/internal/download"
	"github.com/nya-owo/cloudy/internal/music"
)

// retag writes a song's title, artist and album into the ID3v1 tag at the
// end of the file at path, whose size and time stay as they were, as some
// tag editors leave them.
func retag(t *testing.T, path, title, artist, album string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "player", "testdata", "seek.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	tag := make([]byte, 128)
	copy(tag, "TAG")
	copy(tag[3:33], title)
	copy(tag[33:63], artist)
	copy(tag[63:93], album)
	was, statErr := os.Stat(path)
	if err := os.WriteFile(path, append(b, tag...), 0o644); err != nil {
		t.Fatal(err)
	}
	if statErr == nil {
		if err := os.Chtimes(path, was.ModTime(), was.ModTime()); err != nil {
			t.Fatal(err)
		}
	}
}

// 重新扫描 reads every file of the library again, for tags changed in a file
// whose size and time stayed; a scan of Cloudy's own does not (#855).
func TestRescanReadsLibraryAnew(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	dir := t.TempDir()
	a.settings.LocalFolders = []string{dir}
	a.lib.index, a.lib.artDir = filepath.Join(t.TempDir(), "library.json"), t.TempDir()
	path := filepath.Join(dir, "a.mp3")
	retag(t, path, "Song", "Various", "Fantasy")
	a.loadLibrary(false)
	retag(t, path, "Song", "Jay", "Fantasy")
	artist := func() string {
		if len(a.lib.items) != 1 {
			t.Fatalf("%d songs", len(a.lib.items))
		}
		return a.lib.items[0].Track.ArtistNames()
	}
	a.scanLibraryLater(false)
	if got := artist(); got != "Various" {
		t.Fatalf("a scan of its own read %q: the test changes nothing it would miss", got)
	}
	a.scanLibraryLater(true)
	if got := artist(); got != "Jay" {
		t.Errorf("after 重新扫描 the song is of %q", got)
	}
}

// 重新扫描 of the downloads reads the listener's own files again, and keeps
// the song one was found to be while its tags say the same (#855).
func TestRescanKeepsFoundSongs(t *testing.T) {
	dir := t.TempDir()
	entry := func(name, level string, matched bool, source string) download.Item {
		path := filepath.Join(dir, name+".mp3")
		retag(t, path, name, "Jay", "Fantasy")
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		tr := music.Track{ID: "7", Source: source, Name: name, Duration: 1000, Artists: []music.Artist{{Name: "Jay"}}, Album: music.Album{Name: "Fantasy"}}
		if source == music.Local {
			tr.ID = "-7"
		}
		return download.Item{Path: path, ModTime: info.ModTime(), Level: level, Matched: matched, Numbered: true, Keyed: true, Grouped: true, Track: tr}
	}
	found := entry("found", "", true, music.NetEase)
	edited := entry("edited", "", true, music.NetEase)
	retag(t, edited.Path, "edited", "Someone", "Fantasy")
	plain := entry("plain", "", false, music.Local)
	retag(t, plain.Path, "plain", "Someone", "Fantasy")
	old := entry("old", "", false, music.NetEase)
	retag(t, old.Path, "old", "Someone", "Fantasy")
	ours := entry("ours", "exhigh", false, music.NetEase)
	retag(t, ours.Path, "ours", "Someone", "Fantasy")
	indexed := []download.Item{found, edited, plain, old, ours}

	scan := func(fresh bool) map[string]music.Track {
		items, err := scanDownloadFolder(dir, indexed, t.TempDir(), fresh, nil)
		if err != nil || len(items) != len(indexed) {
			t.Fatalf("%d songs, %v", len(items), err)
		}
		by := map[string]music.Track{}
		for _, it := range items {
			by[it.Track.Name] = it.Track
		}
		return by
	}
	for name, tr := range scan(false) {
		if tr.ArtistNames() != "Jay" {
			t.Errorf("a scan of its own read %s again", name)
		}
	}
	by := scan(true)
	for _, name := range []string{"found", "old", "ours"} {
		if tr := by[name]; tr.Source != music.NetEase || tr.ID != "7" || tr.ArtistNames() != "Jay" {
			t.Errorf("%s lost its song: %+v", name, tr)
		}
	}
	for _, name := range []string{"edited", "plain"} {
		if tr := by[name]; tr.Source != music.Local || tr.ArtistNames() != "Someone" {
			t.Errorf("%s kept its old tags: %+v", name, tr)
		}
	}
}
