package app

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// Changing the order of the songs of the listener's own playlists, by
// dragging them in the playlist's page (ui_song_drag.go). The page shows it
// at once, then the playlist's source is told, one move at a time; refused,
// the page goes back to what the source has.

// movePlaylistSongs moves songs with the playlist's source; tests replace
// it.
var movePlaylistSongs = moveSourceSongs

// moveSourceSongs sends a single move through the playlist's library:
// songs to before the song before, "" for the end. It answers the
// playlist's songs in their new order.
func moveSourceSongs(ref music.Ref, songs []string, before string) ([]string, error) {
	lib := sourceExtensions(ref).Library
	if lib == nil {
		return nil, music.ErrUnsupported
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return lib.MoveTracks(ctx, ref.ID, songs, before)
}

// moveIDs is ids with those of moving taken out and put, in the order of
// moving, before the one before, or at the end for "". False when before
// is not in it.
func moveIDs(ids, moving []string, before string) ([]string, bool) {
	in := make(map[string]bool, len(ids))
	for _, id := range ids {
		in[id] = true
	}
	move := make(map[string]bool, len(moving))
	var put []string
	for _, id := range moving {
		if in[id] && !move[id] {
			move[id] = true
			put = append(put, id)
		}
	}
	rest := slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return move[id] })
	at := len(rest)
	if before != "" {
		if at = slices.Index(rest, before); at < 0 {
			return nil, false
		}
	}
	return slices.Insert(rest, at, put...), true
}

// An orderMove is songs to move to before another, or to the end for "".
type orderMove struct {
	songs  []string
	before string
}

// An orderEdit is the moves of a playlist its source has not answered yet,
// the first on its way, and its songs before them.
type orderEdit struct {
	moves  []orderMove
	before []music.Track
}

// orderedHere reports whether the listener may change the order of playlist
// ref: one they made, or their liked songs, once no heart is on its way,
// which the source's list may not have yet.
func (a *app) orderedHere(ref music.Ref) bool {
	for i := range a.mine {
		if pl := &a.mine[i]; listRef(pl) == ref {
			return !pl.Fixed || len(a.likeEdits) == 0 && len(a.likeBatches) == 0
		}
	}
	return false
}

// orderable returns the playlist the page shows if the songs listed can be
// dragged to another place in it: the listener's own, all of it, in its own
// order.
func (a *app) orderable(tracks []music.Track) *music.Playlist {
	if a.route.page != pagePlaylist || !a.orderedHere(a.route.ref) || sourceExtensions(a.route.ref).Library == nil || len(tracks) < 2 {
		return nil
	}
	v := &a.plView
	if v.sort != 0 || v.album != "" || strings.TrimSpace(v.query) != "" {
		return nil
	}
	pl := a.playlists[a.route.ref]
	if pl == nil || len(pl.Tracks) != len(tracks) {
		return nil
	}
	return pl
}

// moveSongs moves songs of the listener's playlist ref to before the song
// before, or to the end for "", and tells its source.
func (a *app) moveSongs(ref music.Ref, songs []string, before string) {
	pl := a.playlists[ref]
	if pl == nil || len(songs) == 0 || sourceExtensions(ref).Library == nil {
		return
	}
	was := pl.Tracks
	if !reorderTracks(pl, songs, before) {
		return
	}
	a.orderRevision++
	if a.playlistAt == nil {
		a.playlistAt = map[music.Ref]time.Time{}
	}
	a.playlistAt[ref] = time.Now()
	if a.orderEdits == nil {
		a.orderEdits = map[music.Ref]*orderEdit{}
	}
	e := a.orderEdits[ref]
	if e == nil {
		e = &orderEdit{before: was}
		a.orderEdits[ref] = e
	}
	e.moves = append(e.moves, orderMove{songs, before})
	if len(e.moves) == 1 {
		a.sendMove(ref, e)
	}
	a.redraw()
}

// reorderTracks moves songs in pl, as listed, and reports whether that
// changed their order. Its list is a new one: the player may be playing the
// old.
func reorderTracks(pl *music.Playlist, songs []string, before string) bool {
	ids := make([]string, len(pl.Tracks))
	at := make(map[string]int, len(ids))
	for i := range pl.Tracks {
		ids[i] = pl.Tracks[i].ID
		at[ids[i]] = i
	}
	order, ok := moveIDs(ids, songs, before)
	if !ok || slices.Equal(order, ids) {
		return false
	}
	tracks := make([]music.Track, len(order))
	for i, id := range order {
		tracks[i] = pl.Tracks[at[id]]
	}
	pl.Tracks = tracks
	return true
}

// sendMove tells the source the first of the moves of playlist ref.
func (a *app) sendMove(ref music.Ref, e *orderEdit) {
	gen, ends, m := a.accountGen, a.loginEnds(), e.moves[0]
	go func() {
		// Not as another account.
		select {
		case <-ends:
			return
		default:
		}
		order, err := movePlaylistSongs(ref, m.songs, m.before)
		a.post(func() {
			if gen == a.accountGen && a.orderEdits[ref] == e {
				a.moveAnswered(ref, e, order, err)
			}
		})
	}()
}

// moveAnswered goes on with the moves of playlist ref, or gives them up.
func (a *app) moveAnswered(ref music.Ref, e *orderEdit, order []string, err error) {
	pl := a.playlists[ref]
	if err != nil {
		delete(a.orderEdits, ref)
		if pl != nil {
			pl.Tracks = inOrderOf(pl.Tracks, e.before)
			a.orderRevision++
		}
		a.toast = "调整顺序失败，已恢复原来的顺序"
		a.reloadOrder(ref)
		return
	}
	e.moves = e.moves[1:]
	if len(e.moves) > 0 {
		a.sendMove(ref, e)
		return
	}
	delete(a.orderEdits, ref)
	if pl != nil && !listedIn(pl.Tracks, order) {
		// Changed elsewhere meanwhile.
		a.reloadOrder(ref)
	}
	// The sidebar's covers may have changed.
	if a.profile != nil {
		a.loadMine(a.uid())
	}
}

// inOrderOf is tracks in the order before has them, those it has not, as
// liked meanwhile, first.
func inOrderOf(tracks, before []music.Track) []music.Track {
	at := make(map[string]int, len(before))
	for i := range before {
		at[before[i].ID] = i + 1
	}
	out := slices.Clone(tracks)
	slices.SortStableFunc(out, func(x, y music.Track) int { return at[x.ID] - at[y.ID] })
	return out
}

// reloadOrder asks for playlist ref again, its songs staying meanwhile.
func (a *app) reloadOrder(ref music.Ref) {
	delete(a.playlistAt, ref)
	a.askPlaylist(ref)
}

// listedIn reports whether tracks are in order, songs of it that are not
// listed aside.
func listedIn(tracks []music.Track, order []string) bool {
	i := 0
	for _, id := range order {
		if i < len(tracks) && tracks[i].ID == id {
			i++
		}
	}
	return i == len(tracks)
}
