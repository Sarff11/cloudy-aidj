package player

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	gomp3 "github.com/hajimehoshi/go-mp3"

	"github.com/nya-owo/cloudy/internal/audio"
	"github.com/nya-owo/cloudy/internal/music"
)

const (
	maxDJAudioBytes   = 12 << 20
	maxDJDecodedBytes = 40 << 20 // ~200s stereo 48kHz int16 upper bound
	minDJAudioMS      = 300
	maxDJAudioMS      = 180_000
	maxDJAudioRedirs  = 4
	djAudioReqTimeout = 18 * time.Second
	djIntroWaitMax    = 3 * time.Second
	djIntroCacheMax   = 8
	djAudioUserAgent  = "NeteaseMusic/9.3.50(Android 14)"

	// Intro voiceover envelope parameters, matching NetEase's fadeInOut feel:
	// the song's opening enters naturally at full level for a short breath,
	// smoothly ducks down to the bed level before Douhua speaks, and swells
	// back to full level when commentary ends.
	djIntroOpenSec    = 0.12
	djIntroLeadSec    = 0.35
	djIntroRestoreSec = 1.20
	djIntroCancelSec  = 0.25
	djVoiceFadeInSec  = 0.025
	djVoiceFadeOutSec = 0.040
	djDuckGain        = 0.24
	minDJDuckGain     = 0.08
	maxDJDuckGain     = 0.70
)

// djHTTPTransport is swapped by tests to keep DJ audio downloads off the network.
var djHTTPTransport http.RoundTripper

// djIntroCache keeps a few recently prefetched Douhua MP3 byte slices in memory
// (never on disk) so skipping tracks starts intro voiceover with zero wait.
type djIntroEntry struct {
	done chan struct{}
	data []byte
	err  error
}

type djIntroCacheItem struct {
	url string
	ent *djIntroEntry
}

type djIntroCache struct {
	mu      sync.Mutex
	gen     uint64
	entries map[string]*djIntroEntry
	order   []djIntroCacheItem
}

func (c *djIntroCache) clear() {
	c.mu.Lock()
	c.gen++
	c.entries = nil
	c.order = nil
	c.mu.Unlock()
}

func (c *djIntroCache) getOrFetch(ctx context.Context, audioURL, voice string) ([]byte, error) {
	if voice != music.DouhuaTimbreKey || !music.ValidDJAudioURL(audioURL) {
		return nil, music.ErrUnavailable
	}
	c.mu.Lock()
	if c.entries == nil {
		c.entries = map[string]*djIntroEntry{}
	}
	if ent, ok := c.entries[audioURL]; ok {
		c.mu.Unlock()
		select {
		case <-ent.done:
			return ent.data, ent.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	gen := c.gen
	ent := &djIntroEntry{done: make(chan struct{})}
	c.entries[audioURL] = ent
	c.order = append(c.order, djIntroCacheItem{url: audioURL, ent: ent})
	for len(c.order) > djIntroCacheMax {
		evict := c.order[0]
		c.order[0] = djIntroCacheItem{}
		c.order = c.order[1:]
		if c.entries[evict.url] == evict.ent && evict.ent != ent {
			delete(c.entries, evict.url)
		}
	}
	if cap(c.order) > djIntroCacheMax*2 {
		c.order = append([]djIntroCacheItem(nil), c.order...)
	}
	c.mu.Unlock()

	// Use an independent bounded context for the shared in-flight download so a
	// cancelled prefetch or caller timeout never poisons another waiter.
	go func() {
		dlCtx, cancel := context.WithTimeout(context.Background(), djAudioReqTimeout)
		data, err := downloadDJAudioBytes(dlCtx, audioURL, voice)
		cancel()
		ent.data, ent.err = data, err
		close(ent.done)
		if err != nil {
			// Don't cache transient failures.
			c.mu.Lock()
			if c.gen == gen && c.entries[audioURL] == ent {
				delete(c.entries, audioURL)
			}
			c.mu.Unlock()
		}
	}()

	select {
	case <-ent.done:
		return ent.data, ent.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *djIntroCache) prefetch(intro *music.DJIntro) {
	if intro == nil || intro.Voice != music.DouhuaTimbreKey {
		return
	}
	clips := intro.IntroClips()
	if len(clips) == 0 {
		return
	}
	c.mu.Lock()
	gen := c.gen
	c.mu.Unlock()
	go func() {
		for _, clip := range clips {
			c.mu.Lock()
			stale := c.gen != gen
			c.mu.Unlock()
			if stale {
				return
			}
			if !music.ValidDJAudioURL(clip.AudioURL) {
				continue
			}
			ctx, cancel := context.WithTimeout(context.Background(), djAudioReqTimeout)
			_, _ = c.getOrFetch(ctx, clip.AudioURL, intro.Voice)
			cancel()
		}
	}()
}

// ClearDJCache drops all in-memory Douhua intro MP3 bytes, strips ephemeral
// Track.DJIntro metadata from the live queue/current track, and invalidates
// any in-flight prefetches or preloads (e.g. on sign-out or account change).
func (p *Player) ClearDJCache() {
	p.djGen++
	p.djCache.clear()
	for i := range p.queue {
		p.queue[i].DJIntro = nil
	}
	if p.track != nil {
		p.track.DJIntro = nil
	}
	if p.pre != nil {
		p.pre.discard()
		p.pre = nil
	}
}

// WarmDJIntro pre-downloads the MP3 segments of intro into the in-memory cache
// so the upcoming song starts Douhua commentary without waiting on HTTP.
func (p *Player) WarmDJIntro(intro *music.DJIntro) {
	p.djCache.prefetch(intro)
}

func (p *Player) wantDJCompanion(t music.Track) bool {
	return p.DJCompanion != nil && p.DJCompanion() &&
		!t.Ref().IsZero() && !t.IsEpisode() && t.LocalPath == ""
}

// wantIntroFor reports whether track t should play a companion intro overlay,
// honoring any quiet-song gap configured by DJIntroGap.
func (p *Player) wantIntroFor(t music.Track) bool {
	if p.DJCompanion != nil && !p.DJCompanion() {
		return false
	}
	if p.djSkipLeft > 0 {
		return false
	}
	return t.HasDJIntro() || p.wantDJCompanion(t)
}

func (p *Player) djDuckGain() float64 {
	if p.DJDuckGain == nil {
		return djDuckGain
	}
	return clampDJDuckGain(p.DJDuckGain())
}

func (p *Player) djIntroGap() int {
	if p.DJIntroGap == nil {
		return 0
	}
	return max(p.DJIntroGap(), 0)
}

// ResetDJSkip clears any remaining quiet-song countdown so a frequency change
// or toggle takes effect on the very next track.
func (p *Player) ResetDJSkip() {
	p.djSkipLeft = 0
}

func clampDJDuckGain(g float64) float64 {
	if math.IsNaN(g) || math.IsInf(g, 0) || g <= 0 {
		return djDuckGain
	}
	return min(max(g, minDJDuckGain), maxDJDuckGain)
}

// PrefetchDJIntros warms commentary metadata and MP3 bytes for the next few
// upcoming tracks in the queue.
func (p *Player) PrefetchDJIntros() {
	p.prefetchDJIntros()
}

// prefetchDJIntros warms the next few queued Douhua intro clips in memory so
// manual Next skips and natural track transitions start commentary at once.
func (p *Player) prefetchDJIntros() {
	if len(p.order) == 0 {
		return
	}
	if p.DJCompanion != nil && !p.DJCompanion() {
		return
	}
	companion := p.DJCompanion != nil && p.DJCompanion()
	start := max(p.at+1+p.djSkipLeft, 0)
	warmed := 0
	var needTracks []music.Track
	for i := start; i < len(p.order) && (warmed < 2 || len(needTracks) < 3); i++ {
		t := p.queue[p.order[i]]
		if t.HasDJIntro() {
			if warmed < 2 {
				p.djCache.prefetch(t.DJIntro)
				warmed++
			}
			continue
		}
		if companion && p.DJPrefetch != nil && len(needTracks) < 3 && p.wantDJCompanion(t) {
			needTracks = append(needTracks, t)
		}
	}
	if len(needTracks) > 0 && p.DJPrefetch != nil {
		p.DJPrefetch(needTracks)
	}
}

func djHTTPClient() *http.Client {
	return &http.Client{
		Timeout:   djAudioReqTimeout,
		Transport: djHTTPTransport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > maxDJAudioRedirs || !music.ValidDJAudioURL(req.URL.String()) {
				return music.ErrUnavailable
			}
			return nil
		},
	}
}

func downloadDJAudioBytes(ctx context.Context, audioURL, voice string) ([]byte, error) {
	if voice != music.DouhuaTimbreKey || !music.ValidDJAudioURL(audioURL) {
		return nil, music.ErrUnavailable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, audioURL, nil)
	if err != nil {
		return nil, music.ErrUnavailable
	}
	req.Header.Set("User-Agent", djAudioUserAgent)
	resp, err := djHTTPClient().Do(req)
	if err != nil {
		if errors.Is(err, music.ErrUnavailable) {
			return nil, music.ErrUnavailable
		}
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		switch resp.StatusCode {
		case http.StatusForbidden, http.StatusNotFound, http.StatusGone:
			return nil, music.ErrUnavailable
		default:
			return nil, &streamHTTPError{code: resp.StatusCode, status: resp.Status}
		}
	}
	if resp.ContentLength > maxDJAudioBytes {
		return nil, music.ErrUnavailable
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxDJAudioBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data) > maxDJAudioBytes {
		return nil, music.ErrUnavailable
	}
	return data, nil
}

// djVoicePCM holds a decoded stereo float32 Douhua intro commentary clip in memory.
type djVoicePCM struct {
	samples []float32
	rate    int
	gainDB  float64
}

// fetchDJIntro downloads (or reuses from cache) and decodes a Douhua fadeInOut
// intro clip into stereo float32 PCM so it can be mixed over the song's opening.
func fetchDJIntro(ctx context.Context, intro *music.DJIntro) (*djVoicePCM, error) {
	return fetchDJIntroCached(ctx, nil, intro)
}

func fetchDJIntroCached(ctx context.Context, cache *djIntroCache, intro *music.DJIntro) (*djVoicePCM, error) {
	if intro == nil || intro.Voice != music.DouhuaTimbreKey {
		return nil, music.ErrUnavailable
	}
	clips := intro.IntroClips()
	if len(clips) == 0 {
		return nil, music.ErrUnavailable
	}
	baseGainDB := clips[0].GainDB
	if baseGainDB == 0 {
		baseGainDB = intro.GainDB
	}
	baseLoud := loudGain(loudness{Gain: baseGainDB})
	if baseLoud <= 0 {
		baseLoud = 1
	}

	var combined []float32
	baseRate := 0
	totalDecodedBytes := 0
	for idx, clip := range clips {
		var data []byte
		var err error
		if cache != nil {
			data, err = cache.getOrFetch(ctx, clip.AudioURL, intro.Voice)
		} else {
			data, err = downloadDJAudioBytes(ctx, clip.AudioURL, intro.Voice)
		}
		if err != nil {
			if idx == 0 {
				return nil, err
			}
			break
		}
		dec, err := gomp3.NewDecoder(bytes.NewReader(data))
		if err != nil {
			if idx == 0 {
				return nil, music.ErrUnavailable
			}
			break
		}
		rate := dec.SampleRate()
		if rate < 8000 || rate > 48000 {
			if idx == 0 {
				return nil, music.ErrUnavailable
			}
			break
		}
		remain := maxDJDecodedBytes - totalDecodedBytes
		if remain < 4 {
			break
		}
		raw, err := io.ReadAll(io.LimitReader(dec, int64(remain)+1))
		if err != nil || len(raw) < 4 || len(raw) > remain {
			if idx == 0 {
				return nil, music.ErrUnavailable
			}
			break
		}
		totalDecodedBytes += len(raw)
		frames := len(raw) / 4
		seg := make([]float32, frames*2)
		scale := float32(1.0)
		if idx > 0 && clip.GainDB != 0 && baseGainDB != 0 {
			if segLoud := loudGain(loudness{Gain: clip.GainDB}); segLoud > 0 {
				scale = float32(min(max(segLoud/baseLoud, 0.5), 2.0))
			}
		}
		for i := 0; i < frames*2; i++ {
			s := int16(binary.LittleEndian.Uint16(raw[i*2:]))
			seg[i] = (float32(s) / 32768.0) * scale
		}
		if baseRate == 0 {
			baseRate = rate
		} else if rate != baseRate {
			seg = resampleStereo(seg, rate, baseRate)
		}
		if idx > 0 {
			// Insert a short 120ms breath between sequential voice segments.
			gap := int(math.Round(0.12*float64(baseRate))) * 2
			combined = append(combined, make([]float32, gap)...)
		}
		combined = append(combined, seg...)
	}
	if baseRate == 0 || len(combined) < 2 {
		return nil, music.ErrUnavailable
	}
	durMS := int64(len(combined)/2) * 1000 / int64(baseRate)
	if durMS < minDJAudioMS || durMS > maxDJAudioMS {
		return nil, music.ErrUnavailable
	}
	return &djVoicePCM{
		samples: combined,
		rate:    baseRate,
		gainDB:  baseGainDB,
	}, nil
}

// openWithDJIntro opens track t and, when wantIntro is true, downloads and
// decodes the Douhua voiceover in parallel (wantIntro is decided on the main
// thread so this worker never races on UI/companion state). A failed or slow
// voiceover download never fails or stalls song playback beyond djIntroWaitMax.
func (p *Player) openWithDJIntro(ctx context.Context, t music.Track, level string, wantIntro bool) (*Stream, stream, *djVoicePCM, error) {
	if !wantIntro {
		info, s, err := p.openContext(ctx, t, level)
		return info, s, nil, err
	}
	introCtx, introCancel := context.WithCancel(ctx)
	introCh := make(chan *djVoicePCM, 1)
	go func() {
		intro := t.DJIntro
		if intro == nil && p.DJIntroFor != nil {
			intro = p.DJIntroFor(introCtx, t)
		}
		if intro == nil {
			introCh <- nil
			return
		}
		pcm, err := fetchDJIntroCached(introCtx, &p.djCache, intro)
		if err != nil {
			introCh <- nil
			return
		}
		introCh <- pcm
	}()

	info, s, err := p.openContext(ctx, t, level)
	if err != nil {
		introCancel()
		return nil, nil, nil, err
	}
	var introPCM *djVoicePCM
	timer := time.NewTimer(djIntroWaitMax)
	defer timer.Stop()
	select {
	case introPCM = <-introCh:
		introCancel()
	case <-timer.C:
		introCancel()
	case <-ctx.Done():
		introCancel()
	}
	return info, s, introPCM, nil
}

// djOverlay wraps a song's deck to mix a Douhua intro voiceover directly over
// the song's opening while smoothly ducking the music bed and restoring it to
// full level when commentary ends (or when the listener seeks away).
type djOverlay struct {
	audio.Decoder
	rate            int
	voiceGain       float32
	duckGain        float64
	openFrames      int64
	leadFrames      int64
	voiceFrames     int64
	restoreFrames   int64
	fadeInVoice     int64
	fadeOutVoice    int64
	cancelRamp      int64
	cancelVoiceRamp int64
	onVoiceDone     func()

	speaking atomic.Bool

	mu               sync.Mutex
	voice            []float32
	pos              int64
	cancelFrame      int64
	cancelVoiceStart int64
	cancelStartGain  float64
	done             bool
	notified         bool
}

func newDJOverlay(base audio.Decoder, intro *djVoicePCM, songGain float64, normalized bool, onVoiceDone func()) *djOverlay {
	return newDJOverlayWithDuck(base, intro, songGain, normalized, djDuckGain, onVoiceDone)
}

func newDJOverlayWithDuck(base audio.Decoder, intro *djVoicePCM, songGain float64, normalized bool, duckGain float64, onVoiceDone func()) *djOverlay {
	targetRate := base.SampleRate()
	if targetRate <= 0 {
		targetRate = intro.rate
	}
	voice := resampleStereo(intro.samples, intro.rate, targetRate)
	voiceFrames := int64(len(voice) / 2)

	gainDB := intro.gainDB
	if gainDB == 0 {
		gainDB = -4.0
	}
	voiceTarget := loudGain(loudness{Gain: gainDB})
	var vg float64
	if normalized && songGain > 0 {
		vg = min(max(voiceTarget/songGain, 0.65), 1.60)
	} else {
		vg = min(max(voiceTarget*0.95, 0.70), 1.15)
	}

	r := float64(targetRate)
	leadFrames := max(int64(math.Round(djIntroLeadSec*r)), 1)
	openFrames := min(int64(math.Round(djIntroOpenSec*r)), leadFrames-1)
	cancelRamp := max(int64(math.Round(djIntroCancelSec*r)), 1)
	ov := &djOverlay{
		Decoder:          base,
		rate:             targetRate,
		voice:            voice,
		voiceGain:        float32(vg),
		duckGain:         clampDJDuckGain(duckGain),
		openFrames:       max(openFrames, 0),
		leadFrames:       leadFrames,
		voiceFrames:      voiceFrames,
		restoreFrames:    max(int64(math.Round(djIntroRestoreSec*r)), 1),
		fadeInVoice:      int64(math.Round(djVoiceFadeInSec * r)),
		fadeOutVoice:     int64(math.Round(djVoiceFadeOutSec * r)),
		cancelRamp:       cancelRamp,
		cancelVoiceRamp:  min(max(int64(math.Round(djVoiceFadeOutSec*r)), 1), cancelRamp),
		cancelFrame:      -1,
		cancelVoiceStart: -1,
		onVoiceDone:      onVoiceDone,
	}
	ov.speaking.Store(voiceFrames > 0)
	return ov
}

func (o *djOverlay) musicGainAtLocked(f int64) float64 {
	if o.done {
		return 1.0
	}
	if o.cancelFrame >= 0 {
		dt := max(f-o.cancelFrame, 0)
		u := min(float64(dt)/float64(o.cancelRamp), 1.0)
		return o.cancelStartGain + (1.0-o.cancelStartGain)*(0.5-0.5*math.Cos(math.Pi*u))
	}
	voiceEnd := o.leadFrames + o.voiceFrames
	totalEnd := voiceEnd + o.restoreFrames
	switch {
	case f < o.openFrames:
		return 1.0
	case f < o.leadFrames:
		span := max(o.leadFrames-o.openFrames, 1)
		u := float64(f-o.openFrames) / float64(span)
		return 1.0 - (1.0-o.duckGain)*(0.5-0.5*math.Cos(math.Pi*u))
	case f < voiceEnd:
		return o.duckGain
	case f < totalEnd:
		u := float64(f-voiceEnd) / float64(o.restoreFrames)
		return o.duckGain + (1.0-o.duckGain)*(0.5-0.5*math.Cos(math.Pi*u))
	default:
		return 1.0
	}
}

func (o *djOverlay) active() bool {
	return o != nil && o.speaking.Load()
}

func (o *djOverlay) voiceEnvAtLocked(vIdx int64) float32 {
	vEnv := float32(1.0)
	if o.fadeInVoice > 0 && vIdx < o.fadeInVoice {
		vEnv = float32(vIdx) / float32(o.fadeInVoice)
	}
	if rem := o.voiceFrames - vIdx; o.fadeOutVoice > 0 && rem < o.fadeOutVoice {
		if e := float32(rem) / float32(o.fadeOutVoice); e < vEnv {
			vEnv = e
		}
	}
	return vEnv
}

func (o *djOverlay) Read(dst []float32) (int, error) {
	n, err := o.Decoder.Read(dst)
	frames := n / 2

	o.mu.Lock()
	if o.done {
		o.pos += int64(frames)
		o.mu.Unlock()
		return n, err
	}
	voiceEnd := o.leadFrames + o.voiceFrames
	totalEnd := voiceEnd + o.restoreFrames
	shouldNotify := false

	for i := 0; i < frames; i++ {
		f := o.pos + int64(i)
		if o.cancelFrame >= 0 {
			dt := f - o.cancelFrame
			if dt < 0 {
				dt = 0
			}
			if dt >= o.cancelRamp {
				o.done = true
				o.voice = nil
				o.cancelVoiceStart = -1
				break
			}
			u := float64(dt) / float64(o.cancelRamp)
			g := float32(o.cancelStartGain + (1.0-o.cancelStartGain)*(0.5-0.5*math.Cos(math.Pi*u)))
			mL := dst[2*i] * g
			mR := dst[2*i+1] * g
			if o.voice != nil && o.cancelVoiceStart >= 0 && dt < o.cancelVoiceRamp {
				vIdx := o.cancelVoiceStart + dt
				if vIdx >= 0 && vIdx < o.voiceFrames {
					vEnv := o.voiceEnvAtLocked(vIdx)
					fade := float32(0.5 + 0.5*math.Cos(math.Pi*float64(dt)/float64(o.cancelVoiceRamp)))
					vg := o.voiceGain * vEnv * fade
					mL = softLimit(mL + o.voice[2*vIdx]*vg)
					mR = softLimit(mR + o.voice[2*vIdx+1]*vg)
				} else {
					o.voice = nil
					o.cancelVoiceStart = -1
				}
			} else if o.voice != nil {
				o.voice = nil
				o.cancelVoiceStart = -1
			}
			dst[2*i] = mL
			dst[2*i+1] = mR
			continue
		}
		switch {
		case f < o.leadFrames:
			g := float32(o.musicGainAtLocked(f))
			dst[2*i] *= g
			dst[2*i+1] *= g
		case f < voiceEnd && o.voice != nil:
			vIdx := f - o.leadFrames
			vEnv := o.voiceEnvAtLocked(vIdx)
			vg := o.voiceGain * vEnv
			duck := float32(o.duckGain)
			mL := dst[2*i] * duck
			mR := dst[2*i+1] * duck
			vL := o.voice[2*vIdx] * vg
			vR := o.voice[2*vIdx+1] * vg
			dst[2*i] = softLimit(mL + vL)
			dst[2*i+1] = softLimit(mR + vR)
		case f < totalEnd:
			if !o.notified {
				o.notified = true
				o.speaking.Store(false)
				shouldNotify = true
			}
			u := float64(f-voiceEnd) / float64(o.restoreFrames)
			g := float32(o.duckGain + (1.0-o.duckGain)*(0.5-0.5*math.Cos(math.Pi*u)))
			dst[2*i] *= g
			dst[2*i+1] *= g
		default:
			o.done = true
			o.voice = nil
			if !o.notified {
				o.notified = true
				o.speaking.Store(false)
				shouldNotify = true
			}
		}
		if o.done {
			break
		}
	}
	o.pos += int64(frames)
	if errors.Is(err, io.EOF) && !o.done {
		o.done = true
		o.voice = nil
		if !o.notified {
			o.notified = true
			o.speaking.Store(false)
			shouldNotify = true
		}
	}
	cb := o.onVoiceDone
	o.mu.Unlock()

	if shouldNotify && cb != nil {
		cb()
	}
	return n, err
}

func (o *djOverlay) SetPosition(frame int64) error {
	if err := o.Decoder.SetPosition(frame); err != nil {
		return err
	}
	var cb func()
	o.mu.Lock()
	if !o.done {
		if o.cancelFrame >= 0 {
			o.cancelStartGain = o.musicGainAtLocked(o.pos)
			o.cancelFrame = frame
			o.voice = nil
			o.cancelVoiceStart = -1
		} else {
			diff := frame - o.pos
			if diff < 0 {
				diff = -diff
			}
			voiceEnd := o.leadFrames + o.voiceFrames
			if diff > int64(o.rate/20) || frame >= voiceEnd {
				o.cancelStartGain = o.musicGainAtLocked(o.pos)
				o.cancelFrame = frame
				o.voice = nil
				o.cancelVoiceStart = -1
				if !o.notified {
					o.notified = true
					o.speaking.Store(false)
					cb = o.onVoiceDone
				}
			}
		}
	}
	o.pos = frame
	o.mu.Unlock()

	if cb != nil {
		cb()
	}
	return nil
}

func (o *djOverlay) cancel() bool {
	if o == nil {
		return false
	}
	var cb func()
	wasSpeaking := false
	o.mu.Lock()
	if !o.done && o.cancelFrame < 0 {
		o.cancelStartGain = o.musicGainAtLocked(o.pos)
		o.cancelFrame = o.pos
		if o.voice != nil && o.pos >= o.leadFrames && o.pos < o.leadFrames+o.voiceFrames {
			o.cancelVoiceStart = o.pos - o.leadFrames
		} else {
			o.cancelVoiceStart = -1
			o.voice = nil
		}
		if !o.notified {
			o.notified = true
			wasSpeaking = o.speaking.Swap(false)
			cb = o.onVoiceDone
		}
	}
	o.mu.Unlock()
	if cb != nil {
		cb()
	}
	return wasSpeaking
}

func (o *djOverlay) Close() error {
	o.mu.Lock()
	o.done = true
	o.voice = nil
	o.cancelVoiceStart = -1
	o.speaking.Store(false)
	o.mu.Unlock()
	if c, ok := o.Decoder.(interface{ Close() error }); ok {
		return c.Close()
	}
	return nil
}

// softLimit passes samples cleanly below 0.92 and softly saturates mixed peaks
// above that threshold so voice + music never hard-clip.
func softLimit(x float32) float32 {
	const knee = 0.92
	if x > knee {
		return float32(knee + (1.0-knee)*math.Tanh(float64(x-knee)/(1.0-knee)))
	}
	if x < -knee {
		return float32(-knee - (1.0-knee)*math.Tanh(float64(-x-knee)/(1.0-knee)))
	}
	return x
}

// resampleStereo converts interleaved stereo float32 PCM from srcRate to
// dstRate using 4-point Catmull-Rom cubic interpolation.
func resampleStereo(in []float32, srcRate, dstRate int) []float32 {
	srcFrames := len(in) / 2
	if srcFrames == 0 || srcRate <= 0 || dstRate <= 0 || srcRate == dstRate {
		return in
	}
	dstFrames := max(int(math.Round(float64(srcFrames)*float64(dstRate)/float64(srcRate))), 1)
	out := make([]float32, dstFrames*2)
	ratio := float64(srcRate) / float64(dstRate)
	last := srcFrames - 1
	for i := 0; i < dstFrames; i++ {
		pos := float64(i) * ratio
		idx := int(pos)
		t := pos - float64(idx)
		i0 := max(idx-1, 0)
		i1 := min(idx, last)
		i2 := min(idx+1, last)
		i3 := min(idx+2, last)
		out[2*i] = catmullRom(in[2*i0], in[2*i1], in[2*i2], in[2*i3], t)
		out[2*i+1] = catmullRom(in[2*i0+1], in[2*i1+1], in[2*i2+1], in[2*i3+1], t)
	}
	return out
}

func catmullRom(y0, y1, y2, y3 float32, t float64) float32 {
	a0 := -0.5*float64(y0) + 1.5*float64(y1) - 1.5*float64(y2) + 0.5*float64(y3)
	a1 := float64(y0) - 2.5*float64(y1) + 2.0*float64(y2) - 0.5*float64(y3)
	a2 := -0.5*float64(y0) + 0.5*float64(y2)
	a3 := float64(y1)
	return float32(((a0*t+a1)*t+a2)*t + a3)
}

// DJOverlayActive reports whether a Douhua intro voiceover is currently
// speaking over the playing song's intro.
func (p *Player) DJOverlayActive() bool {
	return p.djOverlay != nil && p.djOverlay.active()
}

// CancelDJOverlay smoothly fades out any active Douhua intro voiceover and
// restores the song to full volume without interrupting playback.
func (p *Player) CancelDJOverlay() {
	if p.djOverlay != nil && p.djOverlay.cancel() && p.Changed != nil {
		p.Changed()
	}
}

// DropPreload discards any preloaded next track and disarms any pending
// crossfade/automix transition so a toggle of Douhua companion takes effect
// cleanly on the very next song transition without leaving an orphaned fade.
func (p *Player) DropPreload() {
	p.djGen++
	if p.pre != nil {
		p.pre.discard()
		p.pre = nil
	}
	if p.isArmed() {
		p.disarm()
	}
	if p.endFade == p.gen {
		p.endFade = 0
		p.fadeInNext = 0
		p.crossNext = nil
	}
}
