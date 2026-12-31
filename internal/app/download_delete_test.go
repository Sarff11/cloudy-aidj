package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/download"
)

// A song that cannot be deleted keeps its lyrics, deleted alone or with
// others (#126); deleted, they go together.
func TestDeleteRefusedKeepsLyrics(t *testing.T) {
	for _, batch := range []bool{false, true} {
		a := testDownloadApp(t)
		// A folder with something in it stands for a file in use: it is
		// refused the same, on every system.
		path := filepath.Join(a.settings.DownloadFolder, "a.mp3")
		if err := os.MkdirAll(filepath.Join(path, "held"), 0o755); err != nil {
			t.Fatal(err)
		}
		lrc := download.LyricsPath(path)
		if err := os.WriteFile(lrc, []byte("[00:00]x"), 0o644); err != nil {
			t.Fatal(err)
		}
		it := download.Item{Track: namedSong(8, "a"), Path: path}
		remove := func() {
			if batch {
				a.deleteDownloadItems([]download.Item{it})
			} else {
				a.confirmDeleteDownload(it.Track)
				a.deleteDownload()
			}

			a.redraw()
		}
		a.dl.items = []download.Item{it}
		remove()
		if _, err := os.Stat(lrc); err != nil || len(a.dl.items) != 1 {
			t.Fatalf("batch %v: lyrics %v, listed %d: the song was not deleted", batch, err, len(a.dl.items))
		}

		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("ID3"), 0o644); err != nil {
			t.Fatal(err)
		}
		remove()
		if _, err := os.Stat(lrc); !os.IsNotExist(err) {
			t.Fatalf("batch %v: lyrics left behind: %v", batch, err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) || len(a.dl.items) != 0 {
			t.Fatalf("batch %v: not deleted: %v, %d listed", batch, err, len(a.dl.items))
		}
	}
}

// Lyrics already beside where a song is downloaded are not written over,
// and go with a song only if they are what Cloudy wrote into it and no other
// song of that name is left with them.
func TestLyricsBesideKept(t *testing.T) {
	const mine, theirs = "[00:01.00]自己校对过的歌词", "[00:01.00]一句"
	song, err := os.ReadFile(filepath.Join("..", "player", "testdata", "seek.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	lrc := filepath.Join(dir, "歌手 - 歌名.lrc")
	put := func(name string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, song, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := download.WriteTags(path, download.Tags{Title: "歌名", Lyrics: theirs}); err != nil && download.Taggable(path) {
			t.Fatal(err)
		}
		return path
	}
	is := func(what, want string) {
		t.Helper()
		if b, _ := os.ReadFile(lrc); string(b) != want {
			t.Errorf("%s: %q, want %q", what, b, want)
		}
	}
	mp3 := put("歌手 - 歌名.mp3")
	writeLyricsBeside(mp3, theirs)
	is("none before", theirs)
	os.WriteFile(lrc, []byte(mine), 0o644)
	writeLyricsBeside(mp3, theirs)
	is("the listener's own", mine)
	if err := (songFolders{}).remove(mp3); err != nil {
		t.Fatal(err)
	}
	is("the song deleted, the listener's own", mine)

	os.WriteFile(lrc, []byte(theirs), 0o644)
	mp3 = put("歌手 - 歌名.mp3")
	ogg := put("歌手 - 歌名.OGG")
	(songFolders{}).remove(mp3)
	is("another of its name left", theirs)
	(songFolders{}).remove(ogg)
	is("the last of its name deleted", "")
}

// In a format Cloudy writes no tags in, lyrics that were there before the
// song, or came long after it, are the listener's.
func TestLyricsBesideUntaggedSong(t *testing.T) {
	for _, c := range []struct {
		name string
		at   time.Duration // the lyrics written, after the song
		gone bool
	}{{"with the song", 3 * time.Second, true}, {"before it", -time.Hour, false}, {"days after it", 48 * time.Hour, false}} {
		path := filepath.Join(t.TempDir(), "歌手 - 歌名.m4a")
		lrc := download.LyricsPath(path)
		song := time.Now().Add(-96 * time.Hour)
		for file, at := range map[string]time.Time{path: song, lrc: song.Add(c.at)} {
			if err := os.WriteFile(file, []byte("[00:01.00]一句"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(file, at, at); err != nil {
				t.Fatal(err)
			}
		}
		if err := (songFolders{}).remove(path); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(lrc); os.IsNotExist(err) != c.gone {
			t.Errorf("lyrics written %s: deleted %v, want %v", c.name, !c.gone, c.gone)
		}
	}
}

// Many songs of one folder deleted together: it is read once, and lyrics
// left with a song in another format stay until that one goes too.
func TestDeleteManyReadsFolderOnce(t *testing.T) {
	dir := t.TempDir()
	put := func(name string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("[00:01.00]一句"), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	folders := songFolders{}
	put("a.lrc")
	put("b.lrc")
	for _, name := range []string{"a.ogg", "b.ogg", "b.M4A"} {
		put(name)
	}
	there := func(name string, want bool) {
		t.Helper()
		if _, err := os.Stat(filepath.Join(dir, name)); (err == nil) != want {
			t.Errorf("%s there: %v, want %v", name, err == nil, want)
		}
	}
	folders.remove(filepath.Join(dir, "a.ogg"))
	there("a.lrc", false)
	put("late.ogg") // unseen by what follows: not read again
	folders.remove(filepath.Join(dir, "b.ogg"))
	there("b.lrc", true)
	folders.remove(filepath.Join(dir, "b.M4A"))
	there("b.lrc", false)
	if len(folders) != 1 || folders[dir]["late"] != nil {
		t.Errorf("folder read again: %v", folders)
	}
}
