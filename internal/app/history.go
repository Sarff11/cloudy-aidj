package app

import (
	"errors"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/store"
	"github.com/nya-owo/cloudy/internal/store/legacy"
)

// What the listener played in Cloudy on this computer is kept in
// history.json in the user data directory, the latest first, each song
// once, as the 最近播放 page lists it. A song counts once it is heard for
// a while, or to its end: one skipped past is not played.

// playedSong is a song played, and when it was last.
type playedSong struct {
	Track legacy.Saved `json:"track"`
	At    int64        `json:"at"` // Unix milliseconds
}

// historyLimit is how many songs are kept, and historyAfter how long one
// is heard before it counts.
const (
	historyLimit = 500
	historyAfter = 10 * time.Second
)

// historyPath is where the songs played are kept; tests replace it.
var historyPath = func() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "history.json"), nil
}

// addPlayed puts t at the head of played, taking it out from further down,
// and keeps the list to historyLimit. Songs tell apart by their source and
// ID, an episode by its own, and a file of the listener's by its path's.
func addPlayed(played []playedSong, t music.Track, at time.Time) []playedSong {
	key := t.Key()
	out := make([]playedSong, 0, min(len(played)+1, historyLimit))
	out = append(out, playedSong{Track: legacy.Saved{Track: t}, At: at.UnixMilli()})
	for _, p := range played {
		if len(out) == historyLimit {
			break
		}
		if p.Track.Key() != key {
			out = append(out, p)
		}
	}
	return out
}

// loadHistory reads the songs played, once.
func (a *app) loadHistory() {
	r := &a.recent
	if r.loaded {
		return
	}
	r.loaded = true
	path, err := historyPath()
	if err != nil {
		return
	}
	r.played = readPlayed(path)
}

// remember adds a song the listener moved on from, or heard to its end, to
// the songs played, if they heard enough of it.
func (a *app) remember(t music.Track, played time.Duration, ended bool) {
	if !ended && played < historyAfter || !legacy.Storable(t) && !canSaveTrack(historyPath) {
		return
	}
	a.loadHistory()
	a.recent.played = addPlayed(a.recent.played, t, time.Now())
	a.recent.invalidate()
	a.saveHistory()
	a.redraw()
}

// clearHistory forgets the songs played.
func (a *app) clearHistory() {
	a.recent.played, a.recent.loaded = nil, true
	a.recent.invalidate()
	a.saveHistory()
}

// saveHistory writes the songs played, off the main thread.
func (a *app) saveHistory() {
	current, old := playedRecords(a.recent.played)
	path, err := historyPath()
	if err != nil {
		return
	}
	recordWrites.save(path, func() { store.Save(path, current, old) })
}

func (r *recentState) invalidate() {
	r.tracks, r.shown = nil, nil
}

// recentSongs are the songs the 最近播放 page lists: the one playing,
// though it has not counted yet, then those played.
// They are made again only as the songs played or the one playing change.
func (a *app) recentSongs() []music.Track {
	a.loadHistory()
	r := &a.recent
	if r.tracks == nil {
		r.tracks = make([]music.Track, len(r.played))
		for i, p := range r.played {
			r.tracks[i] = p.Track.Track
		}
		r.tracks = withPrivileges(r.tracks, a.privKnown)
	}
	cur := a.pl.Current()
	if cur == nil {
		return r.tracks
	}
	key := cur.Key()
	if r.shown != nil && r.shownCur == key {
		r.shown[0] = *cur
		return r.shown
	}
	out := make([]music.Track, 1, len(r.tracks)+1)
	out[0] = *cur
	for _, t := range r.tracks {
		if t.Key() != key {
			out = append(out, t)
		}
	}
	r.shown, r.shownCur = out, key
	return out
}

func canSaveTrack(path func() (string, error)) bool {
	p, err := path()
	return err == nil && store.Path(p) != p
}

func readPlayed(path string) []playedSong {
	var songs []playedSong
	if dest := store.Path(path); dest != path {
		var records []store.HistoryEntry
		err := store.ReadJSON(dest, &records)
		if !errors.Is(err, store.ErrCorrupt) {
			for _, e := range records {
				songs = append(songs, playedSong{legacy.Saved(e.Track), e.At})
			}
			return songs
		}
		// The copy for an older Cloudy has the songs of NetEase still.
	}
	if store.ReadJSON(path, &songs) != nil {
		return nil
	}
	return songs
}

func playedRecords(songs []playedSong) ([]store.HistoryEntry, []playedSong) {
	var current []store.HistoryEntry
	var old []playedSong
	for _, e := range songs {
		current = append(current, store.HistoryEntry{Track: store.StoredTrack(e.Track), At: e.At})
		if legacy.Storable(e.Track.Track) {
			old = append(old, e)
		}
	}
	return current, old
}
