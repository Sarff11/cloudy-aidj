package app

import (
	"runtime"
	"strings"

	"github.com/nya-owo/cloudy/internal/music"
)

// joinFolderAlbums gives the files of tracks that name no album artist the
// one their album's folder shows, so that an album whose songs are of
// different artists is one, as a soundtrack of Seatbelts, Steve Conte and
// others was cut into one album each (#607). A folder shows an album
// whole when the album is the only one its files name, and either one of
// them names its album artist, or each names its place in it, none the
// same. Files of a folder that holds others' songs keep apart by their
// artists, as albums of one name do (TestAlbumsOfOneNameStayApart).
func joinFolderAlbums(tracks []music.Track) {
	type folder struct {
		names  map[string]bool
		songs  []int          // the files of no album artist nor NetEase album
		tagged map[string]int // the album artists the files name, how often
	}
	folders := map[string]*folder{}
	for i := range tracks {
		t := &tracks[i]
		dir, ok := fileFolder(t.LocalPath)
		if !ok {
			continue
		}
		f := folders[dir]
		if f == nil {
			f = &folder{names: map[string]bool{}, tagged: map[string]int{}}
			folders[dir] = f
		}
		f.names[strings.ToLower(strings.TrimSpace(t.Album.Name))] = true
		if t.Album.ID != "" {
			continue
		}
		if a := strings.TrimSpace(t.Album.TagArtist); a != "" {
			f.tagged[a]++
			continue
		}
		f.songs = append(f.songs, i)
	}
	for _, f := range folders {
		if len(f.names) != 1 || len(f.songs) == 0 || f.names[""] || f.names["未知专辑"] {
			continue
		}
		var artist string
		switch len(f.tagged) {
		case 0:
			artist = folderAlbumLead(tracks, f.songs)
		case 1:
			for a := range f.tagged {
				artist = a
			}
		}
		if artist == "" {
			continue
		}
		for _, i := range f.songs {
			tracks[i].Album.TagArtist = artist
		}
	}
}

// folderAlbumLead is the artist of an album whose songs, of tracks at
// songs, name none: the one most of them lead, the first of the album's
// on a tie. It is "" when they are of one artist anyway, or when their
// places in the album are not all known and apart, as two albums of one
// name in one folder would have them.
func folderAlbumLead(tracks []music.Track, songs []int) string {
	type place struct{ disc, no int }
	seen := map[place]bool{}
	count := map[string]int{}
	for _, i := range songs {
		t := &tracks[i]
		p := place{t.Disc, t.No}
		if t.No <= 0 || seen[p] {
			return ""
		}
		seen[p] = true
		count[albumLead(t)]++
	}
	if len(count) < 2 {
		return ""
	}
	// Of those with the most, the one who leads the earliest song: a map's
	// order, another each time, gave the album another artist each time, and
	// its page was not found.
	var lead *music.Track
	for _, i := range songs {
		t := &tracks[i]
		if lead == nil {
			lead = t
			continue
		}
		n, most := count[albumLead(t)], count[albumLead(lead)]
		if n > most || n == most && albumOrder(t, lead) < 0 {
			lead = t
		}
	}
	return albumLead(lead)
}

// fileFolder is the folder of a file at path, with either slash, in any
// case where the system's file names are (Windows, macOS), not on Linux,
// where /Music/ABC and /Music/abc are two; ok is false for a song that is
// no file.
func fileFolder(path string) (dir string, ok bool) {
	i := strings.LastIndexAny(path, `/\`)
	if i < 0 {
		return "", false
	}
	if runtime.GOOS == "linux" {
		return path[:i], true
	}
	return strings.ToLower(path[:i]), true
}
