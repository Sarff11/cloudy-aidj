package app

import (
	"slices"
	"sync"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// likeEdit keeps a song in its old position if an unlike is refused. Rapid
// clicks change desired while the requests for this song run in order.
type likeEdit struct {
	track                    music.Track
	confirmed, desired, busy bool
	positions                map[music.Ref]int
	timer                    *time.Timer
}

const (
	likeDebounce   = 400 * time.Millisecond
	likeRequestGap = time.Second
)

// newLikeEdit is the edit of the heart of tr, a song of the account's
// source.
func (a *app) newLikeEdit(tr *music.Track) *likeEdit {
	e := &likeEdit{track: *tr, confirmed: a.liked[tr.Ref()], positions: map[music.Ref]int{}}
	for ref, pl := range a.playlists {
		if a.isLikedPlaylist(ref) {
			e.positions[ref] = slices.IndexFunc(pl.Tracks, func(t music.Track) bool { return t.Ref() == tr.Ref() && !t.IsEpisode() })
		}
	}
	return e
}

func (a *app) editLike(tr *music.Track) { a.editLikeTo(tr, !a.liked[tr.Ref()]) }

// editLikeTo gives or takes back the heart of tr.
func (a *app) editLikeTo(tr *music.Track, like bool) {
	id := tr.Ref()
	if a.likeEdits == nil {
		a.likeEdits = map[music.Ref]*likeEdit{}
	}
	e := a.likeEdits[id]
	if e == nil {
		e = a.newLikeEdit(tr)
		// The heart shown may be one a batch has not told the source of.
		for _, b := range a.likeBatches {
			if had, sending := b.drop(id); had {
				e.confirmed, e.busy = !b.like, sending
			}
		}
		a.likeEdits[id] = e
	}
	e.desired = like
	a.applyLike(e, like)
	a.sendLike(id, e)
}

// likeBatch is the songs of a batch whose hearts are still to be told to the
// source, which its own goroutine does one by one. One the listener changes
// again meanwhile leaves it, and goes on as a likeEdit.
type likeBatch struct {
	like bool

	mu   sync.Mutex
	left map[music.Ref]bool // true while its request runs
}

// inLikeBatch reports whether a batch has yet to finish with the song id.
func (a *app) inLikeBatch(id music.Ref) bool {
	return slices.ContainsFunc(a.likeBatches, func(b *likeBatch) bool {
		b.mu.Lock()
		defer b.mu.Unlock()
		_, ok := b.left[id]
		return ok
	})
}

// send reports whether the song id is still to be sent, and takes it to be.
func (b *likeBatch) send(id music.Ref) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, ok := b.left[id]
	if ok {
		b.left[id] = true
	}
	return ok
}

// drop takes the song id off the batch: whether it had it, and whether its
// request runs, whose answer the batch still hands on.
func (b *likeBatch) drop(id music.Ref) (had, sending bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	sending, had = b.left[id]
	delete(b.left, id)
	return had, sending
}

func (a *app) sendLike(id music.Ref, e *likeEdit) {
	if e.timer != nil {
		e.timer.Stop()
		e.timer = nil
	}
	if e.busy {
		return
	}
	if e.desired == e.confirmed {
		delete(a.likeEdits, id)
		return
	}
	// A burst is one desired state, rather than a string of requests that
	// can rate-limit the account. The heart still responds immediately.
	gen := a.accountGen
	e.timer = time.AfterFunc(likeDebounce, func() {
		a.post(func() {
			if gen == a.accountGen {
				a.flushLike(id, e, time.Now())
			}
		})
	})
}

func (a *app) flushLike(id music.Ref, e *likeEdit, now time.Time) {
	if a.likeEdits[id] != e || e.busy {
		return
	}
	if e.timer != nil {
		e.timer.Stop()
		e.timer = nil
	}
	if e.desired == e.confirmed {
		delete(a.likeEdits, id)
		return
	}
	if wait := a.likeNext.Sub(now); wait > 0 {
		gen := a.accountGen
		e.timer = time.AfterFunc(wait, func() {
			a.post(func() {
				if gen == a.accountGen {
					a.flushLike(id, e, time.Now())
				}
			})
		})
		return
	}
	e.busy = true
	a.likeNext = now.Add(likeRequestGap)
	gen, like := a.accountGen, e.desired
	go func() {
		err := likeSong(e.track, like)
		a.post(func() {
			if a.likeEdits[id] == e {
				a.likeAnswered(gen, id, like, err)
			}
		})
	}()
}

// applyLike changes just the liked lists' songs. Their object, route,
// scroll state, sorting and search survive, as does the player's queue.
func (a *app) applyLike(e *likeEdit, like bool) {
	id, song := e.track.Ref(), e.track.ID
	if id.Source != accountSource() || a.liked[id] == like {
		return
	}
	a.setLiked(id, like)
	a.likeRevision++
	a.librarySync.at = time.Now()
	delta := -1
	if like {
		delta = 1
	}
	for i := range a.mine {
		if a.mine[i].Fixed {
			a.mine[i].TrackCount = max(0, a.mine[i].TrackCount+delta)
		}
	}
	for pid, pl := range a.playlists {
		if !a.isLikedPlaylist(pid) {
			continue
		}
		oldCount := max(pl.TrackCount, len(pl.Tracks))
		at := slices.IndexFunc(pl.Tracks, func(t music.Track) bool { return t.Ref() == id && !t.IsEpisode() })
		if like && at < 0 {
			pos, known := e.positions[pid]
			if !known || pos < 0 {
				pos = 0
			}
			pl.Tracks = slices.Insert(slices.Clone(pl.Tracks), min(pos, len(pl.Tracks)), e.track)
			pl.TrackIDs = slices.Insert(slices.Clone(pl.TrackIDs), min(pos, len(pl.TrackIDs)), song)
		} else if !like && at >= 0 {
			pl.Tracks = slices.Delete(slices.Clone(pl.Tracks), at, at+1)
			// TrackIDs can include songs that have not loaded yet.
			index := at
			if index >= len(pl.TrackIDs) || pl.TrackIDs[index] != song {
				index = slices.Index(pl.TrackIDs, song)
			}
			if index >= 0 {
				pl.TrackIDs = slices.Delete(slices.Clone(pl.TrackIDs), index, index+1)
			}
		}
		pl.TrackCount = max(0, oldCount+delta)
		if a.playlistAt == nil {
			a.playlistAt = map[music.Ref]time.Time{}
		}
		a.playlistAt[pid] = time.Now()
	}
}
