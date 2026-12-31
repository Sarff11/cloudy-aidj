package download

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// Downloads go in folders of their artist or album, named as asked; what a
// song has not drops out cleanly (#83).
func TestLayoutRelPath(t *testing.T) {
	tr := music.Track{Name: "晴天", Artists: []music.Artist{{Name: "周杰伦"}, {Name: "某人"}}, Album: music.Album{Name: "叶惠美"}, No: 3}
	j := filepath.Join
	for _, tc := range []struct {
		l    Layout
		want string
	}{
		{Layout{}, "周杰伦, 某人 - 晴天.flac"},
		{Layout{Folder: "{artist}/{album}"}, j("周杰伦", "叶惠美", "周杰伦, 某人 - 晴天.flac")},
		{Layout{Folder: "{album}", Name: "{track} - {title}"}, j("叶惠美", "03 - 晴天.flac")},
		{Layout{Name: "{title} - {artist}"}, "晴天 - 周杰伦, 某人.flac"},
		{Layout{Folder: `{artist}\{album}`, Name: "{disc}-{track} {title}"}, j("周杰伦", "叶惠美", "03 晴天.flac")},
		{Layout{Folder: "Cloudy"}, j("Cloudy", "周杰伦, 某人 - 晴天.flac")},
	} {
		if got := tc.l.RelPath(tr, "flac"); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.l, got, tc.want)
		}
	}
	odd := music.Track{Name: "A/B: C?", Artists: []music.Artist{{Name: "CON"}}}
	if got := (Layout{Folder: "{artist}/{album}"}).RelPath(odd, "mp3"); got != j("CON_", "未知专辑", "CON - A-B- C.mp3") {
		t.Errorf("odd names: %q", got)
	}
}

// What Windows refuses in a name is taken out of the template's own words
// too, but for the slashes it lays out folders with.
func TestLayoutTemplateWords(t *testing.T) {
	tr := music.Track{Name: "Song", Artists: []music.Artist{{Name: "Jay"}}, Album: music.Album{Name: "Fantasy"}, No: 3}
	for tmpl, want := range map[string]string{
		"{artist}: {title}":     "Jay- Song.mp3",
		"{title}?":              "Song.mp3",
		"{title} | {artist}":    "Song - Jay.mp3",
		"<{track}> \"{title}\"": "03- -Song.mp3",
		"{artist}*{title}":      "Jay-Song.mp3",
		"{title}\t{artist}":     "SongJay.mp3",
	} {
		if got := (Layout{Name: tmpl}).RelPath(tr, "mp3"); got != want {
			t.Errorf("%q: %q, want %q", tmpl, got, want)
		}
	}
	if got, want := (Layout{Folder: "{artist}: {album}/CD?"}).RelPath(tr, "mp3"), filepath.Join("Jay- Fantasy", "CD", "Jay - Song.mp3"); got != want {
		t.Errorf("folders: %q, want %q", got, want)
	}
}

// Of what downloads cut short left, only what is theirs and old goes.
func TestDropParts(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)
	for name, at := range map[string]time.Time{
		".Cloudy-123.part": old, ".Cloudy-456.part": time.Now(), "song.part": old, "a.mp3": old, "Cloudy-1.part": old,
		"歌手/专辑/.Cloudy-789.part": old, "歌手/专辑/b.mp3": old,
	} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	DropParts(dir, time.Now().Add(-24*time.Hour))
	var left []string
	filepath.WalkDir(dir, func(path string, f fs.DirEntry, err error) error {
		if err == nil && !f.IsDir() {
			left = append(left, f.Name())
		}
		return err
	})
	slices.Sort(left)
	if want := []string{".Cloudy-456.part", "Cloudy-1.part", "a.mp3", "b.mp3", "song.part"}; !slices.Equal(left, want) {
		t.Errorf("left %q, want %q", left, want)
	}
}
