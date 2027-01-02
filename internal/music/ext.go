package music

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Cloudy's extensions: what a source may do beyond what mygo-music asks of
// every plugin. A plugin says which it does, and their versions, in the
// "cloudy" field of its plugin.json, and has them under one export,
// `export const cloudy = { discover: { daily() {…} }, … }`, which an app
// that doesn't know them leaves alone. docs/plugins.md is the contract.
//
// Each group is an interface; Ext holds those a source does. The views
// show what a group needs only where its field isn't nil, and never name
// a source.

// Ext is what a source does of Cloudy's extensions.
type Ext struct {
	Membership Membership
	Discover   Discover
	Radio      Radio
	Library    Library
	Threads    Threads
	SongInfo   SongInfo
	Podcasts   Podcasts
	Social     Social
	Cloud      Cloud
	Scrobble   Scrobble
	Listening  Listening
	Download   Download
	Recognize  Recognize
	Messages   Messages
	Together   Together
	Companion  Companion
	Extras     Extras

	// ScrobbleEndOnly skips Start and reports only plays that ended or reached 30 seconds.
	ScrobbleEndOnly bool
}

// The groups' names, as plugin.json and Info.Extensions have them.
const (
	ExtMembership = "membership"
	ExtDiscover   = "discover"
	ExtRadio      = "radio"
	ExtLibrary    = "library"
	ExtThreads    = "threads"
	ExtSongInfo   = "songInfo"
	ExtPodcasts   = "podcasts"
	ExtSocial     = "social"
	ExtCloud      = "cloud"
	ExtScrobble   = "scrobble"
	ExtListening  = "listening"
	ExtDownload   = "download"
	ExtMessages   = "messages"
	ExtTogether   = "together"
	ExtCompanion  = "companion"
	ExtExtras     = "extras"
)

// Membership is the listener's account beyond signing in.
type Membership interface {
	// ImportCookie signs in with the cookie the listener copied from the
	// source's website.
	ImportCookie(ctx context.Context, text string) (*Account, error)
	// Memberships are what the listener pays for, if anything.
	Memberships(ctx context.Context) ([]MemberPlan, error)
}

// MemberPlan is a membership the listener has.
type MemberPlan struct {
	// ID is what a Quality's Needs names it by.
	ID    string `json:"id,omitempty"`
	Name  string `json:"name"`
	Level int    `json:"level,omitempty"`
	// Color is what its mark is filled with, #rrggbb.
	Color string `json:"color,omitempty"`
	// Expires is when, in Unix milliseconds; 0 for never.
	Expires int64 `json:"expires,omitempty"`
}

// Discover is what the source picks for the listener.
type Discover interface {
	// Daily are today's songs picked for the listener.
	Daily(ctx context.Context) ([]Track, error)
	// Dislike takes a daily song away, and answers the song in its place,
	// if any.
	Dislike(ctx context.Context, id string) (*Track, error)
	HistoryDates(ctx context.Context) (*HistoryDays, error)
	HistoryDaily(ctx context.Context, date string) ([]Track, error)

	Styles(ctx context.Context) ([]StyleCategory, error)
	StyleDaily(ctx context.Context) (*StyleSongs, error)
	SaveStyleTags(ctx context.Context, category string, tags []string) error

	Featured(ctx context.Context, limit int) ([]Playlist, error)
	Recommended(ctx context.Context) ([]Playlist, error)
	Charts(ctx context.Context) ([]Playlist, error)
	Category(ctx context.Context, category string, limit int) ([]Playlist, error)
	HighQuality(ctx context.Context, limit int) ([]Playlist, error)

	// Suggestions are what a search being typed may be after, of each
	// kind.
	Suggestions(ctx context.Context, query string) (*Suggestions, error)
}

// HistoryDays are the past days whose picks the listener may look back at.
type HistoryDays struct {
	Dates []string `json:"dates,omitempty"` // YYYY-MM-DD
	// Note is what the source says of them, as why there are none.
	Note string `json:"note,omitempty"`
}

// StyleCategory is a kind of style, with the tags the listener may pick.
type StyleCategory struct {
	ID   string     `json:"id"`
	Name string     `json:"name"`
	Tags []StyleTag `json:"tags,omitempty"`
}

type StyleTag struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category,omitempty"`
}

// StyleSongs are songs picked of the styles picked.
type StyleSongs struct {
	Picked StyleCategory `json:"picked"`
	Tracks []Track       `json:"tracks,omitempty"`
}

// Suggestions are a search's suggestions of each kind, in the order the
// source puts the kinds.
type Suggestions struct {
	Tracks    []Track    `json:"tracks,omitempty"`
	Artists   []Artist   `json:"artists,omitempty"`
	Albums    []Album    `json:"albums,omitempty"`
	Playlists []Playlist `json:"playlists,omitempty"`
	// Order names the kinds: tracks, artists, albums, playlists.
	Order []string `json:"order,omitempty"`
}

// FM modes: what the personal FM picks songs by.
const (
	FMDefault  = "DEFAULT"    // the listener's taste
	FMFamiliar = "FAMILIAR"   // songs like those they know
	FMExplore  = "EXPLORE"    // songs new to them
	FMScene    = "SCENE_RCMD" // official mood / scene / genre / language roaming
)

// DouhuaTimbreKey is the verified NetEase private DJ voice identifier for 豆花.
const DouhuaTimbreKey = "F793-C2"

// DJIntroClip is one ordered commentary clip in an intro voiceover.
type DJIntroClip struct {
	AudioURL   string  `json:"audioUrl"`
	DurationMS int64   `json:"durationMs,omitempty"`
	GainDB     float64 `json:"gainDb,omitempty"`
}

// DJIntro carries an ephemeral verified intro commentary overlay played over a
// song's opening with smooth music ducking. Kept strictly in memory (never
// persisted to disk, session files, or listening history).
type DJIntro struct {
	AudioURL   string        `json:"audioUrl,omitempty"`
	Voice      string        `json:"voice,omitempty"`
	DurationMS int64         `json:"durationMs,omitempty"`
	GainDB     float64       `json:"gainDb,omitempty"`
	Clips      []DJIntroClip `json:"clips,omitempty"`
}

// IntroClips returns the ordered commentary clips for d, falling back to its
// single AudioURL when Clips is empty.
func (d *DJIntro) IntroClips() []DJIntroClip {
	if d == nil {
		return nil
	}
	if len(d.Clips) > 0 {
		return d.Clips
	}
	if d.AudioURL == "" {
		return nil
	}
	return []DJIntroClip{{
		AudioURL:   d.AudioURL,
		DurationMS: d.DurationMS,
		GainDB:     d.GainDB,
	}}
}

var allowedDJAudioHosts = []string{"music.126.net", "music.163.com"}

// ValidDJAudioURL reports whether raw is an HTTPS URL on a trusted NetEase
// audio CDN host.
func ValidDJAudioURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.EqualFold(u.Scheme, "https") {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" {
		return false
	}
	for _, allowed := range allowedDJAudioHosts {
		if host == allowed || strings.HasSuffix(host, "."+allowed) {
			return true
		}
	}
	return false
}

// Companion supplies optional intro commentary overlays (such as NetEase
// Private DJ / Douhua) for tracks played from this source.
type Companion interface {
	// Verify checks that the listener's account can currently use companion
	// commentary (e.g. verified 豆花 F793-C2 voice).
	Verify(ctx context.Context) error
	// Intros resolves verified intro commentary overlays for track IDs in one
	// batched lookup. Missing tracks are omitted from the returned map.
	Intros(ctx context.Context, ids []string) (map[string]*DJIntro, error)
}

// Radio is the source's own endless radio, apart from its stations.
type Radio interface {
	// FM is the next songs of the personal radio in mode, "" for its
	// usual.
	FM(ctx context.Context, mode string) ([]Track, error)
	// Trash tells the radio the listener doesn't want the song.
	Trash(ctx context.Context, id string) error
	// HeartMode is more like song, of the playlist of liked songs,
	// starting from start.
	HeartMode(ctx context.Context, song, start, playlist string) ([]Track, error)
	// Style is a few songs of a style and a language to roam, by the names
	// docs/plugins.md has for them, either "" for any: different ones each
	// time, or none. ErrUnsupported is a style the source can't tell.
	Style(ctx context.Context, style, language string, limit int) ([]Track, error)
}

// Library is more of the listener's music than every source has.
type Library interface {
	// UserPlaylists are those a listener made and saved.
	UserPlaylists(ctx context.Context, user string) (made, saved []Playlist, err error)
	// Summary is a playlist without its tracks, as its head shows it.
	Summary(ctx context.Context, id string) (*Playlist, error)
	// MoveTracks moves tracks of a playlist before another, "" for the
	// end, and answers the playlist's tracks in their new order.
	MoveTracks(ctx context.Context, playlist string, ids []string, before string) ([]string, error)
	// LikedIDs are all the songs a listener likes, at once.
	LikedIDs(ctx context.Context, user string) ([]string, error)
	// Details are tracks by their IDs, in that order.
	Details(ctx context.Context, ids []string) ([]Track, error)
	ArtistSongs(ctx context.Context, id string, limit, offset int) (*Page, error)
	ArtistAlbums(ctx context.Context, id string, limit, offset int) (*AlbumList, error)
	FollowedArtists(ctx context.Context) ([]Artist, error)
}

// Threads are comments on anything with a Thread: songs, albums,
// playlists, episodes.
type Threads interface {
	Comments(ctx context.Context, thread string, offset, limit int) (*CommentPage, error)
	Post(ctx context.Context, thread, text string) (*Comment, error)
	Delete(ctx context.Context, thread, id string) error
	Like(ctx context.Context, thread, id string, on bool) error
	// Counts are how often what the thread is of was saved, commented on
	// and shared.
	Counts(ctx context.Context, thread string) (*Counts, error)
}

type Counts struct {
	Saved    int `json:"saved,omitempty"`
	Comments int `json:"comments,omitempty"`
	Shares   int `json:"shares,omitempty"`
}

// SongInfo is what the source knows of a song beyond its name.
type SongInfo interface {
	// Choruses are where songs' choruses are, as the source marks them.
	Choruses(ctx context.Context, ids []string) (map[string]Chorus, error)
	Wiki(ctx context.Context, id string) (*SongWiki, error)
	// Tags are a song's genres and moods.
	Tags(ctx context.Context, id string) (genres, moods []string, err error)
	// RedCount is how many listeners like the song.
	RedCount(ctx context.Context, id string) (*RedCount, error)
	ArtistIntro(ctx context.Context, id string) (*ArtistIntro, error)
}

// Chorus is where a song's chorus is, in milliseconds.
type Chorus struct {
	Start int64 `json:"start"`
	End   int64 `json:"end"`
}

func (c Chorus) Span() (start, end time.Duration) {
	return time.Duration(c.Start) * time.Millisecond, time.Duration(c.End) * time.Millisecond
}

type RedCount struct {
	Count int `json:"count"`
	// Description is the count as the source words it: 10w+.
	Description string `json:"description,omitempty"`
}

type ArtistIntro struct {
	Brief    string         `json:"brief,omitempty"`
	Sections []IntroSection `json:"sections,omitempty"`
}

type IntroSection struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// SongWiki is what the source's wiki says of a song.
type SongWiki struct {
	Album       *WikiSong      `json:"album,omitempty"`
	Intro       string         `json:"intro,omitempty"`
	Credits     []WikiCredit   `json:"credits,omitempty"`
	AlbumAwards []WikiLine     `json:"albumAwards,omitempty"`
	Artists     []WikiArtist   `json:"artists,omitempty"`
	Versions    []WikiSong     `json:"versions,omitempty"`
	Facts       []WikiFact     `json:"facts,omitempty"`
	Awards      []WikiLine     `json:"awards,omitempty"`
	Shows       []string       `json:"shows,omitempty"`
	Sheets      int            `json:"sheets,omitempty"`
	Review      *WikiReview    `json:"review,omitempty"`
	Memory      []WikiLine     `json:"memory,omitempty"`
	Similar     []WikiSong     `json:"similar,omitempty"`
	Playlists   []WikiPlaylist `json:"playlists,omitempty"`
	// Features are what the wiki says of the song's sound, for picking a
	// scene to it, as the source reads its own facts.
	Features SongFeatures `json:"features,omitempty"`
}

// Empty reports whether the wiki says nothing of its song.
func (w *SongWiki) Empty() bool {
	return w == nil || len(w.Facts) == 0 && len(w.Awards) == 0 && len(w.Shows) == 0 && w.Sheets == 0 &&
		w.Review == nil && len(w.Memory) == 0 && len(w.Similar) == 0 && len(w.Playlists) == 0 &&
		w.Album == nil && w.Intro == "" && len(w.Credits) == 0 && len(w.Artists) == 0 && len(w.Versions) == 0
}

// SongFeatures are a song's sound, in words the app knows.
type SongFeatures struct {
	Genres       []string `json:"genres,omitempty"`
	Moods        []string `json:"moods,omitempty"`
	Scenes       []string `json:"scenes,omitempty"`
	Languages    []string `json:"languages,omitempty"`
	BPM          float64  `json:"bpm,omitempty"`
	Instrumental bool     `json:"instrumental,omitempty"`
}

type WikiSong struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Artist   string `json:"artist,omitempty"`
	ImageURL string `json:"imageUrl,omitempty"`
}

type WikiCredit struct {
	Role   string       `json:"role"`
	People []WikiPerson `json:"people,omitempty"`
}

type WikiPerson struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
}

type WikiArtist struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	ImageURL string   `json:"imageUrl,omitempty"`
	Roles    []string `json:"roles,omitempty"`
	Brief    string   `json:"brief,omitempty"`
}

type WikiFact struct {
	Label  string   `json:"label"`
	Values []string `json:"values,omitempty"`
}

type WikiLine struct {
	Title  string `json:"title"`
	Detail string `json:"detail,omitempty"`
}

type WikiPlaylist struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ImageURL string `json:"imageUrl,omitempty"`
}

type WikiReview struct {
	By   string `json:"by,omitempty"`
	Text string `json:"text"`
}

// Podcasts is more of the source's shows than every source has.
type Podcasts interface {
	Recommended(ctx context.Context) ([]Show, error)
	Hot(ctx context.Context, limit, offset int) ([]Show, bool, error)
	// Created are the shows a listener makes.
	Created(ctx context.Context, user string) ([]Show, error)
	// Liked says which of the episodes the listener likes.
	Liked(ctx context.Context, episodes []string) (map[string]bool, error)
	// Episodes are a page of a show's, apart from the show itself.
	Episodes(ctx context.Context, show string, limit, offset int) (*Page, error)
}

// Social is the source's listeners and what they do.
type Social interface {
	User(ctx context.Context, id string) (*User, error)
	// Events are what a listener shared, before the time before (0 for
	// the latest), and the time to go on before.
	Events(ctx context.Context, user string, limit int, before int64) (*EventPage, error)
	// Ranking is what a listener played most, of all time.
	Ranking(ctx context.Context, user string) ([]Ranked, error)
	ListenTotal(ctx context.Context, user string) (*ListenTotal, error)
	// Plays are the listener's latest plays, on any device.
	Plays(ctx context.Context, limit int) ([]Play, error)
}

type EventPage struct {
	Events []Event `json:"events,omitempty"`
	Last   int64   `json:"last,omitempty"`
	More   bool    `json:"more,omitempty"`
}

// Event is something a listener shared.
type Event struct {
	ID       string    `json:"id"`
	Time     int64     `json:"time"` // Unix milliseconds
	User     User      `json:"user"`
	Pictures []string  `json:"pictures,omitempty"`
	Likes    int       `json:"likes,omitempty"`
	Comments int       `json:"comments,omitempty"`
	Shares   int       `json:"shares,omitempty"`
	Text     string    `json:"text,omitempty"`
	Track    *Track    `json:"track,omitempty"`
	Album    *Album    `json:"album,omitempty"`
	Artist   *Artist   `json:"artist,omitempty"`
	Playlist *Playlist `json:"playlist,omitempty"`
	// Video says it shares a video, which the app can't play.
	Video bool `json:"video,omitempty"`
	// Forwarded is who first shared what this one passes on.
	Forwarded string `json:"forwarded,omitempty"`
}

type Ranked struct {
	Track Track `json:"track"`
	Plays int   `json:"plays,omitempty"`
	Score int   `json:"score,omitempty"`
}

type ListenTotal struct {
	Songs int `json:"songs"`
	Days  int `json:"days"`
}

// Play is a play of the listener's, on whatever device.
type Play struct {
	Track  Track  `json:"track"`
	At     int64  `json:"at"` // Unix milliseconds
	Device string `json:"device,omitempty"`
}

// Cloud is the listener's own songs, uploaded to the source.
type Cloud interface {
	List(ctx context.Context) (*CloudDrive, error)
	// Delete takes files out of it, by their IDs (CloudDrive.File), and
	// answers those it took.
	Delete(ctx context.Context, ids []string) ([]string, error)
	// Upload puts the file at path in it, telling progress how far it
	// went, and answers the song's ID.
	Upload(ctx context.Context, path string, meta UploadMeta, progress func(sent, total int64)) (string, error)
	// Lyrics are those of a song in it.
	Lyrics(ctx context.Context, id string) (*Lyrics, error)
}

type CloudDrive struct {
	Tracks []Track `json:"tracks,omitempty"`
	// Files are the drive's own files of Tracks, one each in their order,
	// where the drive knows them by other IDs than their songs': a song
	// matched to another of the source's keeps that one's ID.
	Files []CloudFile `json:"files,omitempty"`
	// Used and Max are the bytes the songs take and may take.
	Used int64 `json:"used"`
	Max  int64 `json:"max"`
}

// CloudFile is a file of the drive: its ID, and its size in bytes.
type CloudFile struct {
	ID   string `json:"id"`
	Size int64  `json:"size,omitempty"`
}

// File is the drive's file of the song t is, ok false for a song not in
// it. Without Files, a song's file has the song's ID.
func (d *CloudDrive) File(t Track) (f CloudFile, ok bool) {
	if d == nil {
		return CloudFile{}, false
	}
	for i := range d.Tracks {
		if d.Tracks[i].Key() != t.Key() {
			continue
		}
		if i < len(d.Files) {
			return d.Files[i], true
		}
		return CloudFile{ID: t.ID}, true
	}
	return CloudFile{}, false
}

// Remove takes the songs of the files ids out of d, as the drive took
// them, and their bytes from Used.
func (d *CloudDrive) Remove(ids []string) {
	tracks := make([]Track, 0, len(d.Tracks))
	var files []CloudFile
	for i, t := range d.Tracks {
		f := CloudFile{ID: t.ID}
		if i < len(d.Files) {
			f = d.Files[i]
		}
		if slices.Contains(ids, f.ID) {
			d.Used = max(0, d.Used-f.Size)
			continue
		}
		tracks = append(tracks, t)
		if i < len(d.Files) {
			files = append(files, f)
		}
	}
	d.Tracks, d.Files = tracks, files
}

// UploadMeta is what a file's tags say of it.
type UploadMeta struct {
	Title  string `json:"title,omitempty"`
	Artist string `json:"artist,omitempty"`
	Album  string `json:"album,omitempty"`
}

// Scrobble tells the source what was heard, as it counts plays.
type Scrobble interface {
	Start(ctx context.Context, p ScrobblePlay) error
	End(ctx context.Context, p ScrobblePlay, seconds int, ended bool) error
}

// ScrobblePlay is a play told to the source.
type ScrobblePlay struct {
	Track Track `json:"track"`
	// From is the playlist or album it plays from, if any, of the kind
	// FromKind: playlist, album.
	From     string `json:"from,omitempty"`
	FromKind string `json:"fromKind,omitempty"`
	Duration int64  `json:"duration"` // milliseconds
	// Quality is the one it plays at, if known.
	Quality string `json:"quality,omitempty"`
}

// Listening is the source's own record of the listener's listening.
type Listening interface {
	// WeekMinutes are how many minutes the listener listened each day of
	// the week from start, Sunday first, and whether the source knew.
	WeekMinutes(ctx context.Context, start time.Time, current bool) ([7]int, bool, error)
	// Listens are a page of the listener's plays, from cursor ("" for the
	// latest), and the cursor to go on from.
	Listens(ctx context.Context, cursor string, size int) ([]Listen, string, error)
}

type Listen struct {
	Track     Track  `json:"track"`
	At        int64  `json:"at"` // Unix milliseconds
	Device    string `json:"device,omitempty"`
	DeviceID  string `json:"deviceId,omitempty"`
	Kind      string `json:"kind,omitempty"`
	Effective bool   `json:"effective,omitempty"`
}

// Download is a source's leave to keep its songs as files. Playing a song
// isn't leave to save it: a source without Download has nothing saved.
type Download interface {
	Stream(ctx context.Context, id, quality string) (*Stream, error)
}

// ExtRecognize names Recognize.
const ExtRecognize = "recognize"

// Recognize names the song a clip of audio is of. Cloudy records the clip,
// and asks again as more is heard; the source only answers for what it is
// given.
type Recognize interface {
	// Match is what the clip may be of, the likeliest first: pcm mono
	// samples at rate a second, between -1 and 1.
	Match(ctx context.Context, pcm []float32, rate int) ([]Recognized, error)
}

// Recognized is a song a clip may be of, and where in it the clip begins,
// in milliseconds, if the source says.
type Recognized struct {
	Track Track  `json:"track"`
	Start *int64 `json:"start,omitempty"`
}

// Messages are conversations between the listener and one other person.
type Messages interface {
	Conversations(ctx context.Context, offset int) (ConversationsPage, error)
	// History starts at the newest messages when before is zero.
	History(ctx context.Context, user string, before int64) (HistoryPage, error)
	Send(ctx context.Context, user string, message Outgoing) error
	// Read clears the unread count of this conversation alone.
	Read(ctx context.Context, user string) error
	StickerGroups(ctx context.Context) ([]StickerGroup, error)
	StickerPage(ctx context.Context, group, cursor string) (StickerPage, error)
	Emoji(ctx context.Context) ([]SmallEmoji, error)
}

// ConversationsPage is one page of the inbox.
type ConversationsPage struct {
	Items []Conversation `json:"items"`
	More  bool           `json:"more"`
	Next  int            `json:"next"`
}

// Conversation is the latest news from a person, with an unread count if known.
type Conversation struct {
	User    User   `json:"user"`
	Summary string `json:"summary"`
	Time    int64  `json:"time"`
	Unread  *int   `json:"unread,omitempty"`
}

// HistoryPage says which part of a conversation the reply covers.
type HistoryPage struct {
	Items         []PrivateMessage `json:"items"`
	More          bool             `json:"more"`
	Before        int64            `json:"before"`
	Authoritative bool             `json:"authoritative"`
	Exhausted     bool             `json:"exhausted"`
}

// PrivateMessage is a message as the reader sees it.
type PrivateMessage struct {
	ID      string        `json:"id"`
	Key     string        `json:"key"`
	Time    int64         `json:"time"`
	From    User          `json:"from"`
	To      User          `json:"to"`
	Text    string        `json:"text"`
	Media   *MessageMedia `json:"media,omitempty"`
	Sticker *Sticker      `json:"sticker,omitempty"`
	// EchoText is the original text of a plain message for matching sends.
	// An empty value cannot confirm a send.
	EchoText string `json:"echoText,omitempty"`
}

// MessageMedia is a song, album or playlist shared in a conversation.
type MessageMedia struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	CoverURL string `json:"coverUrl"`
}

// Outgoing is text or a sticker. Kind is "text" or "sticker".
type Outgoing struct {
	Kind    string   `json:"kind"`
	Text    string   `json:"text"`
	Sticker *Sticker `json:"sticker,omitempty"`
}

// StickerGroup is one set of stickers.
type StickerGroup struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// StickerPage has an empty cursor at the end.
type StickerPage struct {
	Items  []Sticker `json:"items"`
	Cursor string    `json:"cursor"`
}

// Sticker may lack an ID when it can only be shown.
type Sticker struct {
	ID           string `json:"id"`
	Group        string `json:"group"`
	URL          string `json:"url"`
	AlternateURL string `json:"alternateUrl"`
	Name         string `json:"name"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	Format       string `json:"format"`
}

// SmallEmoji replaces a marker in the text with a picture.
type SmallEmoji struct {
	Classic bool   `json:"classic,omitempty"`
	Marker  string `json:"marker"`
	URL     string `json:"url"`
}

// Together lets the listener share a queue and its playback with a friend.
type Together interface {
	Status(ctx context.Context) (RoomState, error)
	Create(ctx context.Context) (Room, error)
	// Parse finds an invitation without joining the room.
	Parse(ctx context.Context, text string) (Invitation, error)
	Link(ctx context.Context, room, inviter, song string) (string, error)
	Check(ctx context.Context, room string) (RoomCheck, error)
	Accept(ctx context.Context, room, inviter string) (Room, error)
	Invite(ctx context.Context, room, user string) error
	Sync(ctx context.Context, room string) (RoomSnapshot, error)
	Heartbeat(ctx context.Context, room, song string, playing bool, progress int64) (RoomBeat, error)
	Send(ctx context.Context, room string, report RoomReport) error
	Replace(ctx context.Context, room string, list RoomList) error
	End(ctx context.Context, room string) (RoomTotals, error)
}

// Room names the creator and everyone in the room.
type Room struct {
	ID      string `json:"id"`
	Creator string `json:"creator"`
	Users   []User `json:"users"`
}

// RoomState omits the room when the listener has left.
type RoomState struct {
	Room   *Room  `json:"room,omitempty"`
	Status string `json:"status"`
}

// Invitation names the room and who shared it.
type Invitation struct {
	Room    string `json:"room"`
	Inviter string `json:"inviter"`
}

// RoomCheck says whether the listener may join.
type RoomCheck struct {
	Joinable bool   `json:"joinable"`
	Type     string `json:"type"`
	Status   string `json:"status"`
	Text     string `json:"text"`
}

// RoomSnapshot has the last command and list, when known.
type RoomSnapshot struct {
	Command *RoomCommand `json:"command,omitempty"`
	List    *RoomList    `json:"list,omitempty"`
}

// RoomCommand gives the position in milliseconds at the server time of the command.
type RoomCommand struct {
	User      string `json:"user"`
	Type      string `json:"type"`
	Progress  int64  `json:"progress"`
	Playing   bool   `json:"playing"`
	Former    string `json:"former"`
	Song      string `json:"song"`
	ClientSeq int64  `json:"clientSeq"`
	ServerSeq int64  `json:"serverSeq"`
}

// A command's and a report's types.
const (
	RoomGoto     = "GOTO"
	RoomNext     = "NEXT"
	RoomPlay     = "PLAY"
	RoomPause    = "PAUSE"
	RoomProgress = "PROGRESS"
)

// RoomReport describes what the listener just did.
type RoomReport struct {
	Type     string `json:"type"`
	Former   string `json:"former"`
	Song     string `json:"song"`
	Playing  bool   `json:"playing"`
	Progress int64  `json:"progress"`
	Seq      int64  `json:"seq"`
}

// RoomList keeps both orders and each member's revision.
type RoomList struct {
	Display  []string      `json:"display"`
	Random   []string      `json:"random"`
	Mode     string        `json:"mode"`
	Versions []RoomVersion `json:"versions"`
}

// A room list's play modes.
const (
	RoomOrderLoop  = "ORDER_LOOP"
	RoomSingleLoop = "SINGLE_LOOP"
	RoomRandom     = "RANDOM"
)

// RoomVersion counts one member's changes.
type RoomVersion struct {
	User    string `json:"user"`
	Version int64  `json:"version"`
}

// RoomBeat gives the next interval and the server clock in milliseconds.
type RoomBeat struct {
	Next   int64 `json:"next"`
	Server int64 `json:"server"`
}

// RoomTotals counts songs and seconds this time and in all.
type RoomTotals struct {
	Songs      int64 `json:"songs"`
	Seconds    int64 `json:"seconds"`
	AllSongs   int64 `json:"allSongs"`
	AllSeconds int64 `json:"allSeconds"`
}

// Link kinds returned by Extras.ResolveLink.
const (
	LinkTrack    = "track"
	LinkPlaylist = "playlist"
	LinkAlbum    = "album"
	LinkArtist   = "artist"
	LinkShow     = "show"
	LinkEpisode  = "episode"
	LinkUser     = "user"
)

// Comment sort orders accepted by Extras.SortedComments.
const (
	CommentSortRecommend = "recommend"
	CommentSortHot       = "hot"
	CommentSortLatest    = "latest"
)

// Extras provides optional source enhancements beyond the core extension groups:
// similar songs, cloud-drive song matching, share-link resolution, sorted comments,
// live listening counts, new releases, playlist tag catalogs, and track MVs.
type Extras interface {
	SimilarSongs(ctx context.Context, id string, limit int) ([]Track, error)
	CloudMatch(ctx context.Context, fileID, targetID string) error
	ResolveLink(ctx context.Context, text string) (*ResolvedLink, error)
	SortedComments(ctx context.Context, thread, sort string, pageNo, pageSize int, cursor string) (*SortedCommentPage, error)
	ListeningCount(ctx context.Context, id string) (*ListeningCount, error)
	NewSongs(ctx context.Context, area, limit int) ([]Track, error)
	NewAlbums(ctx context.Context, area string, limit, offset int) (*NewAlbumsPage, error)
	PlaylistTags(ctx context.Context) (*PlaylistTagCatalog, error)
	HighQualityByTag(ctx context.Context, tag string, limit int, before int64) (*HighQualityPage, error)
	MVURL(ctx context.Context, id string) (*TrackMV, error)
}

// ResolvedLink is a music resource identified from a shared URL or text.
type ResolvedLink struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	URL  string `json:"url,omitempty"`
}

// SortedCommentPage is a page of comments ordered by recommend, hot, or latest.
type SortedCommentPage struct {
	Comments []Comment `json:"comments,omitempty"`
	Total    int       `json:"total,omitempty"`
	More     bool      `json:"more,omitempty"`
	Cursor   string    `json:"cursor,omitempty"`
}

// ListeningCount reports how many listeners are currently playing a track.
type ListeningCount struct {
	Count int    `json:"count"`
	Text  string `json:"text,omitempty"`
}

// NewAlbumsPage is a page of newly released albums.
type NewAlbumsPage struct {
	Albums []Album `json:"albums,omitempty"`
	Total  int     `json:"total,omitempty"`
	More   bool    `json:"more,omitempty"`
}

// PlaylistTagGroup is one category of playlist tags.
type PlaylistTagGroup struct {
	Name string   `json:"name"`
	Tags []string `json:"tags,omitempty"`
}

// PlaylistTagCatalog lists playlist plaza categories and high-quality tags.
type PlaylistTagCatalog struct {
	Categories      []PlaylistTagGroup `json:"categories,omitempty"`
	HighQualityTags []string           `json:"highQualityTags,omitempty"`
}

// HighQualityPage is a cursor-paginated page of high-quality playlists.
type HighQualityPage struct {
	Playlists []Playlist `json:"playlists,omitempty"`
	More      bool       `json:"more,omitempty"`
	LastTime  int64      `json:"lastTime,omitempty"`
}

// TrackMV describes a playable music video for a track.
type TrackMV struct {
	MVID     string `json:"mvId"`
	Title    string `json:"title,omitempty"`
	Artist   string `json:"artist,omitempty"`
	CoverURL string `json:"coverUrl,omitempty"`
	URL      string `json:"url"`
	Quality  int    `json:"quality,omitempty"`
	Duration int64  `json:"duration,omitempty"`
}
