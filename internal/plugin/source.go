// Ported in part from egoist/mygo-music, internal/plugin/source.go and internal/music (AGPL-3.0).
package plugin

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"math"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"time"

	ncm "github.com/XiaoMengXinX/NeteaseCloudMusic-Audio-Recognize-Reverse"

	"github.com/nya-owo/cloudy/internal/music"
)

type args map[string]any

// withExtra adds to a call about track id the extra the plugin gave with
// it, where ctx carries it (music.WithTracks).
func (a args) withExtra(ctx context.Context, id string) args {
	if x, ok := music.ExtrasOf(ctx, id)[id]; ok {
		a["extra"] = x
	}
	return a
}

// withExtras is withExtra for a call about several tracks, by their ID.
func (a args) withExtras(ctx context.Context, ids []string) args {
	if x := music.ExtrasOf(ctx, ids...); x != nil {
		a["extras"] = x
	}
	return a
}

func (p *Plugin) Info() music.Info {
	m := p.manifest
	q := m.Cloudy.Qualities
	if len(q) == 0 {
		q = []music.Quality{{ID: "standard", Label: "Standard"}, {ID: "high", Label: "High"}, {ID: "lossless", Label: "Lossless"}}
	}
	return music.Info{ID: m.ID, Name: p.t(m.Name), Version: m.Version, Official: p.official, Qualities: q, Extensions: p.groups}
}
func (p *Plugin) Ext() *music.Ext { return &p.ext }

// webAddress is address if it is one of the web, and "" if it is anything
// else: what a plugin gives is never a file of this machine or of another on
// its network, which showing it, or opening it, would reach for.
func webAddress(address string) string {
	if strings.HasPrefix(address, "//") {
		address = "https:" + address
	}
	scheme, rest, _ := strings.Cut(address, "://")
	if rest == "" || (!strings.EqualFold(scheme, "https") && !strings.EqualFold(scheme, "http")) {
		return ""
	}
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.Hostname() == "" {
		return ""
	}
	return address
}

// Albums may themselves contain tracks. Walk typed answers so plugin-owned
// JSON in Extra stays opaque, even if it has fields named source or track.
func stamp(id string, v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			stamp(id, v.Elem())
		}
	case reflect.Struct:
		if v.Type() == reflect.TypeFor[music.Stream]() {
			return // its address only goes to what fetches songs
		}
		if v.Type() == reflect.TypeFor[music.Track]() {
			t := v.Addr().Interface().(*music.Track)
			t.Source = id
			t.LocalPath = ""
			if t.CoverOf != nil {
				t.CoverOf.Source = id
			}
		}
		for i := 0; i < v.NumField(); i++ {
			// The addresses of an answer are of pages and pictures, and
			// all named so.
			f, name := v.Field(i), v.Type().Field(i).Name
			switch {
			case f.Kind() == reflect.String && strings.HasSuffix(name, "URL"):
				f.SetString(webAddress(f.String()))
			case name == "Pictures" && f.Type() == reflect.TypeFor[[]string]():
				for j := range f.Len() {
					f.Index(j).SetString(webAddress(f.Index(j).String()))
				}
			default:
				stamp(id, f)
			}
		}
	case reflect.Slice:
		if v.Type().Elem().Kind() == reflect.Struct {
			for i := 0; i < v.Len(); i++ {
				stamp(id, v.Index(i))
			}
		}
	}
}

func result[T any](ctx context.Context, p *Plugin, method string, a args) (T, error) {
	var out T
	err := p.callContext(ctx, method, a, &out)
	if err != nil {
		var zero T
		return zero, err
	}
	stamp(p.manifest.ID, reflect.ValueOf(&out))
	return out, nil
}

// maxSignInMethods is how many ways to sign in the login window has room for.
const maxSignInMethods = 4

// SignInMethods are the ways to sign in the plugin names, in its order.
func (s *Plugin) SignInMethods() []SignInMethod {
	var list []SignInMethod
	for _, m := range s.manifest.Cloudy.SignInMethods {
		if m.ID == "" || slices.ContainsFunc(list, func(had SignInMethod) bool { return had.ID == m.ID }) {
			continue
		}
		m.Label = cmp.Or(s.t(m.Label), m.ID)
		if list = append(list, m); len(list) == maxSignInMethods {
			break
		}
	}
	return list
}

// SignIn signs in the first way the plugin has.
func (s *Plugin) SignIn(ctx context.Context, prompt func(music.SignInPrompt)) (*music.Account, error) {
	return s.SignInWith(ctx, "", prompt)
}

// SignInWith signs in the way of the ID method, or the first if the plugin
// has no such.
func (s *Plugin) SignInWith(ctx context.Context, method string, prompt func(music.SignInPrompt)) (*music.Account, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.mu.Lock()
	if s.signInCancel != nil {
		s.signInCancel()
	}
	s.signInCancel = cancel
	s.mu.Unlock()
	ctx = context.WithValue(ctx, promptKey{}, &loginPrompt{show: prompt, done: ctx.Done()})
	a := args{}
	if list := s.SignInMethods(); len(list) > 0 {
		a["method"] = list[max(0, slices.IndexFunc(list, func(m SignInMethod) bool { return m.ID == method }))].ID
	}
	return result[*music.Account](ctx, s, "signIn", a)
}

func (s *Plugin) SignOut(ctx context.Context) error {
	return s.callContext(ctx, "signOut", args{}, nil)
}

func (s *Plugin) Account(ctx context.Context) (*music.Account, error) {
	return result[*music.Account](ctx, s, "account", args{})
}

func (s *Plugin) Search(ctx context.Context, query string, kind music.SearchKind, limit, offset int) (*music.SearchResult, error) {
	return result[*music.SearchResult](ctx, s, "search", args{"query": query, "kind": kind, "limit": limit, "offset": offset})
}

func (s *Plugin) Suggest(ctx context.Context, query string) ([]string, error) {
	return result[[]string](ctx, s, "suggest", args{"query": query})
}

func (s *Plugin) Playlists(ctx context.Context) ([]music.Playlist, error) {
	return result[[]music.Playlist](ctx, s, "playlists", args{})
}

func (s *Plugin) Playlist(ctx context.Context, id string) (*music.Playlist, error) {
	return result[*music.Playlist](ctx, s, "playlist", args{"id": id})
}

func (s *Plugin) Album(ctx context.Context, id string) (*music.AlbumPage, error) {
	return result[*music.AlbumPage](ctx, s, "album", args{"id": id})
}

func (s *Plugin) Artist(ctx context.Context, id string) (*music.ArtistPage, error) {
	return result[*music.ArtistPage](ctx, s, "artist", args{"id": id})
}

func (s *Plugin) Liked(ctx context.Context, offset int) (*music.Page, error) {
	return result[*music.Page](ctx, s, "liked", args{"offset": offset})
}

func (s *Plugin) Recent(ctx context.Context) ([]music.Track, error) {
	return result[[]music.Track](ctx, s, "recent", args{})
}

func (s *Plugin) IsLiked(ctx context.Context, ids []string) (map[string]bool, error) {
	return result[map[string]bool](ctx, s, "isLiked", args{"ids": ids})
}

func (s *Plugin) Like(ctx context.Context, id string, on bool) error {
	return s.callContext(ctx, "like", args{"id": id, "on": on}.withExtra(ctx, id), nil)
}

func (s *Plugin) LikeEpisode(ctx context.Context, id string, on bool) error {
	return s.callContext(ctx, "likeEpisode", args{"id": id, "on": on}, nil)
}

func (s *Plugin) CreatePlaylist(ctx context.Context, name string) (*music.Playlist, error) {
	return result[*music.Playlist](ctx, s, "createPlaylist", args{"name": name})
}

func (s *Plugin) RenamePlaylist(ctx context.Context, id, name string) error {
	return s.callContext(ctx, "renamePlaylist", args{"id": id, "name": name}, nil)
}

func (s *Plugin) DeletePlaylist(ctx context.Context, id string) error {
	return s.callContext(ctx, "deletePlaylist", args{"id": id}, nil)
}

func (s *Plugin) AddToPlaylist(ctx context.Context, id string, trackIDs []string) error {
	return s.callContext(ctx, "addToPlaylist", args{"id": id, "trackIds": trackIDs}.withExtras(ctx, trackIDs), nil)
}

func (s *Plugin) RemoveFromPlaylist(ctx context.Context, id string, trackIDs []string) error {
	return s.callContext(ctx, "removeFromPlaylist", args{"id": id, "trackIds": trackIDs}.withExtras(ctx, trackIDs), nil)
}

func (s *Plugin) SavePlaylist(ctx context.Context, id string, on bool) error {
	return s.callContext(ctx, "savePlaylist", args{"id": id, "on": on}, nil)
}

func (s *Plugin) FollowArtist(ctx context.Context, id string, on bool) error {
	return s.callContext(ctx, "followArtist", args{"id": id, "on": on}, nil)
}

func (s *Plugin) SaveAlbum(ctx context.Context, id string, on bool) error {
	return s.callContext(ctx, "saveAlbum", args{"id": id, "on": on}, nil)
}

func (s *Plugin) SavedAlbums(ctx context.Context, offset int) (*music.AlbumList, error) {
	return result[*music.AlbumList](ctx, s, "savedAlbums", args{"offset": offset})
}

func (s *Plugin) Shows(ctx context.Context) ([]music.Show, error) {
	return result[[]music.Show](ctx, s, "shows", args{})
}

func (s *Plugin) Show(ctx context.Context, id string, offset int) (*music.ShowPage, error) {
	return result[*music.ShowPage](ctx, s, "show", args{"id": id, "offset": offset})
}

func (s *Plugin) SubscribeShow(ctx context.Context, id string, on bool) error {
	return s.callContext(ctx, "subscribeShow", args{"id": id, "on": on}, nil)
}

func (s *Plugin) Stations(ctx context.Context) ([]music.Station, error) {
	return result[[]music.Station](ctx, s, "stations", args{})
}

func (s *Plugin) StationNext(ctx context.Context, id string) ([]music.Track, error) {
	return result[[]music.Track](ctx, s, "stationNext", args{"id": id})
}

func (s *Plugin) Comments(ctx context.Context, trackID string, offset int) (*music.CommentPage, error) {
	return result[*music.CommentPage](ctx, s, "comments", args{"trackId": trackID, "offset": offset})
}

func (s *Plugin) LikeComment(ctx context.Context, trackID, commentID string, on bool) error {
	return s.callContext(ctx, "likeComment", args{"trackId": trackID, "commentId": commentID, "on": on}, nil)
}

func (s *Plugin) PostComment(ctx context.Context, trackID, text string) (*music.Comment, error) {
	return result[*music.Comment](ctx, s, "postComment", args{"trackId": trackID, "text": text})
}

func (s *Plugin) Lyrics(ctx context.Context, id string) (*music.Lyrics, error) {
	return result[*music.Lyrics](ctx, s, "lyrics", args{"id": id}.withExtra(ctx, id))
}

func (s *Plugin) Played(ctx context.Context, t music.Track) error {
	return s.callContext(ctx, "played", args{"id": t.ID}.withExtra(music.WithTracks(ctx, t), t.ID), nil)
}

func (s *Plugin) Stream(ctx context.Context, id, quality string) (*music.Stream, error) {
	params := args{"id": id, "quality": quality}.withExtra(ctx, id)
	if hosts := music.StreamAvoid(ctx); len(hosts) > 0 {
		params["avoid"] = hosts
	}
	return s.stream(ctx, "stream", params)
}

type membership struct{ *Plugin }

func (s membership) ImportCookie(ctx context.Context, text string) (*music.Account, error) {
	return result[*music.Account](ctx, s.Plugin, "cloudy.membership.importCookie", args{"text": text})
}

func (s membership) Memberships(ctx context.Context) ([]music.MemberPlan, error) {
	return result[[]music.MemberPlan](ctx, s.Plugin, "cloudy.membership.memberships", args{})
}

type discover struct{ *Plugin }

func (s discover) Daily(ctx context.Context) ([]music.Track, error) {
	return result[[]music.Track](ctx, s.Plugin, "cloudy.discover.daily", args{})
}

func (s discover) Dislike(ctx context.Context, id string) (*music.Track, error) {
	return result[*music.Track](ctx, s.Plugin, "cloudy.discover.dislike", args{"id": id})
}

func (s discover) HistoryDates(ctx context.Context) (*music.HistoryDays, error) {
	return result[*music.HistoryDays](ctx, s.Plugin, "cloudy.discover.historyDates", args{})
}

func (s discover) HistoryDaily(ctx context.Context, date string) ([]music.Track, error) {
	return result[[]music.Track](ctx, s.Plugin, "cloudy.discover.historyDaily", args{"date": date})
}

func (s discover) Styles(ctx context.Context) ([]music.StyleCategory, error) {
	return result[[]music.StyleCategory](ctx, s.Plugin, "cloudy.discover.styles", args{})
}

func (s discover) StyleDaily(ctx context.Context) (*music.StyleSongs, error) {
	return result[*music.StyleSongs](ctx, s.Plugin, "cloudy.discover.styleDaily", args{})
}

func (s discover) SaveStyleTags(ctx context.Context, category string, tags []string) error {
	return s.callContext(ctx, "cloudy.discover.saveStyleTags", args{"category": category, "tags": tags}, nil)
}

func (s discover) Featured(ctx context.Context, limit int) ([]music.Playlist, error) {
	return result[[]music.Playlist](ctx, s.Plugin, "cloudy.discover.featured", args{"limit": limit})
}

func (s discover) Recommended(ctx context.Context) ([]music.Playlist, error) {
	return result[[]music.Playlist](ctx, s.Plugin, "cloudy.discover.recommended", args{})
}

func (s discover) Charts(ctx context.Context) ([]music.Playlist, error) {
	return result[[]music.Playlist](ctx, s.Plugin, "cloudy.discover.charts", args{})
}

func (s discover) Category(ctx context.Context, category string, limit int) ([]music.Playlist, error) {
	return result[[]music.Playlist](ctx, s.Plugin, "cloudy.discover.category", args{"category": category, "limit": limit})
}

func (s discover) HighQuality(ctx context.Context, limit int) ([]music.Playlist, error) {
	return result[[]music.Playlist](ctx, s.Plugin, "cloudy.discover.highQuality", args{"limit": limit})
}

func (s discover) Suggestions(ctx context.Context, query string) (*music.Suggestions, error) {
	return result[*music.Suggestions](ctx, s.Plugin, "cloudy.discover.suggestions", args{"query": query})
}

type radio struct{ *Plugin }

func (s radio) FM(ctx context.Context, mode string) ([]music.Track, error) {
	return result[[]music.Track](ctx, s.Plugin, "cloudy.radio.fm", args{"mode": mode})
}

func (s radio) Trash(ctx context.Context, id string) error {
	return s.callContext(ctx, "cloudy.radio.trash", args{"id": id}, nil)
}

func (s radio) HeartMode(ctx context.Context, song, start, playlist string) ([]music.Track, error) {
	return result[[]music.Track](ctx, s.Plugin, "cloudy.radio.heartMode", args{"song": song, "start": start, "playlist": playlist})
}

func (s radio) Style(ctx context.Context, style, language string, limit int) ([]music.Track, error) {
	return result[[]music.Track](ctx, s.Plugin, "cloudy.radio.style", args{"style": style, "language": language, "limit": limit})
}

type library struct{ *Plugin }

func (s library) UserPlaylists(ctx context.Context, user string) (made, saved []music.Playlist, err error) {
	out, err := result[struct{ Made, Saved []music.Playlist }](ctx, s.Plugin, "cloudy.library.userPlaylists", args{"user": user})
	return out.Made, out.Saved, err
}

func (s library) Summary(ctx context.Context, id string) (*music.Playlist, error) {
	return result[*music.Playlist](ctx, s.Plugin, "cloudy.library.summary", args{"id": id})
}

func (s library) MoveTracks(ctx context.Context, playlist string, ids []string, before string) ([]string, error) {
	return result[[]string](ctx, s.Plugin, "cloudy.library.moveTracks", args{"playlist": playlist, "ids": ids, "before": before})
}

func (s library) LikedIDs(ctx context.Context, user string) ([]string, error) {
	return result[[]string](ctx, s.Plugin, "cloudy.library.likedIds", args{"user": user})
}

func (s library) Details(ctx context.Context, ids []string) ([]music.Track, error) {
	return result[[]music.Track](ctx, s.Plugin, "cloudy.library.details", args{"ids": ids})
}

func (s library) ArtistSongs(ctx context.Context, id string, limit, offset int) (*music.Page, error) {
	return result[*music.Page](ctx, s.Plugin, "cloudy.library.artistSongs", args{"id": id, "limit": limit, "offset": offset})
}

func (s library) ArtistAlbums(ctx context.Context, id string, limit, offset int) (*music.AlbumList, error) {
	return result[*music.AlbumList](ctx, s.Plugin, "cloudy.library.artistAlbums", args{"id": id, "limit": limit, "offset": offset})
}

func (s library) FollowedArtists(ctx context.Context) ([]music.Artist, error) {
	return result[[]music.Artist](ctx, s.Plugin, "cloudy.library.followedArtists", args{})
}

type threads struct{ *Plugin }

func (s threads) Comments(ctx context.Context, thread string, offset, limit int) (*music.CommentPage, error) {
	return result[*music.CommentPage](ctx, s.Plugin, "cloudy.threads.comments", args{"thread": thread, "offset": offset, "limit": limit})
}

func (s threads) Post(ctx context.Context, thread, text string) (*music.Comment, error) {
	return result[*music.Comment](ctx, s.Plugin, "cloudy.threads.post", args{"thread": thread, "text": text})
}

func (s threads) Delete(ctx context.Context, thread, id string) error {
	return s.callContext(ctx, "cloudy.threads.delete", args{"thread": thread, "id": id}, nil)
}

func (s threads) Like(ctx context.Context, thread, id string, on bool) error {
	return s.callContext(ctx, "cloudy.threads.like", args{"thread": thread, "id": id, "on": on}, nil)
}

func (s threads) Counts(ctx context.Context, thread string) (*music.Counts, error) {
	return result[*music.Counts](ctx, s.Plugin, "cloudy.threads.counts", args{"thread": thread})
}

type songInfo struct{ *Plugin }

func (s songInfo) Choruses(ctx context.Context, ids []string) (map[string]music.Chorus, error) {
	return result[map[string]music.Chorus](ctx, s.Plugin, "cloudy.songInfo.choruses", args{"ids": ids})
}

func (s songInfo) Wiki(ctx context.Context, id string) (*music.SongWiki, error) {
	return result[*music.SongWiki](ctx, s.Plugin, "cloudy.songInfo.wiki", args{"id": id})
}

func (s songInfo) Tags(ctx context.Context, id string) (genres, moods []string, err error) {
	out, err := result[struct{ Genres, Moods []string }](ctx, s.Plugin, "cloudy.songInfo.tags", args{"id": id})
	return out.Genres, out.Moods, err
}

func (s songInfo) RedCount(ctx context.Context, id string) (*music.RedCount, error) {
	return result[*music.RedCount](ctx, s.Plugin, "cloudy.songInfo.redCount", args{"id": id})
}

func (s songInfo) ArtistIntro(ctx context.Context, id string) (*music.ArtistIntro, error) {
	return result[*music.ArtistIntro](ctx, s.Plugin, "cloudy.songInfo.artistIntro", args{"id": id})
}

type podcasts struct{ *Plugin }

func (s podcasts) Recommended(ctx context.Context) ([]music.Show, error) {
	return result[[]music.Show](ctx, s.Plugin, "cloudy.podcasts.recommended", args{})
}

func (s podcasts) Hot(ctx context.Context, limit, offset int) ([]music.Show, bool, error) {
	out, err := result[struct {
		Shows []music.Show
		More  bool
	}](ctx, s.Plugin, "cloudy.podcasts.hot", args{"limit": limit, "offset": offset})
	return out.Shows, out.More, err
}

func (s podcasts) Created(ctx context.Context, user string) ([]music.Show, error) {
	return result[[]music.Show](ctx, s.Plugin, "cloudy.podcasts.created", args{"user": user})
}

func (s podcasts) Liked(ctx context.Context, episodes []string) (map[string]bool, error) {
	return result[map[string]bool](ctx, s.Plugin, "cloudy.podcasts.liked", args{"episodes": episodes})
}

func (s podcasts) Episodes(ctx context.Context, show string, limit, offset int) (*music.Page, error) {
	return result[*music.Page](ctx, s.Plugin, "cloudy.podcasts.episodes", args{"show": show, "limit": limit, "offset": offset})
}

type social struct{ *Plugin }

func (s social) User(ctx context.Context, id string) (*music.User, error) {
	return result[*music.User](ctx, s.Plugin, "cloudy.social.user", args{"id": id})
}

func (s social) Events(ctx context.Context, user string, limit int, before int64) (*music.EventPage, error) {
	return result[*music.EventPage](ctx, s.Plugin, "cloudy.social.events", args{"user": user, "limit": limit, "before": before})
}

func (s social) Ranking(ctx context.Context, user string) ([]music.Ranked, error) {
	return result[[]music.Ranked](ctx, s.Plugin, "cloudy.social.ranking", args{"user": user})
}

func (s social) ListenTotal(ctx context.Context, user string) (*music.ListenTotal, error) {
	return result[*music.ListenTotal](ctx, s.Plugin, "cloudy.social.listenTotal", args{"user": user})
}

func (s social) Plays(ctx context.Context, limit int) ([]music.Play, error) {
	return result[[]music.Play](ctx, s.Plugin, "cloudy.social.plays", args{"limit": limit})
}

type cloud struct{ *Plugin }

func (s cloud) List(ctx context.Context) (*music.CloudDrive, error) {
	return result[*music.CloudDrive](ctx, s.Plugin, "cloudy.cloud.list", args{})
}

func (s cloud) Delete(ctx context.Context, ids []string) ([]string, error) {
	return result[[]string](ctx, s.Plugin, "cloudy.cloud.delete", args{"ids": ids})
}

func (s cloud) Upload(ctx context.Context, path string, meta music.UploadMeta, progress func(sent, total int64)) (string, error) {
	modern := slices.Contains(s.manifest.Cloudy.Services, "upload")
	if !modern && !slices.Contains(s.manifest.Cloudy.Services, "files") {
		return "", music.ErrUnsupported
	}
	u := &uploadFile{path: path, handle: rand.Text(), modern: modern}
	if progress != nil {
		// A caller who gave up hears nothing more.
		u.progress = func(sent, total int64) {
			if ctx.Err() == nil {
				progress(sent, total)
			}
		}
	}
	return result[string](context.WithValue(ctx, uploadKey{}, u), s.Plugin, "cloudy.cloud.upload", args{"file": u.handle, "meta": meta})
}

func (s cloud) Lyrics(ctx context.Context, id string) (*music.Lyrics, error) {
	return result[*music.Lyrics](ctx, s.Plugin, "cloudy.cloud.lyrics", args{"id": id})
}

type scrobble struct{ *Plugin }

func (s scrobble) Start(ctx context.Context, p music.ScrobblePlay) error {
	return s.callContext(ctx, "cloudy.scrobble.start", args{"play": p}, nil)
}

func (s scrobble) End(ctx context.Context, p music.ScrobblePlay, seconds int, ended bool) error {
	return s.callContext(ctx, "cloudy.scrobble.end", args{"play": p, "seconds": seconds, "ended": ended}, nil)
}

type listening struct{ *Plugin }

func (s listening) WeekMinutes(ctx context.Context, start time.Time, current bool) ([7]int, bool, error) {
	out, err := result[struct {
		Days [7]int
		OK   bool
	}](ctx, s.Plugin, "cloudy.listening.weekMinutes", args{"start": start.UnixMilli(), "current": current})
	return out.Days, out.OK, err
}

func (s listening) Listens(ctx context.Context, cursor string, size int) ([]music.Listen, string, error) {
	out, err := result[struct {
		Listens []music.Listen
		Next    string
	}](ctx, s.Plugin, "cloudy.listening.listens", args{"cursor": cursor, "size": size})
	return out.Listens, out.Next, err
}

type download struct{ *Plugin }

func (s download) Stream(ctx context.Context, id, quality string) (*music.Stream, error) {
	return s.Plugin.stream(ctx, "cloudy.download.stream", args{"id": id, "quality": quality}.withExtra(ctx, id))
}

type recognize struct{ *Plugin }

type companion struct{ *Plugin }

func (s companion) Verify(ctx context.Context) error {
	return s.callContext(ctx, "cloudy.companion.verify", args{}, nil)
}

func (s companion) Intros(ctx context.Context, ids []string) (map[string]*music.DJIntro, error) {
	return result[map[string]*music.DJIntro](ctx, s.Plugin, "cloudy.companion.intros", args{"ids": ids}.withExtras(ctx, ids))
}

type extras struct{ p *Plugin }

var _ music.Extras = extras{}

func (s extras) SimilarSongs(ctx context.Context, id string, limit int) ([]music.Track, error) {
	a := args{"id": id}
	if limit > 0 {
		a["limit"] = limit
	}
	return result[[]music.Track](ctx, s.p, "cloudy.extras.similarSongs", a)
}

func (s extras) CloudMatch(ctx context.Context, fileID, targetID string) error {
	out, err := result[struct {
		OK bool `json:"ok"`
	}](ctx, s.p, "cloudy.extras.cloudMatch", args{"fileId": fileID, "targetId": targetID})
	if err != nil {
		return err
	}
	if !out.OK {
		return errors.New("cloud match failed")
	}
	return nil
}

func (s extras) ResolveLink(ctx context.Context, text string) (*music.ResolvedLink, error) {
	out, err := result[*music.ResolvedLink](ctx, s.p, "cloudy.extras.resolveLink", args{"text": text})
	if err != nil || out == nil {
		return nil, err
	}
	out.Kind = strings.TrimSpace(out.Kind)
	out.ID = strings.TrimSpace(out.ID)
	switch out.Kind {
	case music.LinkTrack, music.LinkPlaylist, music.LinkAlbum, music.LinkArtist,
		music.LinkShow, music.LinkEpisode, music.LinkUser:
	default:
		return nil, nil
	}
	if out.ID == "" {
		return nil, nil
	}
	out.URL = webAddress(out.URL)
	return out, nil
}

func (s extras) SortedComments(ctx context.Context, thread, sort string, pageNo, pageSize int, cursor string) (*music.SortedCommentPage, error) {
	a := args{"thread": thread, "sort": sort, "pageNo": pageNo, "pageSize": pageSize}
	if cursor != "" {
		a["cursor"] = cursor
	}
	return result[*music.SortedCommentPage](ctx, s.p, "cloudy.extras.sortedComments", a)
}

func (s extras) ListeningCount(ctx context.Context, id string) (*music.ListeningCount, error) {
	return result[*music.ListeningCount](ctx, s.p, "cloudy.extras.listeningCount", args{"id": id})
}

func (s extras) NewSongs(ctx context.Context, area, limit int) ([]music.Track, error) {
	a := args{"area": area}
	if limit > 0 {
		a["limit"] = limit
	}
	return result[[]music.Track](ctx, s.p, "cloudy.extras.newSongs", a)
}

func (s extras) NewAlbums(ctx context.Context, area string, limit, offset int) (*music.NewAlbumsPage, error) {
	if offset < 0 {
		offset = 0
	}
	a := args{"offset": offset}
	if area != "" {
		a["area"] = area
	}
	if limit > 0 {
		a["limit"] = limit
	}
	return result[*music.NewAlbumsPage](ctx, s.p, "cloudy.extras.newAlbums", a)
}

func (s extras) PlaylistTags(ctx context.Context) (*music.PlaylistTagCatalog, error) {
	return result[*music.PlaylistTagCatalog](ctx, s.p, "cloudy.extras.playlistTags", args{})
}

func (s extras) HighQualityByTag(ctx context.Context, tag string, limit int, before int64) (*music.HighQualityPage, error) {
	a := args{}
	if tag != "" {
		a["tag"] = tag
	}
	if limit > 0 {
		a["limit"] = limit
	}
	if before > 0 {
		a["before"] = before
	}
	return result[*music.HighQualityPage](ctx, s.p, "cloudy.extras.highQualityByTag", a)
}

func (s extras) MVURL(ctx context.Context, id string) (*music.TrackMV, error) {
	out, err := result[*music.TrackMV](ctx, s.p, "cloudy.extras.mvUrl", args{"id": id})
	if err != nil || out == nil {
		return nil, err
	}
	out.URL = webAddress(out.URL)
	out.CoverURL = webAddress(out.CoverURL)
	if out.URL == "" {
		return nil, nil
	}
	return out, nil
}

func (s recognize) Match(ctx context.Context, pcm []float32, rate int) ([]music.Recognized, error) {
	if slices.Contains(s.manifest.Cloudy.Services, "fingerprintNCM1") {
		params, err := s.fingerprint(ctx, pcm, rate)
		if err != nil {
			return nil, err
		}
		return result[[]music.Recognized](ctx, s.Plugin, "cloudy.recognize.match", params)
	}
	raw := make([]byte, 0, 4*len(pcm))
	for _, x := range pcm {
		raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(x))
	}
	return result[[]music.Recognized](ctx, s.Plugin, "cloudy.recognize.match", args{"pcm": raw, "rate": rate})
}

// fingerprint runs outside the VM and holds its slot until computation exits.
func (s recognize) fingerprint(caller context.Context, pcm []float32, rate int) (params args, err error) {
	if rate < 8000 || rate > 192000 || len(pcm) == 0 || len(pcm) > 16*rate {
		return nil, errors.New("invalid recognition clip")
	}
	s.mu.Lock()
	life := s.life
	s.mu.Unlock()
	ctx, cancel := context.WithCancel(caller)
	defer cancel()
	stop := context.AfterFunc(life, cancel)
	defer stop()
	defer func() {
		if caller.Err() != nil {
			params, err = nil, caller.Err()
		} else if life.Err() != nil {
			params, err = nil, music.ErrNoSource
		}
	}()
	select {
	case s.fingerprints <- struct{}{}:
		defer func() { <-s.fingerprints }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, sample := range pcm {
		if math.IsNaN(float64(sample)) || math.IsInf(float64(sample), 0) {
			return nil, errors.New("invalid recognition sample")
		}
	}
	fingerprint, info, err := ncm.FingerprintAdaptive(ctx, pcm, rate, 0, 0)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return args{"fingerprint": fingerprint, "duration": info.Duration}, nil
}

func (p *Plugin) initGroups() {
	p.groups = map[string]int{}
	for _, g := range []struct {
		name string
		set  func()
	}{
		{music.ExtMembership, func() { p.ext.Membership = membership{p} }},
		{music.ExtDiscover, func() { p.ext.Discover = discover{p} }},
		{music.ExtRadio, func() { p.ext.Radio = radio{p} }},
		{music.ExtLibrary, func() { p.ext.Library = library{p} }},
		{music.ExtThreads, func() { p.ext.Threads = threads{p} }},
		{music.ExtSongInfo, func() { p.ext.SongInfo = songInfo{p} }},
		{music.ExtPodcasts, func() { p.ext.Podcasts = podcasts{p} }},
		{music.ExtSocial, func() { p.ext.Social = social{p} }},
		{music.ExtCloud, func() { p.ext.Cloud = cloud{p} }},
		{music.ExtScrobble, func() { p.ext.Scrobble = scrobble{p} }},
		{music.ExtListening, func() { p.ext.Listening = listening{p} }},
		{music.ExtDownload, func() { p.ext.Download = download{p} }},
		{music.ExtMessages, func() { p.ext.Messages = messages{p} }},
		{music.ExtTogether, func() { p.ext.Together = together{p} }},
		{music.ExtRecognize, func() { p.ext.Recognize = recognize{p} }},
		{music.ExtCompanion, func() { p.ext.Companion = companion{p} }},
		{music.ExtExtras, func() { p.ext.Extras = extras{p} }},
	} {
		if p.manifest.Cloudy.Extensions[g.name] == 1 {
			p.groups[g.name] = 1
			g.set()
		}
	}
}

// These community exports aren't part of music.Source.
type Browse struct {
	Title    string `json:"title,omitempty"`
	Subtitle string `json:"subtitle,omitempty"`
	// ImageURL is a picture of whom the page is about, such as a listener's
	// avatar, which heads it round, as an artist's photo heads theirs.
	ImageURL string `json:"imageUrl,omitempty"`
	// Description goes under the title, a line to each line of it.
	Description string    `json:"description,omitempty"`
	Sections    []Section `json:"sections,omitempty"`
}
type Section struct {
	Title     string           `json:"title,omitempty"`
	Tracks    []music.Track    `json:"tracks,omitempty"`
	Albums    []music.Album    `json:"albums,omitempty"`
	Artists   []music.Artist   `json:"artists,omitempty"`
	Playlists []music.Playlist `json:"playlists,omitempty"`
	Shows     []music.Show     `json:"shows,omitempty"`
	Stations  []music.Station  `json:"stations,omitempty"`
	Links     []Link           `json:"links,omitempty"`
	// MorePage is the Browse page with the rest of it, if there is one.
	MorePage string `json:"morePage,omitempty"`
	// Empty is what the section says while it holds nothing, such as "No
	// public playlists". Without it, an empty section shows only its title.
	Empty string `json:"empty,omitempty"`
	// PageTitle heads the page of the section's songs that its feature card
	// opens, such as "Daily Song Picks" for a card titled "Daily Picks".
	// Without it, the page takes Title.
	PageTitle string `json:"pageTitle,omitempty"`
	// Subtitle follows the count of songs on that page, such as "Picked for
	// your taste, new every day at 6:00".
	Subtitle string `json:"subtitle,omitempty"`
}
type Link struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	ImageURL string `json:"imageUrl,omitempty"`
	Page     string `json:"page"`
}

func (p *Plugin) Home(ctx context.Context) (*Browse, error) {
	return result[*Browse](ctx, p, "home", args{})
}
func (p *Plugin) Browse(ctx context.Context, page string) (*Browse, error) {
	return result[*Browse](ctx, p, "browse", args{"page": page})
}
func (p *Plugin) MovePlaylistTrack(ctx context.Context, id string, from, to int) error {
	return p.callContext(ctx, "movePlaylistTrack", args{"id": id, "from": from, "to": to}, nil)
}

func (p *Plugin) stream(ctx context.Context, method string, params args) (*music.Stream, error) {
	s, err := result[*music.Stream](ctx, p, method, params)
	if err != nil {
		return nil, err
	}
	if s == nil || s.URL == "" {
		return nil, music.ErrNoStream
	}
	// The plugin's requestHeaders for audio go with it, under what the
	// stream says itself.
	if u, err := url.Parse(s.URL); err == nil {
		for k, v := range p.HeadersFor(u, KindAudio) {
			if s.Headers == nil {
				s.Headers = map[string]string{}
			}
			if !hasHeader(s.Headers, k) {
				s.Headers[k] = v
			}
		}
	}
	return s, nil
}

// hasHeader reports whether headers has name, in any case.
func hasHeader(headers map[string]string, name string) bool {
	for k := range headers {
		if strings.EqualFold(k, name) {
			return true
		}
	}
	return false
}
