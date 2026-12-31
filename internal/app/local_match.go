package app

import (
	"os"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/nya-owo/cloudy/internal/music"
)

// localIndex is what the player looks a song up in, to play it from a file
// the listener has rather than from the network (#84): the local music
// folders' files that say which song of a source they are, by it, and with
// PreferLocal, every file of theirs that does not, by its title and first
// artist. The downloads' own are a.dl.files.
type localIndex struct {
	ids    map[music.Ref][]string
	byName map[string][]localCandidate
}

// localCandidate is a file a song might be, and how long it plays.
type localCandidate struct {
	path     string
	duration int64 // milliseconds
}

// localMatchSlack is how far apart a file and a song may run and still be
// taken for one another: a live take or a remix of the same name runs
// longer or shorter than that.
const localMatchSlack = 2000

// noteLocalFiles builds the index again, after the library, the downloads
// or the setting changed. On the main thread; the player reads it on its
// own.
func (a *app) noteLocalFiles() {
	idx := &localIndex{ids: downloadFiles(a.lib.items)}
	if a.settings.PreferLocal {
		idx.byName = map[string][]localCandidate{}
		add := func(tr music.Track, path string) {
			if tr.Source != music.Local || path == "" {
				return // a source's song's file is found by the song
			}
			if key := localMatchKey(tr); key != "" {
				idx.byName[key] = append(idx.byName[key], localCandidate{path, tr.Duration})
			}
		}
		for _, it := range a.lib.items {
			add(it.Track, it.Path)
		}
		for _, it := range a.dl.items {
			add(it.Track, it.Path)
		}
	}
	a.localFiles.Store(idx)
}

// localFileFor is the file the song t plays from, or "" for the network: a
// download of it, a file of the local music folders that says it is the
// song, or, with PreferLocal, one by its title and first artist and as
// long. One moved or deleted since is passed over for the next. It is safe on
// any goroutine.
func (a *app) localFileFor(t music.Track) string {
	paths := slices.Clone(a.downloadedFiles(t.Ref()))
	if idx, _ := a.localFiles.Load().(*localIndex); idx != nil {
		paths = append(paths, idx.ids[t.Ref()]...)
		if idx.byName != nil && t.Duration > 0 {
			for _, c := range idx.byName[localMatchKey(t)] {
				if c.duration > 0 && max(c.duration-t.Duration, t.Duration-c.duration) <= localMatchSlack {
					paths = append(paths, c.path)
				}
			}
		}
	}
	for _, path := range paths {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	if len(paths) > 0 {
		return paths[0]
	}
	return ""
}

// localMatchKey is a song's title and first artist, as a file's tags and
// NetEase may each write them: in any case, full-width or not, spaced
// anyhow. "" without either.
func localMatchKey(t music.Track) string {
	artist := ""
	if len(t.Artists) > 0 {
		artist = t.Artists[0].Name
	}
	title, artist := localFold(t.Name), localFold(artist)
	if title == "" || artist == "" || artist == localFold("未知歌手") {
		return ""
	}
	return title + "\x00" + artist
}

// localFold folds a name for matching.
func localFold(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '　':
			continue
		case r >= '！' && r <= '～':
			r -= 0xfee0 // full-width to half
		case unicode.IsSpace(r):
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// scanDownloadsSoon reads the download folder a while after the window
// opens, for the songs the listener put there since: they play from their
// files at once, the Downloads page not opened first (#84). Only a folder
// there already: none is made for it.
func (a *app) scanDownloadsSoon() {
	time.AfterFunc(6*time.Second, func() {
		a.post(func() {
			if a.dl.scanGen > 0 {
				return // read since
			}
			if info, err := os.Stat(a.downloadFolder()); err == nil && info.IsDir() {
				a.loadDownloads(true)
			}
		})
	})
}
