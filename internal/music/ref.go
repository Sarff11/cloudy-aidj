package music

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Ref names a thing at a source: a track, an album, a playlist, an artist,
// a show. Two sources may each have a thing of the same ID, so a thing is
// its Ref, never its ID alone. The zero Ref is nothing.
type Ref struct {
	Source string `json:"source"`
	ID     string `json:"id"`
}

// Local is the source of the listener's own files, which Cloudy keeps
// itself.
const Local = "local"

// NetEase is the source ID of NetEase Cloud Music, which its official
// plugin claims.
const NetEase = "netease"

// SourceLabel names an absent source when no plugin can supply its name.
func SourceLabel(id string) string {
	if id == NetEase {
		return "网易云音乐"
	}
	return id
}

// WhyMissing, if set, says why the plugin of an installed source isn't
// one, as the listener turned it off: "" for none installed.
var WhyMissing func(id string) string

// MissingSongSource explains why a restored song has no provider.
func MissingSongSource(id string) string {
	return "这首歌来自" + SourceLabel(id) + "，" + MissingWhy(id)
}

// MissingWhy is why the source of id isn't there, after its name.
func MissingWhy(id string) string {
	if WhyMissing != nil {
		if why := WhyMissing(id); why != "" {
			return why
		}
	}
	return "它的插件还没有安装"
}

// IsZero reports whether r names nothing.
func (r Ref) IsZero() bool { return r.ID == "" }

// Key is r as one string, for where a string is needed: a JSON object's
// key, an element's key, a log. "netease:186016". It is undone by ParseKey;
// file names use a hash of it instead, an ID being any string.
func (r Ref) Key() string {
	if r.IsZero() {
		return ""
	}
	return r.Source + ":" + escapeID(r.ID)
}

func (r Ref) String() string { return r.Key() }

// ParseKey is the Ref of a Key.
func ParseKey(key string) (Ref, error) {
	source, id, ok := strings.Cut(key, ":")
	if !ok || !ValidSource(source) || id == "" {
		return Ref{}, errors.New("music: not a ref: " + key)
	}
	id, err := url.PathUnescape(id)
	if err != nil {
		return Ref{}, err
	}
	return Ref{source, id}, nil
}

// MarshalText lets a Ref key a JSON object.
func (r Ref) MarshalText() ([]byte, error) { return []byte(r.Key()), nil }

func (r *Ref) UnmarshalText(b []byte) error {
	if len(b) == 0 {
		*r = Ref{}
		return nil
	}
	got, err := ParseKey(string(b))
	if err != nil {
		return err
	}
	*r = got
	return nil
}

// escapeID keeps an ID from reading as more than one: the separator and
// what escapes it are escaped, and what can't go in a file's name or a
// URL's path, the rest left as it is so that keys stay readable.
func escapeID(id string) string {
	if !strings.ContainsAny(id, "%:/\\?#") {
		return id
	}
	var b strings.Builder
	for i := 0; i < len(id); i++ {
		switch c := id[i]; c {
		case '%', ':', '/', '\\', '?', '#':
			b.WriteByte('%')
			b.WriteByte("0123456789ABCDEF"[c>>4])
			b.WriteByte("0123456789ABCDEF"[c&15])
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// ValidSource reports whether s may name a source: lowercase letters,
// digits, dots, dashes and underscores, as plugins' IDs are.
func ValidSource(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

// TrackKey tells tracks apart where two episodes may share their audio:
// the queue, the history, what was heard.
type TrackKey struct {
	Ref       Ref    `json:"ref"`
	EpisodeID string `json:"episodeId,omitempty"`
}

// Key is k as one string.
func (k TrackKey) Key() string {
	if k.EpisodeID == "" {
		return k.Ref.Key()
	}
	return k.Ref.Key() + "/" + escapeID(k.EpisodeID)
}

// FromSource gives tracks a source asked for theirs, whatever they said:
// a source can't pass its tracks off as another's.
func FromSource(source string, tracks []Track) {
	for i := range tracks {
		tracks[i].Source = source
		tracks[i].LocalPath = ""
		if tracks[i].CoverOf != nil {
			tracks[i].CoverOf.Source = source
		}
	}
}

var (
	// ErrSignIn says the listener has to sign in for this.
	ErrSignIn = errors.New("sign in first")
	// ErrRateLimited says the service is limiting requests.
	ErrRateLimited = errors.New("rate limited")
	// ErrSendRejected says the service refused the outgoing message.
	ErrSendRejected = errors.New("message rejected")
	// ErrRoomEnded says the listening room is closed.
	ErrRoomEnded = errors.New("room ended")
	// ErrMultiRoom says the invitation is to a room for more than two.
	ErrMultiRoom = errors.New("room is for more than two people")
	// ErrPublishPending means the upload may have reached the drive.
	ErrPublishPending = errors.New("cloud publication unconfirmed")
	// ErrCloudFull says the cloud drive has no space left.
	ErrCloudFull = errors.New("cloud drive is full")
	// ErrSetup says a setting the source needs is missing.
	ErrSetup = errors.New("the plugin needs setting up")
	// ErrUnavailable says the track can't be played.
	ErrUnavailable = errors.New("not available")
	// ErrNoCopyright is unavailable to everyone, regardless of membership.
	ErrNoCopyright = fmt.Errorf("%w: no copyright", ErrUnavailable)
	// ErrRefused says the source turned the request down, its reason for
	// the listener given with Fail.
	ErrRefused = errors.New("refused")
	// ErrUnsupported says the source doesn't do this.
	ErrUnsupported = errors.New("not supported by this source")
	// ErrNoSource says the source a thing is of isn't installed, or is off.
	ErrNoSource = errors.New("the source isn't installed")
	// ErrRestarting is the ErrNoSource of a source whose plugin stopped as it
	// was asked, to start again or as a newer one: asked anew, it may answer.
	ErrRestarting = fmt.Errorf("%w: its plugin stopped", ErrNoSource)
	// ErrWrongSource says a thing went to a source it isn't of.
	ErrWrongSource = errors.New("not of this source")
	// ErrInPlaylist says every track added is in the playlist already.
	ErrInPlaylist = errors.New("already in the playlist")
	// ErrNoStream says the source answered for the track without an
	// address, and no reason: asked again it may give one, and if it
	// doesn't, again and again, the track is skipped.
	ErrNoStream = errors.New("no stream")
)

// FormatError says a stream is of a format Cloudy doesn't play.
type FormatError struct{ Type string }

func (e *FormatError) Error() string { return "unsupported format " + e.Type }

// Fail is an error of a kind above, with what the source said of it, for
// the listener. Reason gives it back.
func Fail(kind error, reason string) error {
	if reason == "" {
		return kind
	}
	return &failure{kind, reason}
}

type failure struct {
	kind   error
	reason string
}

func (f *failure) Error() string { return f.kind.Error() + ": " + f.reason }
func (f *failure) Unwrap() error { return f.kind }

// Reason is what the source said of why err happened, if it said anything.
func Reason(err error) string {
	var f *failure
	if errors.As(err, &f) {
		return f.reason
	}
	return ""
}
