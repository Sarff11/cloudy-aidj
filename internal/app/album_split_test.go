package app

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/download"
	"github.com/nya-owo/cloudy/internal/music"
)

// fileSong is a song of a file of the listener's, as its tags name it.
func fileSong(name, artist, album, albumArtist string) music.Track {
	return fixtureTrack(0, music.Track{Name: name, LocalPath: `D:\music\` + name + ".flac", Artists: []music.Artist{{Name: artist}}, Album: music.Album{Name: album, TagArtist: albumArtist}})
}

// sortedAlbums groups tracks as 按专辑 does.
func sortedAlbums(tracks []music.Track) []albumGroup {
	songs := slices.Clone(tracks)
	joinKnownAlbums(songs)
	slices.SortStableFunc(songs, byAlbum)
	return albumGroups(songs)
}

// The songs of one album with guests are one album: by the album artist
// its files name, or else by the first artist of each, found on NetEase or
// not (#347).
func TestOneAlbumOfFilesWithGuests(t *testing.T) {
	known := fileSong("Headshot", "Lil Tjay", "Destined 2 Win", "")
	known.Artists = []music.Artist{{ID: "5", Name: "Lil Tjay"}, {ID: "6", Name: "Polo G"}}
	known.Album.ID, known.Album.Thread = "123", "R_AL_3_123"
	songs := []music.Track{
		fileSong("Calling My Phone", "Lil Tjay / 6LACK", "Destined 2 Win", "Lil Tjay"),
		fileSong("Born Alone", "Lil Tjay", "Destined 2 Win", ""),
		fileSong("Move On", "Lil Tjay feat. Saweetie", "Destined 2 Win", ""),
		fileSong("Slow Down", "Lil Tjay;Jay Critch", "Destined 2 Win", ""),
		known,
	}
	g := sortedAlbums(songs)
	if len(g) != 1 || g[0].n != len(songs) {
		t.Fatalf("groups %+v, want one of %d", g, len(songs))
	}
	if g[0].artist != "多位歌手" && g[0].artist != "Lil Tjay" {
		t.Errorf("album artist %q", g[0].artist)
	}
}

// Albums of one name by different artists stay apart.
func TestAlbumsOfOneNameStayApart(t *testing.T) {
	songs := []music.Track{
		fileSong("a", "歌手甲", "精选", ""),
		fileSong("b", "歌手乙", "精选", ""),
		fileSong("c", "歌手甲 / 歌手丙", "精选", ""),
	}
	g := sortedAlbums(songs)
	if len(g) != 2 {
		t.Fatalf("groups %+v, want 歌手甲's and 歌手乙's", g)
	}
	known := fileSong("d", "歌手丁", "精选", "")
	known.Album.ID, known.Album.Thread, known.Artists[0].ID = "9", "R_AL_3_9", "4"
	if g := sortedAlbums(append(songs, known)); len(g) != 3 {
		t.Errorf("a NetEase album of 歌手丁 took files of others: %+v", g)
	}
}

// NetEase's artists are not taken apart by what their names hold.
func TestAlbumLeadKeepsNetEaseArtists(t *testing.T) {
	tr := fixtureTrack(0, music.Track{Artists: []music.Artist{{ID: "1", Name: "AC/DC"}}, Album: music.Album{ID: "2", Name: "Back in Black", Thread: "R_AL_3_" + "2"}})
	if got := albumLead(&tr); got != "AC/DC" {
		t.Errorf("lead %q", got)
	}
	tr.LocalPath = `D:\music\a.mp3`
	tr = fixtureTrack(0, tr)
	if got := albumLead(&tr); got != "AC/DC" {
		t.Errorf("downloaded, lead %q", got)
	}
}

// A file of the downloads folder whose tags another app changed is read
// again; one unchanged is not, nor are Cloudy's own downloads made anew.
func TestDownloadScanReadsChangedFiles(t *testing.T) {
	src, err := filepath.Abs(filepath.Join("..", "player", "testdata", "seek.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name string) (string, time.Time) {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return path, info.ModTime()
	}
	changed, _ := write("歌手 - 改过.mp3")
	same, sameAt := write("歌手 - 没改.mp3")
	ours, _ := write("歌手 - 下载的.mp3")
	old := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	entry := func(path, name string, at time.Time) download.Item {
		return download.Item{Path: path, ModTime: at, Numbered: true, Keyed: true, Grouped: true, Matched: true,
			Track: fixtureTrack(7, music.Track{Name: name, Duration: 1000, Artists: []music.Artist{{Name: "旧"}}, Album: music.Album{Name: "旧专辑"}})}
	}
	mine := entry(ours, "下载的歌", old)
	mine.Level, mine.Matched, mine.Tagged = "exhigh", false, true
	items, err := scanDownloadFolder(dir, []download.Item{entry(changed, "旧名字", old), entry(same, "没改的歌", sameAt), mine}, t.TempDir(), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]download.Item{}
	for _, it := range items {
		by[it.Path] = it
	}
	if it := by[changed]; it.Track.Name == "旧名字" || it.Matched || !it.ModTime.After(old) {
		t.Errorf("changed file kept %+v", it)
	}
	if it := by[same]; it.Track.Name != "没改的歌" {
		t.Errorf("unchanged file read again: %+v", it.Track)
	}
	if it := by[ours]; it.Track.Name != "下载的歌" || it.Track.ID != "7" {
		t.Errorf("Cloudy's own download made anew: %+v", it.Track)
	}
}

// numbered is fileSong at its place in its album, in folder dir.
func numbered(dir, name, artist, album, albumArtist string, no int) music.Track {
	t := fileSong(name, artist, album, albumArtist)
	t.LocalPath = dir + `\` + name + ".flac"
	t.No = no
	return t
}

// A soundtrack whose songs are of different artists is one album when its
// folder holds it whole, numbered, though no file names its album artist
// (#607).
func TestFolderAlbumOfManyArtists(t *testing.T) {
	dir := `D:\music\COWBOY BEBOP`
	songs := []music.Track{
		numbered(dir, "Tank!", "Seatbelts", "COWBOY BEBOP", "", 1),
		numbered(dir, "Rush", "Seatbelts", "COWBOY BEBOP", "", 2),
		numbered(dir, "Spokey Dokey", "Seatbelts feat. Mai Yamane", "COWBOY BEBOP", "", 3),
		numbered(dir, "Bad Dog No Biscuits", "Steve Conte", "COWBOY BEBOP", "", 4),
		numbered(dir, "Piano Black", "Yoko Kanno", "COWBOY BEBOP", "", 5),
	}
	g := sortedAlbums(songs)
	if len(g) != 1 || g[0].n != len(songs) {
		t.Fatalf("groups %+v, want one of %d", g, len(songs))
	}
	if g[0].artist != "Seatbelts" {
		t.Errorf("album artist %q, want the one most songs lead", g[0].artist)
	}
	// One of its files names the album artist: the others go with it.
	songs[0].Album.TagArtist = "Seatbelts"
	songs[0].No, songs[1].No = 0, 0
	if g := sortedAlbums(songs); len(g) != 1 {
		t.Errorf("with one album artist named, groups %+v", g)
	}
}

// A folder of two albums of one name, or of others' songs, does not make
// them one.
func TestFolderAlbumsKeepApart(t *testing.T) {
	dir := `D:\music\精选`
	twice := []music.Track{
		numbered(dir, "a", "歌手甲", "精选", "", 1),
		numbered(dir, "b", "歌手乙", "精选", "", 1),
	}
	if g := sortedAlbums(twice); len(g) != 2 {
		t.Errorf("the same places twice made %+v", g)
	}
	mixed := []music.Track{
		numbered(dir, "a", "歌手甲", "精选", "", 1),
		numbered(dir, "b", "歌手乙", "精选", "", 2),
		numbered(dir, "c", "歌手丙", "别的专辑", "", 1),
	}
	if g := sortedAlbums(mixed); len(g) != 3 {
		t.Errorf("a folder of two albums made %+v", g)
	}
	two := []music.Track{
		numbered(dir, "a", "歌手甲", "精选", "歌手甲", 1),
		numbered(dir, "b", "歌手乙", "精选", "歌手乙", 2),
		numbered(dir, "c", "歌手丙", "精选", "", 3),
	}
	if g := sortedAlbums(two); len(g) != 3 {
		t.Errorf("two album artists named made %+v", g)
	}
}

// The folder's name keeps its case where file names do (review).
func TestFileFolderCase(t *testing.T) {
	dir, ok := fileFolder(`C:\Music\ABC\01.flac`)
	want := `c:\music\abc`
	if runtime.GOOS == "linux" {
		want = `C:\Music\ABC`
	}
	if !ok || dir != want {
		t.Fatalf("folder %q, want %q", dir, want)
	}
}

// Artists tied for an album's songs do not take turns leading it.
func TestFolderAlbumLeadOnATie(t *testing.T) {
	var tracks []music.Track
	var songs []int
	for i, name := range []string{"甲", "丙", "乙", "丙", "乙"} {
		tracks = append(tracks, music.Track{No: i + 1, Artists: []music.Artist{{Name: name}}})
		songs = append([]int{i}, songs...) // in no order
	}
	for range 100 {
		if got := folderAlbumLead(tracks, songs); got != "丙" {
			t.Fatalf("led by %s, want 丙, the first of the two", got)
		}
	}
}
