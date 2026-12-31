package app

import (
	"errors"
	"reflect"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

const personalRefreshGap = 5 * time.Second

var (
	fetchPlaylist          = sourcePlaylist
	fetchLiked             = accountLikedIDs
	fetchPersonalPlaylists = accountPlaylists
)

// accountLikedIDs are all the songs uid likes, at the account's source.
func accountLikedIDs(uid int64) ([]music.Ref, error) {
	ctx, cancel := sourceContext()
	defer cancel()
	var ids []string
	err := error(music.ErrUnsupported)
	if lib := accountExtensions().Library; lib != nil {
		ids, err = lib.LikedIDs(ctx, accountUser(uid))
	}
	// Without a library, or one that leaves them to the source itself.
	if errors.Is(err, music.ErrUnsupported) {
		ids, err = baseLikedIDs(ctx)
	}
	if err != nil {
		return nil, err
	}
	out := make([]music.Ref, 0, len(ids))
	for _, id := range ids {
		if id != "" {
			out = append(out, music.Ref{Source: accountSource(), ID: id})
		}
	}
	return out, nil
}

type librarySync struct {
	at     time.Time
	busy   bool
	pollAt time.Time
}

type libraryReply struct {
	liked              []music.Ref
	made, saved        []music.Playlist
	likesErr, listsErr error
}

// freshenPersonal checks changes made on another device without emptying
// any page. Focus and re-entry share a short throttle.
func (a *app) freshenPersonal() {
	a.freshenHome()
	a.refreshLibrary(time.Now())
	if a.route.page == pagePlaylist {
		a.loadPlaylist(a.route.ref, false)
	}
}

func (a *app) pollPersonal(now time.Time) {
	if now.Sub(a.librarySync.pollAt) < 30*time.Second {
		return
	}
	a.librarySync.pollAt = now
	a.freshenHome()
	a.refreshLibrary(now)
	if a.route.page == pagePlaylist && a.playlistStale(a.route.ref, now) {
		a.loadPlaylist(a.route.ref, false)
	}
}

// playlistWhole is how long the playlist showing is taken for as it came,
// while the lists of the listener's say nothing else.
const playlistWhole = 5 * time.Minute

// playlistStale reports whether the playlist showing is worth asking for
// again, which brings all of its songs: the lists of the listener's playlists
// count others in it, or it came a while ago.
func (a *app) playlistStale(ref music.Ref, now time.Time) bool {
	pl := a.playlists[ref]
	if pl == nil || now.Sub(a.playlistAt[ref]) >= playlistWhole {
		return true
	}
	for _, lists := range [][]music.Playlist{a.mine, a.saved} {
		for i := range lists {
			if listRef(&lists[i]) == ref {
				return lists[i].TrackCount != pl.TrackCount
			}
		}
	}
	return false
}

func (a *app) refreshLibrary(now time.Time) {
	if a.profile == nil || a.win == nil || a.librarySync.busy || len(a.likeEdits) != 0 || len(a.likeBatches) != 0 || now.Sub(a.librarySync.at) < personalRefreshGap {
		return
	}
	a.librarySync.busy, a.librarySync.at = true, now
	uid, gen, revision := a.uid(), a.accountGen, a.likeRevision
	go func() {
		var r libraryReply
		r.liked, r.likesErr = fetchLiked(uid)
		r.made, r.saved, r.listsErr = fetchPersonalPlaylists(uid)
		a.post(func() { a.libraryAnswered(gen, revision, r) })
	}()
}

func (a *app) libraryAnswered(gen, revision int, r libraryReply) {
	if gen != a.accountGen || a.profile == nil {
		return
	}
	a.librarySync.busy = false
	// A heart changed after this request started. Keep that newer state,
	// including its playlist edits, until the next quiet refresh.
	if revision != a.likeRevision || len(a.likeEdits) != 0 || len(a.likeBatches) != 0 {
		return
	}
	if r.likesErr == nil {
		a.liked = make(map[music.Ref]bool, len(r.liked))
		for _, id := range r.liked {
			a.liked[id] = true
		}
		a.heartsGone(a.liked, time.Now())
	}
	// The same lists again leave the sidebar as it is, and a playlist being
	// dragged there stays in hand: the next refresh has what changed.
	if r.listsErr == nil && a.mineSidebar.drag == "" {
		if !reflect.DeepEqual(a.mine, r.made) {
			a.mine = r.made
		}
		if !reflect.DeepEqual(a.saved, r.saved) {
			a.saved = r.saved
		}
	}
}

func (a *app) isLikedPlaylist(id music.Ref) bool {
	if id.Source != accountSource() {
		return false
	}
	if pl := a.playlists[id]; pl != nil && pl.Fixed {
		return true
	}
	for i := range a.mine {
		if pl := &a.mine[i]; listRef(pl) == id && pl.Fixed {
			return true
		}
	}
	return false
}
