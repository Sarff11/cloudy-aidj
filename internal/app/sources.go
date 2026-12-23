package app

import (
	"cmp"
	"context"
	"errors"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// sources are the plugins' sources, as startPlugins registers them.
var sources = &music.Sources{}

// accountUID is NetEase's number of the listener signed in, 0 for none,
// for the source to know whose library it reads.
var accountUID atomic.Int64

// sourceLyrics asks t's source for its lyrics, giving it a while.
func sourceLyrics(t music.Track) (*music.Lyrics, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return sources.Lyrics(music.WithTracks(ctx, t), t.Ref())
}

// neteaseRef names a resource returned by the numeric NetEase APIs.
func neteaseRef(id int64) music.Ref {
	if id == 0 {
		return music.Ref{}
	}
	return music.Ref{Source: music.NetEase, ID: strconv.FormatInt(id, 10)}
}

// neteaseNum is NetEase's number in id, 0 for none: for the files and the
// automation protocol that keep NetEase's numbers.
func neteaseNum(id string) int64 {
	n, _ := strconv.ParseInt(id, 10, 64)
	return n
}

// sourceLike likes song, or no longer does, with its source.
func sourceLike(song music.Track, on bool) error {
	return sourceHeart(song.Ref(), func(ctx context.Context, src music.Source) error {
		return src.Like(music.WithTracks(ctx, song), song.ID, on)
	})
}

// sourceLikeEpisode takes the episode's own reference, not its sound's.
func sourceLikeEpisode(ref music.Ref, on bool) error {
	return sourceHeart(ref, func(ctx context.Context, src music.Source) error { return src.LikeEpisode(ctx, ref.ID, on) })
}

func sourceHeart(ref music.Ref, set func(context.Context, music.Source) error) error {
	src, err := sources.Of(ref)
	if err != nil {
		return err
	}
	if ref.IsZero() {
		return music.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return set(ctx, src)
}

// sourceEditTracks checks the whole selection before handing any IDs to the playlist's source.
func sourceEditTracks(list music.Ref, tracks []music.Track, add bool) error {
	src, err := sources.Of(list)
	if err != nil {
		return err
	}
	if list.IsZero() {
		return music.ErrUnavailable
	}
	ids := make([]string, len(tracks))
	for i, t := range tracks {
		r := t.Ref()
		if r.Source != list.Source {
			return music.ErrWrongSource
		}
		if r.IsZero() {
			return music.ErrUnavailable
		}
		ids[i] = r.ID
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ctx = music.WithTracks(ctx, tracks...)
	if add {
		return src.AddToPlaylist(ctx, list.ID, ids)
	}
	return src.RemoveFromPlaylist(ctx, list.ID, ids)
}

func addSourceTracks(list music.Ref, tracks []music.Track) error {
	return sourceEditTracks(list, tracks, true)
}
func removeSourceTracks(list music.Ref, tracks []music.Track) error {
	return sourceEditTracks(list, tracks, false)
}

// sourceCall gives f ref's source, and a while.
func sourceCall(ref music.Ref, f func(ctx context.Context, src music.Source) error) error {
	src, err := sources.Of(ref)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return f(ctx, src)
}

func renameSourcePlaylist(ref music.Ref, name string) error {
	return sourceCall(ref, func(ctx context.Context, src music.Source) error { return src.RenamePlaylist(ctx, ref.ID, name) })
}

func deleteSourcePlaylist(ref music.Ref) error {
	return sourceCall(ref, func(ctx context.Context, src music.Source) error { return src.DeletePlaylist(ctx, ref.ID) })
}

func saveSourcePlaylist(ref music.Ref, on bool) error {
	return sourceCall(ref, func(ctx context.Context, src music.Source) error { return src.SavePlaylist(ctx, ref.ID, on) })
}

// createAccountPlaylist makes a playlist at the account's source.
func createAccountPlaylist(name string) (*music.Playlist, error) {
	var pl *music.Playlist
	err := sourceCall(accountRef(""), func(ctx context.Context, src music.Source) (err error) {
		pl, err = src.CreatePlaylist(ctx, name)
		return err
	})
	if err == nil && (pl == nil || pl.ID == "") {
		err = music.ErrUnavailable
	}
	return pl, err
}

// accountPlaylists are those the listener uid made and saved, at the
// account's source.
func accountPlaylists(uid int64) (made, saved []music.Playlist, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if lib := accountExtensions().Library; lib != nil {
		made, saved, err = lib.UserPlaylists(ctx, accountUser(uid))
		// A library may leave them to the source's own playlists.
		if !errors.Is(err, music.ErrUnsupported) {
			return made, saved, err
		}
	}
	made, err = basePlaylists(ctx)
	return made, nil, err
}

// refusal is what a source said of why it refused what err is of, in its
// words for the listener, or "".
func refusal(err error) string {
	return music.Reason(err)
}

// sourceExtensions returns an empty set for a disabled or absent source.
func sourceExtensions(ref music.Ref) music.Ext {
	src, err := sources.Of(ref)
	if err == nil {
		if ext := src.Ext(); ext != nil {
			return *ext
		}
	}
	return music.Ext{}
}

// sourcePlaylist resolves the owner before sending its opaque playlist ID.
// Stamp the result at the boundary, even when a source returns foreign tags.
func sourcePlaylist(ref music.Ref) (*music.Playlist, error) {
	src, err := sources.Of(ref)
	if err != nil {
		return nil, err
	}
	if ref.IsZero() {
		return nil, music.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pl, err := src.Playlist(ctx, ref.ID)
	if err != nil {
		return nil, err
	}
	if pl == nil || pl.ID != ref.ID {
		return nil, music.ErrUnavailable
	}
	music.FromSource(ref.Source, pl.Tracks)
	return pl, nil
}

// albumRef is the album t is on, at t's source; zero where it knows none.
func albumRef(t *music.Track) music.Ref {
	if t.Album.ID == "" {
		return music.Ref{}
	}
	return music.Ref{Source: t.Source, ID: t.Album.ID}
}

// cmpID orders two IDs of a source as numbers where they are: by length,
// then as text, which orders NetEase's as their numbers did.
func cmpID(x, y string) int {
	if len(x) != len(y) {
		return cmp.Compare(len(x), len(y))
	}
	return strings.Compare(x, y)
}

// accountSource is the main source: the one the listener signs in to as
// Cloudy's account, whose library, hearts and picks Cloudy shows. It is
// NetEase's unless they chose another (main_source.go).
func accountSource() string {
	if id := mainSource.Load(); id != nil {
		return *id
	}
	return music.NetEase
}

// accountCan reports whether the account's source does what, by the name
// plugins export it under. One not loaded is taken to, for its buttons to
// say what is missing.
func accountCan(what string) bool {
	src, err := sources.Of(accountRef(""))
	return err != nil || src.Can(what)
}

// accountExtensions are the extensions of the account's source.
func accountExtensions() music.Ext {
	return sourceExtensions(music.Ref{Source: accountSource()})
}

// sourceContext gives a source's answer a while.
func sourceContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 30*time.Second)
}

// discoverPlaylists asks the account's source for playlists it picks, by
// pick, none where it picks none.
func discoverPlaylists(pick func(context.Context, music.Discover) ([]music.Playlist, error)) ([]music.Playlist, error) {
	d := accountExtensions().Discover
	if d == nil {
		return nil, music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	return pick(ctx, d)
}

// accountRef names id at the source the listener is signed in to, as their
// own playlists are.
func accountRef(id string) music.Ref {
	return music.Ref{Source: accountSource(), ID: id}
}

// listRef is the reference of one of the listener's own playlists.
func listRef(pl *music.Playlist) music.Ref { return accountRef(pl.ID) }

func sourceAlbum(ref music.Ref) (*music.AlbumPage, error) {
	src, err := sources.Of(ref)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	page, err := src.Album(ctx, ref.ID)
	if err != nil {
		return nil, err
	}
	if page == nil || page.Album.ID != ref.ID {
		return nil, music.ErrUnavailable
	}
	music.FromSource(ref.Source, page.Tracks)
	return page, nil
}

// sourceDetails asks one library for the IDs in its own catalog.
func sourceDetails(source string, ids []string) ([]music.Track, error) {
	lib := sourceExtensions(music.Ref{Source: source}).Library
	if lib == nil {
		return nil, music.ErrUnsupported
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tracks, err := lib.Details(ctx, ids)
	music.FromSource(source, tracks)
	return tracks, err
}

// sourceArtist loads an artist's page from their source.
func sourceArtist(ref music.Ref) (*music.ArtistPage, error) {
	var page *music.ArtistPage
	err := sourceCall(ref, func(ctx context.Context, src music.Source) (err error) {
		page, err = src.Artist(ctx, ref.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	if page == nil || page.Artist.ID != ref.ID {
		return nil, music.ErrUnavailable
	}
	music.FromSource(ref.Source, page.Tracks)
	return page, nil
}

// sourceArtistSongs are a page of an artist's newest songs, from the
// library of their source.
func sourceArtistSongs(ref music.Ref, limit, offset int) (*music.Page, error) {
	lib := sourceExtensions(ref).Library
	if lib == nil {
		return nil, music.ErrUnsupported
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	page, err := lib.ArtistSongs(ctx, ref.ID, limit, offset)
	if err != nil {
		return nil, err
	}
	music.FromSource(ref.Source, page.Tracks)
	return page, nil
}

// sourceArtistAlbums are a page of an artist's albums, from the library
// of their source.
func sourceArtistAlbums(ref music.Ref, limit, offset int) (*music.AlbumList, error) {
	lib := sourceExtensions(ref).Library
	if lib == nil {
		return nil, music.ErrUnsupported
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return lib.ArtistAlbums(ctx, ref.ID, limit, offset)
}

// sourceEvents are a page of what the user shared, before the time before
// (0 for the latest), at their source.
func sourceEvents(user music.Ref, limit int, before int64) (*music.EventPage, error) {
	social := sourceExtensions(user).Social
	if social == nil {
		return nil, music.ErrUnsupported
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	page, err := social.Events(ctx, user.ID, limit, before)
	if err != nil {
		return nil, err
	}
	for i := range page.Events {
		if t := page.Events[i].Track; t != nil {
			t.Source = user.Source
		}
	}
	return page, nil
}

func sourceFollowArtist(ref music.Ref, on bool) error {
	return sourceCall(ref, func(ctx context.Context, src music.Source) error { return src.FollowArtist(ctx, ref.ID, on) })
}

// sourceArtistIntro is an artist's whole introduction, from their source.
func sourceArtistIntro(ref music.Ref) (*music.ArtistIntro, error) {
	info := sourceExtensions(ref).SongInfo
	if info == nil {
		return nil, music.ErrUnsupported
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return info.ArtistIntro(ctx, ref.ID)
}
