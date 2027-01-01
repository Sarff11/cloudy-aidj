package app

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/songmatch"
)

const (
	fallbackSearchTimeout = 8 * time.Second
	fallbackCacheCap      = 500
	fallbackMissTTL       = 5 * time.Minute
	fallbackPrefetchTTL   = 30 * time.Second
	fallbackMaxDurationΔ  = 15 * time.Second
	fallbackMaxCandidates = 3
)

type fallbackEntry struct {
	source   string
	track    music.Track
	ok       bool
	at       time.Time
	stream   *music.Stream
	streamAt time.Time
	quality  string
}

type fallbackState struct {
	enabled atomic.Bool

	mu        sync.Mutex
	entries   map[music.Ref]fallbackEntry
	quality   string
	qualities map[string]string
}

// fallbackSources are enabled sources other than exclude that can both search
// and stream tracks, with the main source first when eligible.
func fallbackSources(exclude string) []music.Source {
	var out []music.Source
	mainID := accountSource()
	if mainID != exclude {
		if src, err := sources.Of(music.Ref{Source: mainID}); err == nil && src.Can("search") && src.Can("stream") {
			out = append(out, src)
		}
	}
	for _, src := range sources.All() {
		id := src.Info().ID
		if id == exclude || id == mainID {
			continue
		}
		if src.Can("search") && src.Can("stream") {
			out = append(out, src)
		}
	}
	return out
}

func onlineTrack(t music.Track) bool {
	return t.Source != "" && t.Source != music.Local && t.LocalPath == ""
}

// canFallback reports whether t can try cross-source fallback playback.
func (a *app) canFallback(t *music.Track) bool {
	if !a.settings.SourceFallback || t == nil || !onlineTrack(*t) || t.IsEpisode() || strings.TrimSpace(t.Name) == "" {
		return false
	}
	return len(fallbackSources(t.Source)) > 0
}

// useSourceFallback wires cross-source fallback playback onto the player and
// snapshots the current settings for lock-free/race-free background reads.
func (a *app) useSourceFallback() {
	a.syncFallbackConfig()
	if a.pl != nil {
		a.pl.FallbackStream = func(ctx context.Context, t music.Track) (*music.Stream, string, string, error) {
			return a.resolveFallbackStream(ctx, t, false)
		}
	}
}

// syncFallbackConfig snapshots SourceFallback and per-source quality settings
// so background stream lookups never race with UI writes to a.settings.
func (a *app) syncFallbackConfig() {
	if a.fallback == nil {
		a.fallback = &fallbackState{}
	}
	f := a.fallback
	f.enabled.Store(a.settings.SourceFallback)
	f.mu.Lock()
	f.quality = a.settings.Quality
	f.qualities = maps.Clone(a.settings.SourceQuality)
	f.mu.Unlock()
}

// clearFallbackCache forgets cached cross-source matches (called when plugins,
// source states, or accounts change).
func (a *app) clearFallbackCache() {
	if a.fallback == nil {
		return
	}
	f := a.fallback
	f.mu.Lock()
	f.entries = nil
	f.mu.Unlock()
}

func (a *app) fallbackQualityFor(src music.Source) string {
	id := src.Info().ID
	var mainQ, srcQ string
	if f := a.fallback; f != nil {
		f.mu.Lock()
		mainQ = f.quality
		srcQ = f.qualities[id]
		f.mu.Unlock()
	}
	if neteaseLevels(id) {
		if mainQ != "" {
			return mainQ
		}
		return "exhigh"
	}
	if srcQ != "" {
		return srcQ
	}
	qs := src.Info().Qualities
	if len(qs) == 0 {
		return ""
	}
	return qs[len(qs)/2].ID
}

func fallbackQueryOf(t music.Track) songmatch.Query {
	artists := make([]string, 0, len(t.Artists))
	for _, ar := range t.Artists {
		if name := strings.TrimSpace(ar.Name); name != "" {
			artists = append(artists, name)
		}
	}
	return songmatch.Query{
		Title:    strings.TrimSpace(t.Name),
		Artist:   strings.Join(artists, " / "),
		Duration: t.Length(),
	}
}

func durationClose(want, got time.Duration) bool {
	if want <= 0 || got <= 0 {
		return true
	}
	delta := want - got
	if delta < 0 {
		delta = -delta
	}
	return delta <= fallbackMaxDurationΔ
}

// matchFallbackCandidates searches src for q and returns up to
// fallbackMaxCandidates strictly verified candidates, preferring playable rows.
func matchFallbackCandidates(ctx context.Context, src music.Source, q songmatch.Query) ([]music.Track, error) {
	if q.Title == "" || q.Artist == "" {
		return nil, nil
	}
	sctx, cancel := context.WithTimeout(ctx, fallbackSearchTimeout)
	defer cancel()
	search := func(query string, limit int) ([]music.Track, error) {
		res, err := src.Search(sctx, query, music.SearchTracks, limit, 0)
		if err != nil || res == nil {
			return nil, err
		}
		music.FromSource(src.Info().ID, res.Tracks)
		return res.Tracks, nil
	}
	m, err := songmatch.Find(sctx, q, search, nil)
	if err != nil {
		return nil, err
	}
	if m.Confidence != songmatch.Sure || m.Track == nil {
		return nil, nil
	}
	var out []music.Track
	addIfGood := func(tr music.Track) {
		if tr.ID == "" || tr.TakenDown {
			return
		}
		if !durationClose(q.Duration, tr.Length()) {
			return
		}
		if slices.ContainsFunc(out, func(x music.Track) bool { return x.ID == tr.ID }) {
			return
		}
		out = append(out, tr)
	}
	// Prefer playable candidates among high-ranked matches that agree on
	// artists with the Sure best match.
	bestArtists := strings.ToLower(strings.TrimSpace(m.Track.ArtistNames()))
	for _, cand := range m.Candidates {
		if cand.Unavailable {
			continue
		}
		if cand.ID == m.Track.ID || strings.EqualFold(strings.TrimSpace(cand.Name), strings.TrimSpace(m.Track.Name)) &&
			strings.ToLower(strings.TrimSpace(cand.ArtistNames())) == bestArtists {
			addIfGood(cand)
			if len(out) >= fallbackMaxCandidates {
				return out, nil
			}
		}
	}
	if len(out) == 0 {
		addIfGood(*m.Track)
	}
	return out, nil
}

// resolveFallbackStream finds a playable stream for t from another enabled
// source. When prefetch is true (called from playGrey), the fetched stream is
// held briefly in memory so the player consumes it without a duplicate API call.
func (a *app) resolveFallbackStream(ctx context.Context, t music.Track, prefetch bool) (*music.Stream, string, string, error) {
	f := a.fallback
	if f == nil || !f.enabled.Load() || !onlineTrack(t) || t.IsEpisode() {
		return nil, "", "", music.ErrUnavailable
	}
	q := fallbackQueryOf(t)
	if q.Title == "" || q.Artist == "" {
		return nil, "", "", music.ErrUnavailable
	}
	ref := t.Ref()

	// Check cached positive match or fresh negative miss.
	f.mu.Lock()
	entry, has := f.entries[ref]
	if has && !entry.ok && time.Since(entry.at) > fallbackMissTTL {
		delete(f.entries, ref)
		has = false
	}
	var cachedStream *music.Stream
	if has && entry.ok && !prefetch && entry.stream != nil && time.Since(entry.streamAt) <= fallbackPrefetchTTL {
		cachedStream = entry.stream
		entry.stream = nil
		entry.streamAt = time.Time{}
		f.entries[ref] = entry
	}
	f.mu.Unlock()

	if cachedStream != nil {
		if src, err := sources.Of(music.Ref{Source: entry.source}); err == nil && src.Can("stream") &&
			a.fallbackQualityFor(src) == entry.quality {
			return cachedStream, entry.source, entry.track.ID, nil
		}
	}
	if has && !entry.ok {
		return nil, "", "", music.ErrUnavailable
	}
	if has && entry.ok {
		if src, err := sources.Of(music.Ref{Source: entry.source}); err == nil && src.Can("stream") {
			quality := a.fallbackQualityFor(src)
			st, err := src.Stream(music.WithTracks(ctx, entry.track), entry.track.ID, quality)
			if err == nil && st != nil && st.URL != "" {
				if prefetch {
					a.storeFallbackMatch(ref, entry.source, entry.track, st, quality)
				}
				return st, entry.source, entry.track.ID, nil
			}
			// Cached track is no longer playable; drop and search again.
			f.mu.Lock()
			delete(f.entries, ref)
			f.mu.Unlock()
		}
	}

	srcs := fallbackSources(t.Source)
	if len(srcs) == 0 {
		return nil, "", "", music.ErrUnavailable
	}

	allAnswered := true
	var lastErr error
	var lastSrc string
	for _, src := range srcs {
		if ctx.Err() != nil {
			return nil, "", "", ctx.Err()
		}
		srcID := src.Info().ID
		cands, err := matchFallbackCandidates(ctx, src, q)
		if err != nil {
			allAnswered = false
			continue
		}
		if len(cands) == 0 {
			continue
		}
		quality := a.fallbackQualityFor(src)
		for _, cand := range cands {
			st, err := src.Stream(music.WithTracks(ctx, cand), cand.ID, quality)
			if err == nil && st != nil && st.URL != "" {
				var held *music.Stream
				if prefetch {
					held = st
				}
				a.storeFallbackMatch(ref, srcID, cand, held, quality)
				return st, srcID, cand.ID, nil
			}
			if err != nil {
				if music.Reason(err) != "" || lastErr == nil {
					lastErr, lastSrc = err, srcID
				}
			}
		}
	}

	if allAnswered && lastErr == nil {
		f.mu.Lock()
		if len(f.entries) >= fallbackCacheCap {
			f.entries = nil
		}
		if f.entries == nil {
			f.entries = map[music.Ref]fallbackEntry{}
		}
		f.entries[ref] = fallbackEntry{ok: false, at: time.Now()}
		f.mu.Unlock()
	}
	if lastErr != nil {
		return nil, lastSrc, "", lastErr
	}
	return nil, "", "", music.ErrUnavailable
}

func (a *app) storeFallbackMatch(ref music.Ref, srcID string, tr music.Track, st *music.Stream, quality string) {
	f := a.fallback
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.entries) >= fallbackCacheCap {
		f.entries = nil
	}
	if f.entries == nil {
		f.entries = map[music.Ref]fallbackEntry{}
	}
	e := fallbackEntry{
		source:  srcID,
		track:   tr,
		ok:      true,
		at:      time.Now(),
		quality: quality,
	}
	if st != nil {
		e.stream = st
		e.streamAt = e.at
	}
	f.entries[ref] = e
}

func greySongReason(song music.Track) string {
	if song.TakenDown {
		return "这首歌暂无版权"
	}
	if song.Source != music.NetEase && !song.HasBadge(music.BadgeVIP) {
		return "这首歌暂时无法播放"
	}
	return "这首歌需要 VIP 才能播放"
}

// playViaFallback resolves a cross-source stream for a grey song on click; if
// playable, it notifies the listener and passes the track to play, otherwise
// leaves current playback untouched and explains why.
func (a *app) playViaFallback(req playRequest, song music.Track, play func(music.Track), nativeReason string) {
	a.syncFallbackConfig()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		st, fbSrc, _, err := a.resolveFallbackStream(ctx, song, true)
		a.post(func() {
			if !a.acceptPlay(req) {
				return
			}
			if err == nil && st != nil {
				a.say("fallback", "已通过 "+sourceName(fbSrc)+" 替代播放")
				play(song)
				return
			}
			if fbSrc != "" {
				if reason := music.Reason(err); reason != "" {
					a.say("unplayable", nativeReason+"；"+sourceName(fbSrc)+"："+reason)
					return
				}
			}
			a.say("unplayable", nativeReason)
		})
	}()
}
