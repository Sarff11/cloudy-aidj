package player

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"net"
	"strings"

	"github.com/nya-owo/cloudy/internal/music"
)

// Media is where the player gets what it plays: the streams and lyrics of
// tracks, from the sources they are of. Nothing else of a source is on the
// player's way.
type Media interface {
	Stream(ctx context.Context, ref music.Ref, quality string) (*music.Stream, error)
	Lyrics(ctx context.Context, ref music.Ref) (*music.Lyrics, error)
}

// Stream is what a track plays from: a source's address, with the headers
// it is asked for with, or a file. The cache keeps it beside a song, as
// Cloudy 1.5 did: never its address or headers, which expire.
type Stream struct {
	MD5     string            `json:"md5,omitempty"`
	URL     string            `json:"-"`
	Headers map[string]string `json:"-"`
	// Path is the file the song plays from, a downloaded or the
	// listener's own, or "" for a stream.
	Path string `json:"-"`
	Size int64  `json:"size"` // in bytes
	// Type is the format: mp3, flac and so on.
	Type string `json:"type"`
	// Level is the quality served, which may be below the one asked for.
	Level string `json:"level"`
	// Gain is how many dB to change the track by to sound as loud as
	// others, and Peak its loudest sample, 1 at full scale, or 0 if
	// unknown.
	Gain float64 `json:"gain"`
	Peak float64 `json:"peak"`

	// ownLevel says Level is another source's name for it, rather than one
	// of NetEase's (cacheLevels).
	ownLevel bool

	// FallbackSource is the ID of another enabled source that supplied this
	// stream when the track's own source could not play it, or "" for native
	// playback. Neither field is serialized into the cache metadata so native
	// playback of the same cached file never shows a fallback badge.
	FallbackSource  string `json:"-"`
	FallbackTrackID string `json:"-"`
}

func streamOf(s *music.Stream) *Stream {
	return &Stream{URL: s.URL, MD5: s.MD5, Headers: s.Headers, Size: s.Size, Type: s.Type, Level: s.Quality, Gain: s.Gain, Peak: s.Peak}
}

// online reports whether t plays from a source rather than a file of the
// listener's.
func online(t music.Track) bool { return t.Source != "" && t.Source != music.Local }

// cacheName names t's files in the cache: a NetEase song by its number,
// as since 1.0, so that those kept before still play; another source's
// by a hash of its Ref, which may hold any character.
func cacheName(t music.Track) string {
	if t.Source == "netease" {
		return t.ID
	}
	h := fnv.New64a()
	h.Write([]byte(t.Ref().Key()))
	return fmt.Sprintf("s%016x", h.Sum64())
}

// streamOf asks t's source for its stream at level: an error that names
// no kind is the source's request failing, a type the player cannot take
// (APE, OGG, from the cloud drive) is said so and skipped, rather than
// stopping on the source's word for it (#88).
func (p *Player) streamOf(ctx context.Context, t music.Track, level string) (*Stream, error) {
	if !online(t) {
		// Nothing to ask a source for, as an episode without its audio:
		// skipped as a song NetEase has no stream of.
		return nil, music.ErrUnavailable
	}
	if p.Media == nil {
		return nil, music.ErrNoSource
	}
	if t.Unavailable && t.TakenDown && !t.IsEpisode() && p.FallbackStream != nil {
		if out, ok := p.fallbackStream(ctx, t); ok {
			return out, nil
		}
	}
	st, err := p.Media.Stream(music.WithTracks(ctx, t), t.Ref(), level)
	if err == nil {
		out := streamOf(st)
		out.ownLevel = t.Source != music.NetEase
		return out, nil
	}
	if !t.IsEpisode() && p.FallbackStream != nil &&
		(errors.Is(err, music.ErrUnavailable) || errors.Is(err, music.ErrNoStream)) {
		if out, ok := p.fallbackStream(ctx, t); ok {
			return out, nil
		}
	}
	return nil, sourceErr(ctx, err)
}

func (p *Player) fallbackStream(ctx context.Context, t music.Track) (*Stream, bool) {
	if ctx.Err() != nil {
		return nil, false
	}
	st, srcID, trackID, err := p.FallbackStream(ctx, t)
	if err != nil || st == nil || st.URL == "" || srcID == "" || trackID == "" {
		return nil, false
	}
	out := streamOf(st)
	out.ownLevel = srcID != music.NetEase
	out.FallbackSource = srcID
	out.FallbackTrackID = trackID
	return out, true
}

// sourceErr is err, of a source's stream, as the player tells its kinds
// apart.
func sourceErr(ctx context.Context, err error) error {
	var format *music.FormatError
	var network net.Error
	switch {
	case errors.As(err, &format):
		return &UnsupportedError{Format: strings.ToUpper(format.Type)}
	case errors.Is(err, music.ErrUnavailable), errors.Is(err, music.ErrNoStream), errors.Is(err, music.ErrNoSource),
		ctx.Err() != nil, errors.As(err, &network):
		return err
	}
	return &sourceError{err}
}

// sourceError is an error of a source's that says nothing of the track: a
// request that failed, which may not the next time.
type sourceError struct{ err error }

func (e *sourceError) Error() string { return e.err.Error() }
func (e *sourceError) Unwrap() error { return e.err }
