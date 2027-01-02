package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nya-owo/cloudy/internal/download"
	"github.com/nya-owo/cloudy/internal/local"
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
// thread; what it cannot fetch it leaves out, and once ctx is done it stops.
// Tests replace it.
var tagDownload = func(ctx context.Context, item download.Item) bool {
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
		if b, err := unlessDone(ctx, func() ([]byte, error) { return fetchPicture(sizedImage(pic, 800)) }); err == nil {
			tags.Cover = b
		}
	}
	if tr.Source != music.Local {
		l, err := unlessDone(ctx, func() (*music.Lyrics, error) { return sourceLyrics(tr) })
		if err == nil && l.LRC != "" {
			tags.Lyrics = l.LRC
			writeLyricsBeside(item.Path, l.LRC)
		}
	}
	return taggable && ctx.Err() == nil && download.WriteTags(item.Path, tags) == nil
}

// unlessDone is what get brings, or ctx's error once that is done, get left
// to end by itself: a quit has a second for the song under way.
func unlessDone[T any](ctx context.Context, get func() (T, error)) (T, error) {
	type answer struct {
		v   T
		err error
	}
	got := make(chan answer, 1)
	go func() {
		v, err := get()
		got <- answer{v, err}
	}()
	select {
	case a := <-got:
		return a.v, a.err
	case <-ctx.Done():
		var none T
		return none, ctx.Err()
	}
}

// writeLyricsBeside keeps lrc beside the song at path, unless there are
// lyrics by that name: the listener's own, or those of the same song in
// another format.
func writeLyricsBeside(path, lrc string) {
	f, err := os.OpenFile(download.LyricsPath(path), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return
	}
	_, err = f.WriteString(lrc)
	if closeErr := f.Close(); err != nil || closeErr != nil {
		os.Remove(f.Name())
	}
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
	m, ok, _ := matchSong(tr, false)
	return m, ok
}

// matchSong is matchDownload that says when it could not ask; streamed
// leaves out songs the source has taken down.
func matchSong(tr music.Track, streamed bool) (music.Track, bool, error) {
	artist := strings.TrimSpace(tr.ArtistNames())
	if tr.Name == "" || artist == "" || artist == "未知歌手" {
		return music.Track{}, false, nil
	}
	found, err := searchSongs(artist+" "+tr.Name, 10)
	if err != nil {
		return music.Track{}, false, err
	}
	norm := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
	for _, f := range found {
		if norm(f.Name) != norm(tr.Name) || streamed && f.TakenDown {
			continue
		}
		if tr.Duration > 0 && f.Duration > 0 && max(tr.Duration-f.Duration, f.Duration-tr.Duration) > 3000 {
			continue
		}
		for _, ar := range f.Artists {
			if ar.Name != "" && strings.Contains(norm(artist), norm(ar.Name)) {
				return f, true, nil
			}
		}
	}
	return music.Track{}, false, nil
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
		it.Tagged = tagDownload(context.Background(), it)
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
				a.saveDownloads(nil)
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
// downloading as the app quit, is downloaded once it opens again. Until
// restoreDownloadQueue picks up what was left at the last quit, that is kept
// too.
func (a *app) saveDownloadQueue() {
	fails, kept := a.dl.queue.failed, a.dl.queue.kept()
	if !a.dl.queue.restored {
		left := a.downloadsLeft()
		q := jobQueue[music.Track, songKey]{waiting: kept, failed: slices.Clone(fails)}
		q.restore(left.queue, left.failed)
		fails, kept = q.failed, q.waiting
	}
	var failed []failedDownload
	for _, f := range fails {
		failed = append(failed, failedDownload{legacy.Saved{Track: f.item}, f.reason})
	}
	queue := make([]legacy.Saved, len(kept))
	for i, t := range kept {
		queue[i].Track = t
	}
	path := a.downloadQueuePath()
	if store.Path(path) == path {
		recordWrites.save(path, func() { saveQueueFile(path, queue, failed) })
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
	recordWrites.save(path, func() { store.Save(path, current, old) })
}

// restoreDownloadQueue picks the queue up where the app left it, once the
// listener's session is back: the songs they may download depend on it.
func (a *app) restoreDownloadQueue() {
	q := &a.dl.queue
	if q.restored {
		a.pumpDownload() // the network, or the account, is back
		return
	}
	left := a.downloadsLeft()
	q.restored, a.dl.left = true, nil
	if len(left.queue) == 0 && len(left.failed) == 0 {
		return
	}
	q.restore(left.queue, left.failed)
	if len(left.queue) > 0 {
		a.toast = "继续下载上次没完成的歌曲"
	}
	a.pumpDownload()
	a.redraw()
}

// leftDownloads is the queue of downloads as the app left it.
type leftDownloads struct {
	queue  []music.Track
	failed []failedJob[music.Track]
}

// downloadsLeft reads the queue left at the last quit, once: a song queued
// before it is picked up is then kept in the same file.
func (a *app) downloadsLeft() leftDownloads {
	if a.dl.left == nil {
		queue, failed := readDownloadsLeft(a.downloadQueuePath())
		a.dl.left = &leftDownloads{queue, failed}
	}
	return *a.dl.left
}

func readDownloadsLeft(path string) (queue []music.Track, failed []failedJob[music.Track]) {
	if dest := store.Path(path); dest != path {
		var kept store.DownloadQueue
		if store.ReadJSON(dest, &kept) != nil {
			return nil, nil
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
			return nil, nil
		}
		for _, t := range kept.Queue {
			queue = append(queue, t.Track)
		}
		for _, f := range kept.Failed {
			failed = append(failed, failedJob[music.Track]{f.Track.Track, f.Reason})
		}
	}
	return queue, failed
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

// songFolders are the songs of the folders some are deleted from, each read
// once, however many go: by their name in lower case, the formats there are.
type songFolders map[string]map[string]map[string]bool

func nameAndFormat(path string) (name, ext string) {
	name = strings.ToLower(filepath.Base(path))
	ext = filepath.Ext(name)
	return strings.TrimSuffix(name, ext), ext
}

func (f songFolders) formats(path string) map[string]bool {
	dir := filepath.Dir(path)
	songs, read := f[dir]
	if !read {
		songs = map[string]map[string]bool{}
		files, _ := os.ReadDir(dir)
		for _, e := range files {
			if name, ext := nameAndFormat(e.Name()); local.Playable(ext) {
				if songs[name] == nil {
					songs[name] = map[string]bool{}
				}
				songs[name][ext] = true
			}
		}
		f[dir] = songs
	}
	name, _ := nameAndFormat(path)
	return songs[name]
}

// remove deletes a downloaded song, and once it is gone what was written
// beside it: its lyrics. A song in use by another program stays, and its
// lyrics with it; so do lyrics another song of that name is left with, and
// those that are not Cloudy's.
func (f songFolders) remove(path string) error {
	lrc := download.LyricsPath(path)
	ours := wroteLyrics(path, lrc)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	if !ours {
		return nil
	}
	formats := f.formats(path)
	_, ext := nameAndFormat(path)
	delete(formats, ext)
	if len(formats) == 0 {
		os.Remove(lrc)
	}
	return nil
}

// wroteLyrics reports whether the lyrics at lrc are what Cloudy wrote beside
// the song at path: the same as in its tags, or, where they hold none, as in
// a format it writes no tags in, there within minutes of the song.
func wroteLyrics(path, lrc string) bool {
	b, err := os.ReadFile(lrc)
	if err != nil {
		return false
	}
	if download.Taggable(path) {
		if in := local.LyricsOf(path); in != "" {
			return strings.TrimSpace(string(b)) == in
		}
	}
	beside, err := os.Stat(lrc)
	song, songErr := os.Stat(path)
	if err != nil || songErr != nil {
		return false
	}
	after := beside.ModTime().Sub(song.ModTime())
	return after > -2*time.Second && after < 5*time.Minute
}

// dropEmptyDownloadDirs takes away the folders a deleted song left empty,
// up to the download folder: laid out in folders of its artist or album
// (#83), they would stay behind. A folder with anything in it stays.
func dropEmptyDownloadDirs(root, path string) {
	for dir := filepath.Dir(path); pathWithin(root, dir) && downloadPathKey(dir) != downloadPathKey(root); dir = filepath.Dir(dir) {
		if os.Remove(dir) != nil {
			return
		}
	}
}
