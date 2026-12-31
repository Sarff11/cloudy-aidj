// Code generated from internal/music/ext.go for tests; DO NOT EDIT.

package testmusic

import (
	"context"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// Ext is every extension present, each answering music.ErrUnsupported:
// a source that offers all its listener can do, for tests that stand in
// their own answers.
func Ext() music.Ext {
	return music.Ext{
		Membership: noMembership{},
		Discover:   noDiscover{},
		Radio:      noRadio{},
		Library:    noLibrary{},
		Threads:    noThreads{},
		SongInfo:   noSongInfo{},
		Podcasts:   noPodcasts{},
		Social:     noSocial{},
		Cloud:      noCloud{},
		Scrobble:   noScrobble{},
		Listening:  noListening{},
		Download:   noDownload{},
		Recognize:  noRecognize{},
		Messages:   noMessages{},
		Together:   noTogether{},
	}
}

type noMembership struct{}

func (noMembership) ImportCookie(ctx context.Context, text string) (*music.Account, error) {
	return *new(*music.Account), music.ErrUnsupported
}

func (noMembership) Memberships(ctx context.Context) ([]music.MemberPlan, error) {
	return *new([]music.MemberPlan), music.ErrUnsupported
}

type noDiscover struct{}

func (noDiscover) Daily(ctx context.Context) ([]music.Track, error) {
	return *new([]music.Track), music.ErrUnsupported
}

func (noDiscover) Dislike(ctx context.Context, id string) (*music.Track, error) {
	return *new(*music.Track), music.ErrUnsupported
}

func (noDiscover) HistoryDates(ctx context.Context) (*music.HistoryDays, error) {
	return *new(*music.HistoryDays), music.ErrUnsupported
}

func (noDiscover) HistoryDaily(ctx context.Context, date string) ([]music.Track, error) {
	return *new([]music.Track), music.ErrUnsupported
}

func (noDiscover) Styles(ctx context.Context) ([]music.StyleCategory, error) {
	return *new([]music.StyleCategory), music.ErrUnsupported
}

func (noDiscover) StyleDaily(ctx context.Context) (*music.StyleSongs, error) {
	return *new(*music.StyleSongs), music.ErrUnsupported
}

func (noDiscover) SaveStyleTags(ctx context.Context, category string, tags []string) error {
	return music.ErrUnsupported
}

func (noDiscover) Featured(ctx context.Context, limit int) ([]music.Playlist, error) {
	return *new([]music.Playlist), music.ErrUnsupported
}

func (noDiscover) Recommended(ctx context.Context) ([]music.Playlist, error) {
	return *new([]music.Playlist), music.ErrUnsupported
}

func (noDiscover) Charts(ctx context.Context) ([]music.Playlist, error) {
	return *new([]music.Playlist), music.ErrUnsupported
}

func (noDiscover) Category(ctx context.Context, category string, limit int) ([]music.Playlist, error) {
	return *new([]music.Playlist), music.ErrUnsupported
}

func (noDiscover) HighQuality(ctx context.Context, limit int) ([]music.Playlist, error) {
	return *new([]music.Playlist), music.ErrUnsupported
}

func (noDiscover) Suggestions(ctx context.Context, query string) (*music.Suggestions, error) {
	return *new(*music.Suggestions), music.ErrUnsupported
}

type noRadio struct{}

func (noRadio) FM(ctx context.Context, mode string) ([]music.Track, error) {
	return *new([]music.Track), music.ErrUnsupported
}

func (noRadio) Trash(ctx context.Context, id string) error {
	return music.ErrUnsupported
}

func (noRadio) HeartMode(ctx context.Context, song, start, playlist string) ([]music.Track, error) {
	return *new([]music.Track), music.ErrUnsupported
}

func (noRadio) Style(ctx context.Context, style, language string, limit int) ([]music.Track, error) {
	return *new([]music.Track), music.ErrUnsupported
}

type noLibrary struct{}

func (noLibrary) UserPlaylists(ctx context.Context, user string) (made, saved []music.Playlist, err error) {
	err = music.ErrUnsupported
	return
}

func (noLibrary) Summary(ctx context.Context, id string) (*music.Playlist, error) {
	return *new(*music.Playlist), music.ErrUnsupported
}

func (noLibrary) MoveTracks(ctx context.Context, playlist string, ids []string, before string) ([]string, error) {
	return *new([]string), music.ErrUnsupported
}

func (noLibrary) LikedIDs(ctx context.Context, user string) ([]string, error) {
	return *new([]string), music.ErrUnsupported
}

func (noLibrary) Details(ctx context.Context, ids []string) ([]music.Track, error) {
	return *new([]music.Track), music.ErrUnsupported
}

func (noLibrary) ArtistSongs(ctx context.Context, id string, limit, offset int) (*music.Page, error) {
	return *new(*music.Page), music.ErrUnsupported
}

func (noLibrary) ArtistAlbums(ctx context.Context, id string, limit, offset int) (*music.AlbumList, error) {
	return *new(*music.AlbumList), music.ErrUnsupported
}

func (noLibrary) FollowedArtists(ctx context.Context) ([]music.Artist, error) {
	return *new([]music.Artist), music.ErrUnsupported
}

type noThreads struct{}

func (noThreads) Comments(ctx context.Context, thread string, offset, limit int) (*music.CommentPage, error) {
	return *new(*music.CommentPage), music.ErrUnsupported
}

func (noThreads) Post(ctx context.Context, thread, text string) (*music.Comment, error) {
	return *new(*music.Comment), music.ErrUnsupported
}

func (noThreads) Delete(ctx context.Context, thread, id string) error {
	return music.ErrUnsupported
}

func (noThreads) Like(ctx context.Context, thread, id string, on bool) error {
	return music.ErrUnsupported
}

func (noThreads) Counts(ctx context.Context, thread string) (*music.Counts, error) {
	return *new(*music.Counts), music.ErrUnsupported
}

type noSongInfo struct{}

func (noSongInfo) Choruses(ctx context.Context, ids []string) (map[string]music.Chorus, error) {
	return *new(map[string]music.Chorus), music.ErrUnsupported
}

func (noSongInfo) Wiki(ctx context.Context, id string) (*music.SongWiki, error) {
	return *new(*music.SongWiki), music.ErrUnsupported
}

func (noSongInfo) Tags(ctx context.Context, id string) (genres, moods []string, err error) {
	err = music.ErrUnsupported
	return
}

func (noSongInfo) RedCount(ctx context.Context, id string) (*music.RedCount, error) {
	return *new(*music.RedCount), music.ErrUnsupported
}

func (noSongInfo) ArtistIntro(ctx context.Context, id string) (*music.ArtistIntro, error) {
	return *new(*music.ArtistIntro), music.ErrUnsupported
}

type noPodcasts struct{}

func (noPodcasts) Recommended(ctx context.Context) ([]music.Show, error) {
	return *new([]music.Show), music.ErrUnsupported
}

func (noPodcasts) Hot(ctx context.Context, limit, offset int) ([]music.Show, bool, error) {
	return *new([]music.Show), *new(bool), music.ErrUnsupported
}

func (noPodcasts) Created(ctx context.Context, user string) ([]music.Show, error) {
	return *new([]music.Show), music.ErrUnsupported
}

func (noPodcasts) Liked(ctx context.Context, episodes []string) (map[string]bool, error) {
	return *new(map[string]bool), music.ErrUnsupported
}

func (noPodcasts) Episodes(ctx context.Context, show string, limit, offset int) (*music.Page, error) {
	return *new(*music.Page), music.ErrUnsupported
}

type noSocial struct{}

func (noSocial) User(ctx context.Context, id string) (*music.User, error) {
	return *new(*music.User), music.ErrUnsupported
}

func (noSocial) Events(ctx context.Context, user string, limit int, before int64) (*music.EventPage, error) {
	return *new(*music.EventPage), music.ErrUnsupported
}

func (noSocial) Ranking(ctx context.Context, user string) ([]music.Ranked, error) {
	return *new([]music.Ranked), music.ErrUnsupported
}

func (noSocial) ListenTotal(ctx context.Context, user string) (*music.ListenTotal, error) {
	return *new(*music.ListenTotal), music.ErrUnsupported
}

func (noSocial) Plays(ctx context.Context, limit int) ([]music.Play, error) {
	return *new([]music.Play), music.ErrUnsupported
}

type noCloud struct{}

func (noCloud) List(ctx context.Context) (*music.CloudDrive, error) {
	return *new(*music.CloudDrive), music.ErrUnsupported
}

func (noCloud) Delete(ctx context.Context, ids []string) ([]string, error) {
	return *new([]string), music.ErrUnsupported
}

func (noCloud) Upload(ctx context.Context, path string, meta music.UploadMeta, progress func(sent, total int64)) (string, error) {
	return *new(string), music.ErrUnsupported
}

func (noCloud) Lyrics(ctx context.Context, id string) (*music.Lyrics, error) {
	return *new(*music.Lyrics), music.ErrUnsupported
}

type noScrobble struct{}

func (noScrobble) Start(ctx context.Context, p music.ScrobblePlay) error {
	return music.ErrUnsupported
}

func (noScrobble) End(ctx context.Context, p music.ScrobblePlay, seconds int, ended bool) error {
	return music.ErrUnsupported
}

type noListening struct{}

func (noListening) WeekMinutes(ctx context.Context, start time.Time, current bool) ([7]int, bool, error) {
	return *new([7]int), *new(bool), music.ErrUnsupported
}

func (noListening) Listens(ctx context.Context, cursor string, size int) ([]music.Listen, string, error) {
	return *new([]music.Listen), *new(string), music.ErrUnsupported
}

type noDownload struct{}

func (noDownload) Stream(ctx context.Context, id, quality string) (*music.Stream, error) {
	return *new(*music.Stream), music.ErrUnsupported
}

type noRecognize struct{}

func (noRecognize) Match(ctx context.Context, pcm []float32, rate int) ([]music.Recognized, error) {
	return *new([]music.Recognized), music.ErrUnsupported
}

type noMessages struct{}

func (noMessages) Conversations(ctx context.Context, offset int) (music.ConversationsPage, error) {
	return *new(music.ConversationsPage), music.ErrUnsupported
}

func (noMessages) History(ctx context.Context, user string, before int64) (music.HistoryPage, error) {
	return *new(music.HistoryPage), music.ErrUnsupported
}

func (noMessages) Send(ctx context.Context, user string, message music.Outgoing) error {
	return music.ErrUnsupported
}

func (noMessages) Read(ctx context.Context, user string) error {
	return music.ErrUnsupported
}

func (noMessages) StickerGroups(ctx context.Context) ([]music.StickerGroup, error) {
	return *new([]music.StickerGroup), music.ErrUnsupported
}

func (noMessages) StickerPage(ctx context.Context, group, cursor string) (music.StickerPage, error) {
	return *new(music.StickerPage), music.ErrUnsupported
}

func (noMessages) Emoji(ctx context.Context) ([]music.SmallEmoji, error) {
	return *new([]music.SmallEmoji), music.ErrUnsupported
}

type noTogether struct{}

func (noTogether) Status(ctx context.Context) (music.RoomState, error) {
	return *new(music.RoomState), music.ErrUnsupported
}

func (noTogether) Create(ctx context.Context) (music.Room, error) {
	return *new(music.Room), music.ErrUnsupported
}

func (noTogether) Parse(ctx context.Context, text string) (music.Invitation, error) {
	return *new(music.Invitation), music.ErrUnsupported
}

func (noTogether) Link(ctx context.Context, room, inviter, song string) (string, error) {
	return *new(string), music.ErrUnsupported
}

func (noTogether) Check(ctx context.Context, room string) (music.RoomCheck, error) {
	return *new(music.RoomCheck), music.ErrUnsupported
}

func (noTogether) Accept(ctx context.Context, room, inviter string) (music.Room, error) {
	return *new(music.Room), music.ErrUnsupported
}

func (noTogether) Invite(ctx context.Context, room, user string) error {
	return music.ErrUnsupported
}

func (noTogether) Sync(ctx context.Context, room string) (music.RoomSnapshot, error) {
	return *new(music.RoomSnapshot), music.ErrUnsupported
}

func (noTogether) Heartbeat(ctx context.Context, room, song string, playing bool, progress int64) (music.RoomBeat, error) {
	return *new(music.RoomBeat), music.ErrUnsupported
}

func (noTogether) Send(ctx context.Context, room string, report music.RoomReport) error {
	return music.ErrUnsupported
}

func (noTogether) Replace(ctx context.Context, room string, list music.RoomList) error {
	return music.ErrUnsupported
}

func (noTogether) End(ctx context.Context, room string) (music.RoomTotals, error) {
	return *new(music.RoomTotals), music.ErrUnsupported
}
