package app

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"time"

	"github.com/egoist/mygo"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/store"
	"github.com/nya-owo/cloudy/internal/store/legacy"
)

// Where each playlist was left (#145): a playlist played, then left for
// other songs, offers to go on from the song it was left at, and from
// where in it, as its page's play button says 继续播放. The places are kept
// in resume.json in the user data directory. The current queue's playlist
// source belongs to session.json, where it is saved together with the queue.

type listSpot = store.ResumeSpot

// resumeState is what the app knows of where playlists were left.
type resumeState struct {
	spots  map[music.Ref]listSpot // by playlist
	from   music.Ref              // the playlist the queue plays, or none
	songs  savedMap[bool]         // that playlist's songs
	gen    int                    // the player's queue generation from was found for
	saved  string                 // resume.json as last kept
	loaded bool
}

// resumeSource identifies the playlist and its original songs, excluding
// other tracks added to the queue later.
type resumeSource struct {
	ID    int64          `json:"id"`
	Songs savedMap[bool] `json:"songs"`
}

// resumeKeep is how many playlists' places are kept, the latest left, and
// resumeFor how long.
const (
	resumeKeep = 200
	resumeFor  = 60 * 24 * time.Hour
)

var resumePath = func() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "resume.json"), nil
}

// loadResume reads the places kept, once.
func (a *app) loadResume() {
	r := &a.resume
	if r.loaded {
		return
	}
	r.loaded = true
	r.spots = map[music.Ref]listSpot{}
	path, err := resumePath()
	if err != nil {
		return
	}
	var b json.RawMessage
	if store.ReadJSON(store.Path(path), &b) != nil {
		return
	}
	if store.Path(path) == path {
		var old legacy.Resume
		if json.Unmarshal(b, &old) != nil {
			return
		}
		for id, spot := range old.Spots {
			r.spots[legacy.Ref(id)] = listSpot{Song: legacy.SongRef(spot.Song), At: spot.At, When: spot.When}
		}
	} else {
		var f store.Resume
		if json.Unmarshal(b, &f) != nil {
			return
		}
		if f.Spots != nil {
			r.spots = f.Spots
		}
	}
	r.saved = string(b)
}

// saveResume keeps the places, if they changed, the oldest dropped.
func (a *app) saveResume() {
	r := &a.resume
	if !r.loaded {
		return
	}
	pruneSpots(r.spots, time.Now())
	path, err := resumePath()
	if err != nil {
		return
	}
	old := legacy.Resume{Spots: make(map[int64]legacy.ResumeSpot)}
	for id, spot := range r.spots {
		if id.Source == music.NetEase && keepsSetting(spot.Song) {
			old.Spots[neteaseNum(id.ID)] = legacy.ResumeSpot{Song: neteaseNum(spot.Song.ID), At: spot.At, When: spot.When}
		}
	}
	var data any = store.Resume{Spots: r.spots}
	if store.Path(path) == path {
		data = old
	}
	b, err := json.Marshal(data)
	if err != nil || string(b) == r.saved {
		return
	}
	was := r.saved
	r.saved = string(b)
	recordWrites.save(path, func() {
		if store.Save(path, json.RawMessage(b), old) != nil {
			a.notSaved(&r.saved, string(b), was)
		}
	})
}

// pruneSpots drops the places too old to go back to, and those beyond the
// latest resumeKeep.
func pruneSpots(spots map[music.Ref]listSpot, now time.Time) {
	type kept struct {
		id   music.Ref
		when int64
	}
	var all []kept
	for id, s := range spots {
		if now.Sub(time.Unix(s.When, 0)) > resumeFor {
			delete(spots, id)
			continue
		}
		all = append(all, kept{id, s.When})
	}
	if len(all) <= resumeKeep {
		return
	}
	slices.SortFunc(all, func(x, y kept) int { return int(y.when - x.when) })
	for _, k := range all[resumeKeep:] {
		delete(spots, k.id)
	}
}

// followResume hears that playback changed: it finds which playlist a new
// queue plays, and notes where in it playback is.
func (a *app) followResume() {
	r := &a.resume
	if a.pl.Current() == nil {
		r.from, r.songs = music.Ref{}, nil
		return
	}
	if gen := a.pl.RadioGeneration(); gen != r.gen {
		r.gen = gen
		a.findResumeList()
	}
	a.noteSpot()
}

// findResumeList finds the playlist the queue is, played on its page: or
// the one it was, a song played now put in it, or none.
func (a *app) findResumeList() {
	r := &a.resume
	if a.pl.Radio() != "" {
		r.from, r.songs = music.Ref{}, nil
		return
	}
	if a.route.page == pagePlaylist {
		pl, from := a.playlists[a.route.ref], a.route.ref
		sameSong := func(x, y music.Track) bool { return x.Ref() == y.Ref() }
		if pl != nil && !from.IsZero() && slices.EqualFunc(a.pl.Queue(), pl.Tracks, sameSong) {
			r.from, r.songs = from, songIDs(pl.Tracks)
			return
		}
	}
	if !r.from.IsZero() && !queueHolds(a.pl.Queue(), r.songs) {
		r.from, r.songs = music.Ref{}, nil
	}
}

// queueHolds reports whether all of songs are in the queue still.
func queueHolds(queue []music.Track, songs savedMap[bool]) bool {
	found := 0
	seen := map[music.Ref]bool{}
	for i := range queue {
		id := queue[i].Ref()
		if songs[id] && !seen[id] {
			seen[id] = true
			found++
		}
	}
	return found > 0 && found == len(songs)
}

func songIDs(tracks []music.Track) savedMap[bool] {
	ids := make(savedMap[bool], len(tracks))
	for i := range tracks {
		if tracks[i].ID != "" {
			ids[tracks[i].Ref()] = true
		}
	}
	return ids
}

// noteSpot notes where the playlist the queue plays is, if a song of it
// plays: a song played now in its midst says nothing of where it is.
func (a *app) noteSpot() {
	r := &a.resume
	cur := a.pl.Current()
	if r.from.IsZero() || r.gen != a.pl.RadioGeneration() || cur == nil || !r.songs[cur.Ref()] {
		return
	}
	a.loadResume()
	r.spots[r.from] = listSpot{Song: cur.Ref(), At: a.pl.Position().Milliseconds(), When: time.Now().Unix()}
}

// resumeAt is where pl goes on from, if it was left: the song, as where
// it is in pl's songs, and how far into it. A playlist that plays, or was
// left at its start or its end, has none.
func (a *app) resumeAt(ref music.Ref, pl *music.Playlist) (int, time.Duration, bool) {
	id := ref
	if pl == nil || id.IsZero() || a.resume.from == id {
		return 0, 0, false
	}
	a.loadResume()
	s, ok := a.resume.spots[id]
	if !ok || time.Since(time.Unix(s.When, 0)) > resumeFor {
		return 0, 0, false
	}
	return spotIn(pl.Tracks, s)
}

// spotIn finds s in tracks: a song nearly over goes on with the next that
// plays, and none is left at the first song's start.
func spotIn(tracks []music.Track, s listSpot) (int, time.Duration, bool) {
	song := s.Song
	i := slices.IndexFunc(tracks, func(t music.Track) bool { return t.Ref() == song && !t.IsEpisode() })
	if i < 0 {
		return 0, 0, false
	}
	at := time.Duration(s.At) * time.Millisecond
	if n := tracks[i].Length(); n > 0 && at > n-8*time.Second {
		i, at = i+1, 0
		for i < len(tracks) && tracks[i].Unavailable {
			i++
		}
		if i >= len(tracks) {
			return 0, 0, false
		}
	}
	if at < 3*time.Second {
		at = 0
	}
	first := slices.IndexFunc(tracks, func(t music.Track) bool { return !t.Unavailable })
	if i == max(first, 0) && at < 10*time.Second {
		return 0, 0, false
	}
	if tracks[i].Unavailable {
		return 0, 0, false
	}
	return i, at, true
}

// resumeList plays pl from where it was left, as the mode is.
func (a *app) resumeList(pl *music.Playlist, i int, at time.Duration) {
	a.pl.PlayQueueAt(pl.Tracks, i, at)
}
