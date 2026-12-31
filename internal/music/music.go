// Package music is what Cloudy knows of music, whichever source it came
// from: tracks, albums, artists, playlists and the like, and what a source
// does (source.go, ext.go).
//
// The types and their JSON follow egoist/mygo-music's internal/music, so
// that its plugins work in Cloudy and Cloudy's in it: the fields Cloudy adds
// are left out of the JSON when empty, and an app that doesn't know them
// skips them. IDs are the source's own strings and mean nothing outside it:
// a thing is told apart from another by its Ref, source and ID together.
package music

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Artist struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ImageURL string `json:"imageUrl,omitempty"`
	// Following says the listener follows them.
	Following bool `json:"following,omitempty"`

	// What an artist's own page says of them, where the source has it.
	WideURL    string   `json:"wideUrl,omitempty"` // a wide picture, for a page's head
	Alias      []string `json:"alias,omitempty"`
	Trans      string   `json:"trans,omitempty"` // their name translated
	Brief      string   `json:"brief,omitempty"`
	TrackCount int      `json:"trackCount,omitempty"`
	AlbumCount int      `json:"albumCount,omitempty"`
	// UserID is the listener's account of the artist's, if they have one.
	UserID string `json:"userId,omitempty"`
}

type Album struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	ImageURL string   `json:"imageUrl,omitempty"`
	Artists  []Artist `json:"artists,omitempty"`
	Released string   `json:"released,omitempty"` // as the source has it, such as 2024-03-01
	// Saved says the listener saved it.
	Saved bool `json:"saved,omitempty"`

	// ReleasedAt is Released in Unix milliseconds, for sorting; 0 if unknown.
	ReleasedAt  int64  `json:"releasedAt,omitempty"`
	TrackCount  int    `json:"trackCount,omitempty"`
	Description string `json:"description,omitempty"`
	Explicit    bool   `json:"explicit,omitempty"`
	// SavedAt is when the listener saved it, Unix milliseconds.
	SavedAt int64 `json:"savedAt,omitempty"`
	// Thread names its comments, for a source of threads.
	Thread string `json:"thread,omitempty"`
	URL    string `json:"url,omitempty"`
	// TagArtist is the album artist a file's tags name, for files only: it
	// keeps an album of songs with guests one.
	TagArtist string `json:"tagArtist,omitempty"`
	// Tracks are the album's, where it came with them.
	Tracks []Track `json:"tracks,omitempty"`
}

type Track struct {
	ID string `json:"id"`
	// Source is the ID of the source the track came from, which it plays
	// through. The source's own answers leave it out; it's filled in for
	// them, and one a source names isn't taken (FromSource).
	Source   string   `json:"source,omitempty"`
	Name     string   `json:"name"`
	Artists  []Artist `json:"artists,omitempty"`
	Album    Album    `json:"album"`
	Duration int64    `json:"duration"` // milliseconds
	// URL is the track's page at its source, for sharing.
	URL string `json:"url,omitempty"`
	// Unavailable says the listener can't play it, or only a preview: a
	// hint for the views and the queue, the stream having the last word.
	Unavailable bool `json:"unavailable,omitempty"`
	// TakenDown distinguishes a missing license from a subscription restriction.
	TakenDown bool `json:"takenDown,omitempty"`
	// AvailabilityUnknown keeps a partial Details reply from clearing a restriction.
	AvailabilityUnknown bool `json:"availabilityUnknown,omitempty"`

	// An episode of a podcast is a track like any other, of the show
	// ShowID. Its ID is its audio's, and EpisodeID the episode's own, which
	// its comments, likes and captions go by.
	ShowID      string `json:"showId,omitempty"`
	EpisodeID   string `json:"episodeId,omitempty"`
	Description string `json:"description,omitempty"`
	Published   string `json:"published,omitempty"`
	// PublishedAt is when, in Unix milliseconds, for sorting; 0 if unknown.
	PublishedAt int64 `json:"publishedAt,omitempty"`

	// No and Disc are where it sits in its album; 0 where unknown.
	No   int `json:"no,omitempty"`
	Disc int `json:"disc,omitempty"`
	// Aliases are other names it goes by, as a film's it is the song of.
	Aliases []string `json:"aliases,omitempty"`
	// Reason says why a recommendation was picked.
	Reason   string `json:"reason,omitempty"`
	Explicit bool   `json:"explicit,omitempty"`
	// Badges are the marks shown by its name: Badge*.
	Badges []string `json:"badges,omitempty"`
	// CoverOf is the song this one covers, where the source knows it.
	CoverOf *Ref `json:"coverOf,omitempty"`
	// Thread names its comments, for a source of threads.
	Thread string `json:"thread,omitempty"`
	// Downloadable hints whether the listener may download it, for a source
	// of downloads: nil for unknown. Download's answer has the last word.
	Downloadable *bool `json:"downloadable,omitempty"`

	// LocalPath is where the song is on this computer, a download or the
	// listener's own file. Cloudy's alone: a source's answer can't set it.
	LocalPath string `json:"-"`

	// DJIntro holds an ephemeral in-memory intro commentary overlay to mix over
	// this song's opening. Never serialized to disk or listening history.
	DJIntro *DJIntro `json:"-"`

	// Extra is the source's own, kept and given back to it as it was in the
	// calls about the track (WithTracks).
	Extra json.RawMessage `json:"extra,omitempty"`
}

// The badges a source may give a track.
const (
	BadgeVIP     = "vip"     // for members
	BadgePreview = "preview" // only a preview plays for the listener
	BadgePaid    = "paid"    // bought, as an album
	BadgeCloud   = "cloud"   // in the listener's own cloud drive
	BadgeSQ      = "sq"      // lossless
	BadgeHiRes   = "hires"
)

// HasBadge reports whether the track has badge b.
func (t Track) HasBadge(b string) bool {
	for _, x := range t.Badges {
		if x == b {
			return true
		}
	}
	return false
}

// Ref is what the track plays by.
func (t Track) Ref() Ref { return Ref{t.Source, t.ID} }

// EpisodeRef is the episode the track is, or the zero Ref for a song.
func (t Track) EpisodeRef() Ref {
	if t.EpisodeID == "" {
		return Ref{}
	}
	return Ref{t.Source, t.EpisodeID}
}

// Key tells tracks apart: two episodes of the same audio are two.
func (t Track) Key() TrackKey { return TrackKey{t.Ref(), t.EpisodeID} }

// IsEpisode reports whether the track is an episode of a podcast.
func (t Track) IsEpisode() bool { return t.EpisodeID != "" }

// HasDJIntro reports whether t carries a verified in-memory intro commentary overlay.
func (t Track) HasDJIntro() bool {
	if t.DJIntro == nil || t.DJIntro.Voice != DouhuaTimbreKey {
		return false
	}
	clips := t.DJIntro.IntroClips()
	if len(clips) == 0 {
		return false
	}
	for _, c := range clips {
		if !ValidDJAudioURL(c.AudioURL) {
			return false
		}
	}
	return true
}

// ArtistNames joins the track's artists as the credits read.
func (t Track) ArtistNames() string {
	names := make([]string, len(t.Artists))
	for i, a := range t.Artists {
		names[i] = a.Name
	}
	return strings.Join(names, ", ")
}

func (t Track) Length() time.Duration { return time.Duration(t.Duration) * time.Millisecond }

type Playlist struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	ImageURL    string  `json:"imageUrl,omitempty"`
	Description string  `json:"description,omitempty"`
	Owner       string  `json:"owner,omitempty"`
	TrackCount  int     `json:"trackCount,omitempty"`
	Mine        bool    `json:"mine,omitempty"`  // the listener's own
	Saved       bool    `json:"saved,omitempty"` // saved from someone else
	Fixed       bool    `json:"fixed,omitempty"` // the listener's, kept by the source: liked songs, say
	Tracks      []Track `json:"tracks,omitempty"`

	OwnerID string `json:"ownerId,omitempty"`
	// Private says only its owner sees it.
	Private    bool    `json:"private,omitempty"`
	PlayCount  float64 `json:"playCount,omitempty"`
	SavedCount int     `json:"savedCount,omitempty"`
	Comments   int     `json:"commentCount,omitempty"`
	Shares     int     `json:"shareCount,omitempty"`
	// Updates says how often it changes, for a chart: 每周四更新.
	Updates string `json:"updates,omitempty"`
	// TrackIDs are all its tracks, in order, where Tracks are only the
	// first: the rest come by Details.
	TrackIDs []string `json:"trackIds,omitempty"`
	// Preview is a chart's first lines, as a list of charts shows them.
	Preview []ChartLine     `json:"preview,omitempty"`
	Thread  string          `json:"thread,omitempty"`
	URL     string          `json:"url,omitempty"`
	Extra   json.RawMessage `json:"extra,omitempty"`
}

// ChartLine is a line of a chart's preview: a song, and who sings it.
type ChartLine struct {
	First  string `json:"first"`
	Second string `json:"second,omitempty"`
}

// ArtistPage is what an artist's page shows.
type ArtistPage struct {
	Artist Artist  `json:"artist"`
	Tracks []Track `json:"tracks,omitempty"`
	Albums []Album `json:"albums,omitempty"`
}

// AlbumPage is what an album's page shows.
type AlbumPage struct {
	Album  Album   `json:"album"`
	Tracks []Track `json:"tracks,omitempty"`
}

// Account is who is signed in to a source.
type Account struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ImageURL string `json:"imageUrl,omitempty"`
	// Page is the Browse page of the listener's own.
	Page string `json:"page,omitempty"`
}

// User is someone with an account at the source: the listener, or another.
type User struct {
	System    bool   `json:"system,omitempty"` // A service account that cannot join a listening room.
	ID        string `json:"id"`
	Name      string `json:"name"`
	ImageURL  string `json:"imageUrl,omitempty"`
	Signature string `json:"signature,omitempty"`
	Followers int    `json:"followers,omitempty"`
	Follows   int    `json:"follows,omitempty"`
}

// SearchKind is what a search looks for.
type SearchKind string

const (
	SearchTracks    SearchKind = "tracks"
	SearchAlbums    SearchKind = "albums"
	SearchArtists   SearchKind = "artists"
	SearchPlaylists SearchKind = "playlists"
	SearchShows     SearchKind = "shows"
	// SearchUsers is Cloudy's, for a source of social.
	SearchUsers SearchKind = "users"
)

// SearchResult is a page of what a search found; only the kind searched
// for is filled in.
type SearchResult struct {
	Tracks    []Track    `json:"tracks,omitempty"`
	Albums    []Album    `json:"albums,omitempty"`
	Artists   []Artist   `json:"artists,omitempty"`
	Playlists []Playlist `json:"playlists,omitempty"`
	Shows     []Show     `json:"shows,omitempty"`
	Users     []User     `json:"users,omitempty"`
	More      bool       `json:"more,omitempty"` // there is a next page
	// Total is how many there are in all, if the source knows.
	Total int `json:"total,omitempty"`
}

// Len is how many things the page holds.
func (r *SearchResult) Len() int {
	return len(r.Tracks) + len(r.Albums) + len(r.Artists) + len(r.Playlists) + len(r.Shows) + len(r.Users)
}

// Page is a page of tracks.
type Page struct {
	Tracks []Track `json:"tracks,omitempty"`
	More   bool    `json:"more,omitempty"`
	Total  int     `json:"total,omitempty"`
}

// AlbumList is a page of albums.
type AlbumList struct {
	Albums []Album `json:"albums,omitempty"`
	More   bool    `json:"more,omitempty"`
}

// Show is a podcast. Its episodes are tracks.
type Show struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ImageURL    string `json:"imageUrl,omitempty"`
	Description string `json:"description,omitempty"`
	Publisher   string `json:"publisher,omitempty"`
	// PublisherPage is the Browse page of who publishes it.
	PublisherPage string `json:"publisherPage,omitempty"`
	EpisodeCount  int    `json:"episodeCount,omitempty"`
	Subscribed    bool   `json:"subscribed,omitempty"`

	PublisherID string  `json:"publisherId,omitempty"`
	Category    string  `json:"category,omitempty"`
	Subscribers int64   `json:"subscribers,omitempty"`
	PlayCount   float64 `json:"playCount,omitempty"`
	Comments    int     `json:"commentCount,omitempty"`
	Shares      int     `json:"shareCount,omitempty"`
	// Note is a line on why to listen, as lists show it.
	Note string `json:"note,omitempty"`
	// LastEpisode is the name of its latest.
	LastEpisode string `json:"lastEpisode,omitempty"`
	Thread      string `json:"thread,omitempty"`
	URL         string `json:"url,omitempty"`
}

// ShowPage is a show and a page of its episodes.
type ShowPage struct {
	Show     Show    `json:"show"`
	Episodes []Track `json:"episodes,omitempty"`
	More     bool    `json:"more,omitempty"`
}

// Station is an endless radio: it goes on with what StationNext gives.
type Station struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	ImageURL    string `json:"imageUrl,omitempty"`
}

// Comment is what a listener said.
type Comment struct {
	ID        string `json:"id"`
	Author    string `json:"author"`
	AvatarURL string `json:"avatarUrl,omitempty"`
	Text      string `json:"text"`
	Time      int64  `json:"time,omitempty"` // milliseconds since 1970
	Likes     int    `json:"likes,omitempty"`
	Liked     bool   `json:"liked,omitempty"`

	AuthorID string `json:"authorId,omitempty"`
	// Location is where the source says the author was.
	Location string `json:"location,omitempty"`
	// Replied are the comments this one answers.
	Replied []Reply `json:"replied,omitempty"`
}

// Reply is a comment answered, as the answer quotes it.
type Reply struct {
	Author string `json:"author"`
	Text   string `json:"text"`
}

// CommentPage is a page of comments.
type CommentPage struct {
	Comments []Comment `json:"comments,omitempty"`
	Total    int       `json:"total,omitempty"`
	More     bool      `json:"more,omitempty"`
	// Hot are the most liked, which a source of threads gives on the first
	// page.
	Hot []Comment `json:"hot,omitempty"`
}

// Stream is audio the app plays itself.
type Stream struct {
	MD5     string            `json:"md5,omitempty"`
	URL     string            `json:"url"`
	Type    string            `json:"type"` // mp3, flac, ogg, wav, m4a or aac
	Quality string            `json:"quality,omitempty"`
	BitRate int               `json:"bitRate,omitempty"`
	Size    int64             `json:"size,omitempty"`
	Peak    float64           `json:"peak,omitempty"`
	Gain    float64           `json:"gain,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

// Lyrics are a track's words: as LRC, or as timed Lines, which can time
// each word and are used if there are any.
type Lyrics struct {
	LRC         string      `json:"lrc,omitempty"`
	Translation string      `json:"translation,omitempty"` // LRC too
	Lines       []LyricLine `json:"lines,omitempty"`
	// Roman is how the words are said, in Latin letters, as LRC.
	Roman string `json:"roman,omitempty"`
}

// LyricLine is a line of timed lyrics, in milliseconds from the start.
type LyricLine struct {
	Start       int64       `json:"start"`
	End         int64       `json:"end,omitempty"`
	Text        string      `json:"text,omitempty"`
	Translation string      `json:"translation,omitempty"`
	Words       []LyricWord `json:"words,omitempty"`
}

// LyricWord is a word of a line, as it's sung.
type LyricWord struct {
	Start int64  `json:"start"`
	End   int64  `json:"end"`
	Text  string `json:"text"`
}

// Lossless reports whether a standard quality ID denotes lossless audio.
func Lossless(level string) bool {
	return level == "lossless" || level == "hires" || level == "jymaster"
}

// Quality is a level of audio a source offers.
type Quality struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// Needs is the membership the level takes, or nil for none.
	Needs *Needs `json:"needs,omitempty"`
}

// Needs is a membership something takes.
type Needs struct {
	// Label marks it, in a word, such as SVIP; Name is it in full, or none
	// where that is Label.
	Label string `json:"label"`
	Name  string `json:"name,omitempty"`
	// Color is what the mark is filled with, #rrggbb.
	Color string `json:"color,omitempty"`
	// Plans are the IDs of the listener's MemberPlans that will do. Without
	// any the mark is all there is.
	Plans []string `json:"plans,omitempty"`
}

// SizedImage is the URL to fetch the picture at u with to show it px
// pixels across: u with its size filled in, where it says it goes with
// {size}, as mygo-music's sources do, else u itself.
func SizedImage(u string, px int) string {
	if px <= 0 {
		px = placeholderSize
	}
	if !strings.Contains(u, "size") {
		return u
	}
	return sizePlaceholder.ReplaceAllLiteralString(u, strconv.Itoa(px))
}

// FullImage is the URL to fetch the picture at u with as large as its source
// has it: u without the parameters its size goes in. A size in the path
// cannot be left out, and is a large one.
func FullImage(u string) string {
	base, query, ok := strings.Cut(u, "?")
	if ok {
		query, fragment, _ := strings.Cut(query, "#")
		var kept []string
		for _, p := range strings.Split(query, "&") {
			if !sizePlaceholder.MatchString(p) {
				kept = append(kept, p)
			}
		}
		u = base
		if len(kept) > 0 {
			u += "?" + strings.Join(kept, "&")
		}
		if fragment != "" {
			u += "#" + fragment
		}
	}
	return SizedImage(u, fullSize)
}

// fullSize is the size FullImage asks for where one must be said.
const fullSize = 2000

// placeholderSize is the size a picture whose URL says where its size goes
// is fetched at where nothing asks for one.
const placeholderSize = 600

// sizePlaceholder is where a picture's URL says its size goes, as a source
// gives it or escaped, as a URL parsed and written again has it.
var sizePlaceholder = regexp.MustCompile(`\{size\}|%7[Bb]size%7[Dd]`)
