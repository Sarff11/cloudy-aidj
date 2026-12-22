package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nya-owo/cloudy/internal/download"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/store"
	"github.com/nya-owo/cloudy/internal/store/legacy"
)

// downloadLevels are the levels the listener may download at, in the
// settings: the first follows the level songs play at.
var downloadLevels = []struct {
	level string
	label string
}{
	{"", "跟随播放音质"},
	{"standard", "标准"},
	{"higher", "较高"},
	{"exhigh", "极高"},
	{"lossless", "无损"},
	{"hires", "Hi-Res"},
	{"jymaster", "超清母带"},
}

// downloadLevel is the level source's songs download at: 下载音质 names
// NetEase's levels, so another source's come at the level they play at.
func (a *app) downloadLevel(source string) string {
	if !neteaseLevels(source) {
		return a.qualityFor(source)
	}
	level := a.settings.DownloadQuality
	if level == "" {
		level = a.settings.Quality
	}
	if level == "" {
		level = "exhigh"
	}
	return level
}

// tagDownload writes into a song just downloaded its title, artists,
// album, cover and lyrics, and its lyrics beside it as a .lrc, for other
// players, and for this one to know it again if its index is lost. A format
// that takes no tags of Cloudy's gets the .lrc alone. It runs off the main
// thread; what it cannot fetch it leaves out. Tests replace it.
var tagDownload = func(item download.Item) bool {
	tr := item.Track
	tags := download.Tags{Title: tr.Name, Artist: tr.ArtistNames(), Album: tr.Album.Name, Track: tr.No, Disc: tr.Disc}
	if tr.Source != music.Local {
		tags.Ref = tr.Ref()
	}
	if tr.Source == music.NetEase {
		// And NETEASE_ID, which Cloudy before sources reads.
		tags.Also = map[string]string{"NETEASE_ID": tags.Ref.ID}
	}
	taggable := download.Taggable(item.Path)
	if pic := tr.Album.ImageURL; taggable && pic != "" && strings.HasPrefix(pic, "http") {
		if b, err := fetchPicture(sizedImage(pic, 800)); err == nil {
			tags.Cover = b
		}
	}
	if tr.Source != music.Local {
		if l, err := sourceLyrics(tr); err == nil && l.LRC != "" {
			tags.Lyrics = l.LRC
			os.WriteFile(download.LyricsPath(item.Path), []byte(l.LRC), 0o644)
		}
	}
	return taggable && download.WriteTags(item.Path, tags) == nil
}

// searchSongs finds songs at the account's source; tests replace it.
var searchSongs = func(query string, limit int) ([]music.Track, error) {
	res, err := sourceSearch(route{ref: accountRef(""), query: query, kind: music.SearchTracks}, limit, 0)
	return res.Tracks, err
}

// matchDownload finds the NetEase song a file put in the folder, or
// downloaded before its tags were written, is: one of the same title, an
// artist in common, and as long, within a few seconds.
func matchDownload(tr music.Track) (music.Track, bool) {
	artist := strings.TrimSpace(tr.ArtistNames())
	if tr.Name == "" || artist == "" || artist == "未知歌手" {
		return music.Track{}, false
	}
	found, err := searchSongs(artist+" "+tr.Name, 10)
	if err != nil {
		return music.Track{}, false
	}
	norm := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
	for _, f := range found {
		if norm(f.Name) != norm(tr.Name) {
			continue
		}
		if tr.Duration > 0 && f.Duration > 0 && max(tr.Duration-f.Duration, f.Duration-tr.Duration) > 3000 {
			continue
		}
		for _, ar := range f.Artists {
			if ar.Name != "" && strings.Contains(norm(artist), norm(ar.Name)) {
				return f, true
			}
		}
	}
	return music.Track{}, false
}

// matchedFile is the listener's file as the NetEase song m it was found to
// be: m's ID, for its lyrics, comments and menu, with what the file says of
// itself kept, its cover first.
func matchedFile(file, m music.Track) music.Track {
	out := m
	out.LocalPath = ""
	if file.Name != "" {
		out.Name = file.Name
	}
	if len(file.Artists) > 0 && file.Artists[0].Name != "" && file.Artists[0].Name != "未知歌手" {
		out.Artists = file.Artists
	}
	if file.Album.Name != "" && file.Album.Name != "未知专辑" {
		out.Album.Name = file.Album.Name
	}
	if file.Album.ImageURL != "" {
		out.Album.ImageURL = file.Album.ImageURL
	}
	if file.No > 0 {
		out.No, out.Disc = file.No, file.Disc
	}
	if file.Duration > 0 {
		out.Duration = file.Duration
	}
	return out
}

// fixDownload is item with its tags written, if Cloudy downloaded it, or
// its NetEase song found, if the listener put it there; false when neither
// changed anything.
func fixDownload(it download.Item) (download.Item, bool) {
	switch {
	case it.Track.Source != music.Local && it.Level != "":
		// Downloaded by Cloudy: its file is Cloudy's to tag.
		it.Tagged = tagDownload(it)
		return it, true
	case it.Track.Source != music.Local:
		return it, false
	}
	m, ok := matchDownload(it.Track)
	if !ok {
		return it, false
	}
	it.Track, it.Matched = matchedFile(it.Track, m), true
	return it, true
}

// fixDownloads, once a launch, writes the tags of the songs Cloudy
// downloaded before it wrote them, and finds again on NetEase those the
// folder holds without saying which song they are: they get their lyrics
// and their menu back. A file the listener put there is never written to:
// its tags and its cover are theirs (a viewer's own covers were replaced
// by NetEase's, 1.3.2); only the index learns its song. It works one song
// at a time, off the main thread, and keeps the index as it goes.
func (a *app) fixDownloads() {
	if a.dl.fixed {
		return
	}
	a.dl.fixed = true
	var todo []download.Item
	for _, it := range a.dl.items {
		ours := it.Track.Source != music.Local
		if !it.Tagged && !it.Matched && (!ours || download.Taggable(it.Path)) {
			todo = append(todo, it)
		}
	}
	if len(todo) == 0 {
		return
	}
	go func() {
		for _, it := range todo {
			it, ok := fixDownload(it)
			if !ok {
				continue
			}
			a.post(func() {
				for i := range a.dl.items {
					if downloadPathKey(a.dl.items[i].Path) == downloadPathKey(it.Path) {
						d := &a.dl.items[i]
						d.Track, d.Tagged, d.Matched = it.Track, it.Tagged, it.Matched
					}
				}
				a.noteDownloads() // the player plays it from the file at once
				a.saveDownloads()
			})
		}
	}()
}

// failedDownload is a song whose download failed, and why, as the queue's
// file keeps it.
type failedDownload struct {
	Track  legacy.Saved `json:"track"`
	Reason string       `json:"reason"`
}

// downloadQueuePath is where the queue is kept, beside the settings: none
// for settings that were never loaded, as in tests.
func (a *app) downloadQueuePath() string {
	if a.settings.path == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(a.settings.path), "download-queue.json")
}

// saveDownloadQueue keeps the queue, so that a song waiting, or the one
// downloading as the app quit, is downloaded once it opens again.
func (a *app) saveDownloadQueue() {
	var failed []failedDownload
	for _, f := range a.dl.queue.failed {
		failed = append(failed, failedDownload{legacy.Saved{Track: f.item}, f.reason})
	}
	kept := a.dl.queue.kept()
	queue := make([]legacy.Saved, len(kept))
	for i, t := range kept {
		queue[i].Track = t
	}
	path := a.downloadQueuePath()
	if store.Path(path) == path {
		saveQueueFile(path, queue, failed)
		return
	}
	var current store.DownloadQueue
	var old queueFile[legacy.Saved, failedDownload]
	for _, t := range queue {
		current.Queue = append(current.Queue, store.StoredTrack(t))
		if legacy.Storable(t.Track) {
			old.Queue = append(old.Queue, t)
		}
	}
	for _, f := range failed {
		current.Failed = append(current.Failed, store.FailedDownload{Track: store.StoredTrack(f.Track), Reason: f.Reason})
		if legacy.Storable(f.Track.Track) {
			old.Failed = append(old.Failed, f)
		}
	}
	store.Save(path, current, old)
}

// restoreDownloadQueue picks the queue up where the app left it, once the
// listener's session is back: the songs they may download depend on it.
func (a *app) restoreDownloadQueue() {
	q := &a.dl.queue
	if q.restored {
		return
	}
	q.restored = true
	path := a.downloadQueuePath()
	var queue []music.Track
	var failed []failedJob[music.Track]
	if dest := store.Path(path); dest != path {
		var kept store.DownloadQueue
		if store.ReadJSON(dest, &kept) != nil {
			return
		}
		paused := kept.Imported
		for _, t := range kept.Queue {
			if paused {
				failed = append(failed, failedJob[music.Track]{t.Track, "已暂停"})
			} else {
				queue = append(queue, t.Track)
			}
		}
		for _, f := range kept.Failed {
			failed = append(failed, failedJob[music.Track]{f.Track.Track, f.Reason})
		}
	} else {
		kept, ok := readQueueFile[legacy.Saved, failedDownload](path)
		if !ok {
			return
		}
		for _, t := range kept.Queue {
			queue = append(queue, t.Track)
		}
		for _, f := range kept.Failed {
			failed = append(failed, failedJob[music.Track]{f.Track.Track, f.Reason})
		}
	}
	q.restore(queue, failed)
	if len(queue) > 0 {
		a.toast = "继续下载上次没完成的歌曲"
	}
	a.pumpDownload()
	a.redraw()
}

// retryDownloads queues again the failed songs of keys (songKey), or all
// of them for none.
func (a *app) retryDownloads(keys ...string) {
	if n := a.dl.queue.retry(keys...); n > 0 {
		a.toast = fmt.Sprintf("重新下载 %d 首", n)
	}
	a.pumpDownload()
	a.saveDownloadQueue()
	a.redraw()
}

// removeDownload deletes a downloaded song, and once it is gone what was
// written beside it: its lyrics. A song in use by another program stays, and
// its lyrics with it.
func removeDownload(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	os.Remove(download.LyricsPath(path))
	return nil
}

// dropEmptyDownloadDirs takes away the folders a deleted song left empty,
// up to the download folder: laid out in folders of its artist or album
// (#83), they would stay behind. A folder with anything in it stays.
func (a *app) dropEmptyDownloadDirs(path string) {
	root := a.downloadFolder()
	for dir := filepath.Dir(path); pathWithin(root, dir) && downloadPathKey(dir) != downloadPathKey(root); dir = filepath.Dir(dir) {
		if os.Remove(dir) != nil {
			return
		}
	}
}
