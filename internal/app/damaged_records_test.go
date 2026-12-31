package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/store"
	"github.com/nya-owo/cloudy/internal/store/legacy"
)

// cut leaves the first half of the file at path, as a failing disk may.
func cut(t *testing.T, path string) (half string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err == nil {
		b = b[:len(b)/2]
		err = os.WriteFile(path, b, 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func isHalf(t *testing.T, path, half string) {
	t.Helper()
	if b, err := os.ReadFile(path); err != nil || string(b) != half {
		t.Errorf("the broken file was not kept: %q, %v", b, err)
	}
}

func savedSettings(t *testing.T) (path string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "settings.json")
	s := defaultSettings()
	s.path, s.Volume, s.DownloadFolder = path, 0.37, `D:\Music`
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	useRecords(t, filepath.Dir(path))
	s = loadSettingsFrom(path)
	if s.Volume != 0.37 || store.Path(path) == path {
		t.Fatalf("volume %v, read from %s", s.Volume, store.Path(path))
	}
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	return path
}

// Settings that do not parse are read from the copy kept for an older
// Cloudy, rather than all going back to the defaults.
func TestSettingsBrokenReadFromCopy(t *testing.T) {
	path := savedSettings(t)
	dest := store.Path(path)
	half := cut(t, dest)
	s := loadSettingsFrom(path)
	if s.Volume != 0.37 || s.DownloadFolder != `D:\Music` || !s.loaded || s.unread {
		t.Fatalf("volume %v, folder %q, loaded %v, unread %v", s.Volume, s.DownloadFolder, s.loaded, s.unread)
	}
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	isHalf(t, dest+".bad", half)
	if s := loadSettingsFrom(path); s.Volume != 0.37 {
		t.Fatalf("saved volume %v", s.Volume)
	}
}

// One setting that is not what it should be leaves the others.
func TestSettingsOneWrongValue(t *testing.T) {
	path := savedSettings(t)
	dest := store.Path(path)
	b, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	wrong := strings.Replace(string(b), `"volume":0.37`, `"volume":"loud"`, 1)
	if wrong == string(b) {
		t.Fatalf("no volume in %s", b)
	}
	if err := os.WriteFile(dest, []byte(wrong), 0o600); err != nil {
		t.Fatal(err)
	}
	s := loadSettingsFrom(path)
	if s.Volume != defaultSettings().Volume || s.DownloadFolder != `D:\Music` || !s.loaded {
		t.Fatalf("volume %v, folder %q, loaded %v", s.Volume, s.DownloadFolder, s.loaded)
	}
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	isHalf(t, dest+".bad", wrong)
}

// The songs played and the plays of a week are read from their older copies
// where the files of now are broken: the next save would leave none of them.
func TestPlaysBrokenReadFromCopy(t *testing.T) {
	dir := t.TempDir()
	useRecords(t, dir)
	song := legacy.Saved{Track: music.Track{Source: music.NetEase, ID: "7", Name: "歌"}}
	history, week := filepath.Join(dir, "history.json"), filepath.Join(dir, "week-2026-12-27.json")
	current, old := playedRecords([]playedSong{{song, 5}})
	if err := store.Save(history, current, old); err != nil {
		t.Fatal(err)
	}
	plays, oldPlays := weekRecords([]listenEntry{{Track: song, At: 5, Secs: 60}})
	if err := store.Save(week, plays, oldPlays); err != nil {
		t.Fatal(err)
	}
	half := cut(t, store.Path(history))
	cut(t, store.Path(week))
	if got := readPlayed(history); len(got) != 1 || got[0].Track.ID != "7" {
		t.Errorf("songs played %+v", got)
	}
	if got := readWeek(week); len(got) != 1 || got[0].Track.ID != "7" || got[0].Secs != 60 {
		t.Errorf("plays %+v", got)
	}
	if err := store.Save(history, current, old); err != nil {
		t.Fatal(err)
	}
	isHalf(t, store.Path(history)+".bad", half)
}

// Settings that cannot be read as Cloudy starts, as when another program
// holds the file, stay as they are: the run goes on with the copy, and does
// not write.
func TestSettingsUnreadAreNotWritten(t *testing.T) {
	path := savedSettings(t)
	dest := store.Path(path)
	// A directory in its place is there, and is not read, on any system.
	if err := errors.Join(os.Rename(dest, dest+".away"), os.Mkdir(dest, 0o700)); err != nil {
		t.Fatal(err)
	}
	s := loadSettingsFrom(path)
	if err := errors.Join(os.Remove(dest), os.Rename(dest+".away", dest)); err != nil {
		t.Fatal(err)
	}
	if s.Volume != 0.37 || !s.unread {
		t.Fatalf("volume %v, unread %v", s.Volume, s.unread)
	}
	s.Volume = 0.9
	if err := s.save(); !errors.Is(err, store.ErrUnread) {
		t.Fatalf("saved: %v", err)
	}
	if s := loadSettingsFrom(path); s.Volume != 0.37 || s.unread {
		t.Fatalf("the next run: volume %v, unread %v", s.Volume, s.unread)
	}
}
