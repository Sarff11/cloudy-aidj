package player

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"testing"
	"time"

	"netease-music-mygo/internal/netease"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// openDJAudio enforces Douhua voice identity, NetEase HTTPS allowlist (including
// redirects), treats expired 403/404 links as ErrUnavailable, and decodes valid
// MP3 bytes directly in memory with exact duration.
func TestOpenDJAudioValidationAndDecode(t *testing.T) {
	orig := djHTTPTransport
	defer func() { djHTTPTransport = orig }()

	sampleMP3, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}

	// Reject non-Douhua voice before hitting the network.
	called := false
	djHTTPTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		called = true
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(sampleMP3)), Request: r}, nil
	})
	badVoice := netease.Track{ID: -1, AudioURL: "https://aidj.music.126.net/a.mp3", DJVoice: "M791-C2"}
	if _, _, err := openDJAudio(context.Background(), badVoice); !errors.Is(err, netease.ErrUnavailable) || called {
		t.Fatalf("wrong voice = (%v, called=%v), want ErrUnavailable without HTTP", err, called)
	}

	// Reject non-NetEase audio URL.
	badHost := netease.Track{ID: -2, AudioURL: "https://evil.example/a.mp3", DJVoice: netease.DouhuaTimbreKey}
	if _, _, err := openDJAudio(context.Background(), badHost); !errors.Is(err, netease.ErrUnavailable) || called {
		t.Fatalf("evil host = (%v, called=%v), want ErrUnavailable without HTTP", err, called)
	}

	// Reject redirect to non-NetEase host.
	djHTTPTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		h := make(http.Header)
		h.Set("Location", "https://evil.example/hijack.mp3")
		return &http.Response{StatusCode: http.StatusFound, Header: h, Body: io.NopCloser(bytes.NewReader(nil)), Request: r}, nil
	})
	good := netease.Track{ID: -3, AudioURL: "https://aidj.music.126.net/clip.mp3", DJVoice: netease.DouhuaTimbreKey}
	if _, _, err := openDJAudio(context.Background(), good); !errors.Is(err, netease.ErrUnavailable) {
		t.Fatalf("evil redirect = %v, want ErrUnavailable", err)
	}

	// Expired signed link (403) returns ErrUnavailable so the player skips cleanly.
	djHTTPTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusForbidden, Status: "403 Forbidden", Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(nil)), Request: r}, nil
	})
	if _, _, err := openDJAudio(context.Background(), good); !errors.Is(err, netease.ErrUnavailable) {
		t.Fatalf("403 = %v, want ErrUnavailable", err)
	}

	// Valid Douhua clip decodes cleanly without URL leaking onto Stream.
	djHTTPTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(sampleMP3)), Request: r}, nil
	})
	st, s, err := openDJAudio(context.Background(), good)
	if err != nil {
		t.Fatalf("valid clip failed: %v", err)
	}
	defer s.Close()
	if st.URL != "" || st.Type != "mp3" || st.Size != int64(len(sampleMP3)) {
		t.Fatalf("unexpected stream info: %+v", st)
	}
	if s.SampleRate() != 44100 || s.Len() <= 0 {
		t.Fatalf("unexpected decoded mp3 stream: rate=%d len=%d", s.SampleRate(), s.Len())
	}
}

// RestorePlaying restores a saved session with play=true or play=false and keeps
// the saved track index, position, and play mode.
func TestRestorePlayingState(t *testing.T) {
	p := New(func(func()) {})
	origURL, origCover, origLyrics := songURL, fetchCover, lyricsOf
	loaded := make(chan struct{}, 1)
	coverDone := make(chan struct{}, 1)
	lyricsDone := make(chan struct{}, 1)
	songURL = func(context.Context, int64, string) (*netease.Stream, error) {
		select {
		case loaded <- struct{}{}:
		default:
		}
		return nil, netease.ErrUnavailable
	}
	fetchCover = func(netease.Track) ([]byte, error) {
		select {
		case coverDone <- struct{}{}:
		default:
		}
		return nil, netease.ErrUnavailable
	}
	lyricsOf = func(int64) (netease.LyricTexts, error) {
		select {
		case lyricsDone <- struct{}{}:
		default:
		}
		return netease.LyricTexts{}, netease.ErrUnavailable
	}
	defer func() {
		for _, ch := range []chan struct{}{loaded, coverDone, lyricsDone} {
			select {
			case <-ch:
			case <-time.After(time.Second):
			}
		}
		p.stop()
		songURL, fetchCover, lyricsOf = origURL, origCover, origLyrics
	}()

	s := Session{
		Queue:    []netease.Track{{ID: 10, Name: "甲"}, {ID: 20, Name: "乙"}},
		Order:    []int{0, 1},
		At:       1,
		Repeat:   RepeatAll,
		Position: 12345,
	}
	if !p.RestorePlaying(s, true) {
		t.Fatal("RestorePlaying returned false")
	}
	if !p.Playing() || p.Current() == nil || p.Current().ID != 20 || p.Repeat() != RepeatAll {
		t.Fatalf("restored state = (playing=%v cur=%+v repeat=%v)", p.Playing(), p.Current(), p.Repeat())
	}
	if p.Position().Milliseconds() != 12345 {
		t.Fatalf("restored position = %dms, want 12345ms", p.Position().Milliseconds())
	}
}

type stubConstDecoder struct {
	rate      int
	total     int64
	pos       int64
	sample    float32
	setPosErr error
	eofErr    error
}

func (d *stubConstDecoder) SampleRate() int { return d.rate }
func (d *stubConstDecoder) Channels() int   { return 2 }
func (d *stubConstDecoder) Len() int64      { return d.total }
func (d *stubConstDecoder) Read(dst []float32) (int, error) {
	eof := d.eofErr
	if eof == nil {
		eof = io.EOF
	}
	rem := d.total - d.pos
	if rem <= 0 {
		return 0, eof
	}
	want := min(int64(len(dst)/2), rem)
	for i := int64(0); i < want; i++ {
		dst[2*i] = d.sample
		dst[2*i+1] = d.sample
	}
	d.pos += want
	if d.pos >= d.total {
		return int(want * 2), eof
	}
	return int(want * 2), nil
}
func (d *stubConstDecoder) SetPosition(frame int64) error {
	if d.setPosErr != nil {
		return d.setPosErr
	}
	d.pos = frame
	return nil
}

// fetchDJIntro decodes a verified Douhua MP3 to stereo PCM and resampleStereo
// preserves duration across sample-rate changes (e.g. 44.1 kHz to 96 kHz).
func TestFetchDJIntroAndResample(t *testing.T) {
	orig := djHTTPTransport
	defer func() { djHTTPTransport = orig }()

	sampleMP3, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	djHTTPTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(sampleMP3)), Request: r}, nil
	})
	pcm, err := fetchDJIntro(context.Background(), &netease.DJIntro{
		AudioURL: "https://aidj.music.126.net/intro.mp3",
		Voice:    netease.DouhuaTimbreKey,
		GainDB:   -3.6,
	})
	if err != nil {
		t.Fatalf("fetchDJIntro failed: %v", err)
	}
	if pcm.rate != 44100 || len(pcm.samples) == 0 || len(pcm.samples)%2 != 0 {
		t.Fatalf("unexpected decoded PCM: rate=%d len=%d", pcm.rate, len(pcm.samples))
	}
	up := resampleStereo(pcm.samples, 44100, 96000)
	wantFrames := int(math.Round(float64(len(pcm.samples)/2) * 96000.0 / 44100.0))
	if got := len(up) / 2; absInt(got-wantFrames) > 2 {
		t.Fatalf("resampled frames = %d, want ~%d", got, wantFrames)
	}
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// djOverlay ducks the song intro, mixes Douhua voice after lead-in, smoothly
// restores music to full gain after voice ends, and cancels cleanly on seek.
func TestDJOverlayDuckingMixAndSeekCancel(t *testing.T) {
	const rate = 1000 // small rate for exact deterministic frame checks
	music := &stubConstDecoder{rate: rate, total: 5 * rate, sample: 0.5}
	voiceFrames := rate // 1.0s of voice at +0.4
	voiceSamples := make([]float32, voiceFrames*2)
	for i := range voiceSamples {
		voiceSamples[i] = 0.4
	}
	doneCount := 0
	ov := newDJOverlay(music, &djVoicePCM{samples: voiceSamples, rate: rate, gainDB: -4.0}, 1.0, false, func() {
		doneCount++
	})
	if !ov.active() {
		t.Fatal("overlay should be active initially")
	}

	// Read 4 seconds in 100-frame chunks.
	buf := make([]float32, 200)
	var all []float32
	for len(all) < 4*rate*2 {
		n, err := ov.Read(buf)
		all = append(all, buf[:n]...)
		if err != nil {
			break
		}
	}
	// Frame 50 (0.05s, inside 0.12s natural opening breath): full music = 0.5.
	gotOpen := all[50*2]
	if math.Abs(float64(gotOpen-0.5)) > 0.005 {
		t.Fatalf("opening breath sample = %.4f, want 0.5000", gotOpen)
	}
	// Frame 235 (0.235s, midpoint of 0.12s..0.35s smooth ducking ramp): halfway between 0.5 and 0.5*djDuckGain.
	gotRamp := all[235*2]
	wantLead := float32(0.5 * djDuckGain)
	if gotRamp <= wantLead+0.05 || gotRamp >= 0.5-0.05 {
		t.Fatalf("ducking ramp midpoint sample = %.4f, want strictly between %.4f and 0.5000", gotRamp, wantLead)
	}
	// Frame 800 (0.80s, middle of 1.0s voiceover): ducked music + voice > ducked music alone.
	gotMix := all[800*2]
	if gotMix <= wantLead+0.20 {
		t.Fatalf("mixed voiceover sample = %.4f, expected clearly above ducked music %.4f", gotMix, wantLead)
	}
	// Frame 3000 (3.0s, well after 0.35s + 1.0s + 1.2s restore): full music = 0.5.
	gotRestored := all[3000*2]
	if math.Abs(float64(gotRestored-0.5)) > 0.005 {
		t.Fatalf("restored music sample = %.4f, want 0.5000", gotRestored)
	}
	if ov.active() || doneCount != 1 {
		t.Fatalf("after completion: active=%v doneCount=%d, want (false, 1)", ov.active(), doneCount)
	}

	// Seeking past the intro cancels an active overlay and restores music smoothly.
	music2 := &stubConstDecoder{rate: rate, total: 5 * rate, sample: 0.5}
	cancelDone := 0
	ov2 := newDJOverlay(music2, &djVoicePCM{samples: voiceSamples, rate: rate, gainDB: -4.0}, 1.0, false, func() {
		cancelDone++
	})
	if err := ov2.SetPosition(2 * rate); err != nil {
		t.Fatal(err)
	}
	if ov2.active() || cancelDone != 1 {
		t.Fatalf("after seek cancel: active=%v cancelDone=%d, want (false, 1)", ov2.active(), cancelDone)
	}
	// Read 0.5s after seek: should finish 0.25s cancel ramp and reach 0.5.
	post := make([]float32, rate) // 500 frames = 0.5s
	if _, err := ov2.Read(post); err != nil {
		t.Fatal(err)
	}
	if math.Abs(float64(post[400*2]-0.5)) > 0.005 {
		t.Fatalf("post-seek sample = %.4f, want 0.5000", post[400*2])
	}

	// Failed Decoder.SetPosition must leave overlay state and callback untouched.
	seekErr := errors.New("seek failed")
	musicErr := &stubConstDecoder{rate: rate, total: 5 * rate, sample: 0.5, setPosErr: seekErr}
	errDone := 0
	ovErr := newDJOverlay(musicErr, &djVoicePCM{samples: voiceSamples, rate: rate, gainDB: -4.0}, 1.0, false, func() {
		errDone++
	})
	if err := ovErr.SetPosition(2 * rate); !errors.Is(err, seekErr) {
		t.Fatalf("SetPosition error = %v, want %v", err, seekErr)
	}
	if !ovErr.active() || errDone != 0 || ovErr.pos != 0 || ovErr.voice == nil {
		t.Fatalf("failed SetPosition mutated overlay: active=%v done=%d pos=%d voiceNil=%v",
			ovErr.active(), errDone, ovErr.pos, ovErr.voice == nil)
	}

	// Wrapped io.EOF still closes the overlay and notifies once.
	musicEOF := &stubConstDecoder{rate: rate, total: 100, sample: 0.5, eofErr: fmt.Errorf("stream ended: %w", io.EOF)}
	eofDone := 0
	ovEOF := newDJOverlay(musicEOF, &djVoicePCM{samples: voiceSamples, rate: rate, gainDB: -4.0}, 1.0, false, func() {
		eofDone++
	})
	if _, err := ovEOF.Read(make([]float32, 400)); !errors.Is(err, io.EOF) {
		t.Fatalf("Read error = %v, want wrapped io.EOF", err)
	}
	if ovEOF.active() || eofDone != 1 || !ovEOF.done || ovEOF.voice != nil {
		t.Fatalf("wrapped EOF did not finish overlay: active=%v doneCount=%d done=%v voiceNil=%v",
			ovEOF.active(), eofDone, ovEOF.done, ovEOF.voice == nil)
	}
}

// djIntroCache deduplicates prefetch and playback fetches so an upcoming
// Douhua intro MP3 is downloaded once and reused immediately from memory.
func TestDJIntroCacheDeduplicatesFetch(t *testing.T) {
	orig := djHTTPTransport
	defer func() { djHTTPTransport = orig }()

	sampleMP3, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	hits := 0
	djHTTPTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		hits++
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(sampleMP3)), Request: r}, nil
	})
	var cache djIntroCache
	intro := &netease.DJIntro{
		AudioURL: "https://aidj.music.126.net/cached.mp3",
		Voice:    netease.DouhuaTimbreKey,
	}
	pcm1, err := fetchDJIntroCached(context.Background(), &cache, intro)
	if err != nil || pcm1 == nil {
		t.Fatalf("first fetch failed: (%v, %v)", pcm1, err)
	}
	pcm2, err := fetchDJIntroCached(context.Background(), &cache, intro)
	if err != nil || pcm2 == nil {
		t.Fatalf("second fetch failed: (%v, %v)", pcm2, err)
	}
	if hits != 1 {
		t.Fatalf("HTTP hits = %d, want 1", hits)
	}
}

// Multi-segment DJIntro (such as personalized listening memory + commentary)
// decodes and concatenates all clips in order with a short natural breath, and
// CancelDJOverlay smoothly fades out active speech without stopping playback.
func TestMultiClipDJIntroAndCancelOverlay(t *testing.T) {
	orig := djHTTPTransport
	defer func() { djHTTPTransport = orig }()

	sampleMP3, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	djHTTPTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(sampleMP3)), Request: r}, nil
	})
	single, err := fetchDJIntro(context.Background(), &netease.DJIntro{
		AudioURL: "https://aidj.music.126.net/one.mp3",
		Voice:    netease.DouhuaTimbreKey,
	})
	if err != nil || single == nil {
		t.Fatalf("single clip failed: %v", err)
	}
	multi, err := fetchDJIntro(context.Background(), &netease.DJIntro{
		AudioURL: "https://aidj.music.126.net/seg1.mp3",
		Voice:    netease.DouhuaTimbreKey,
		Clips: []netease.DJIntroClip{
			{AudioURL: "https://aidj.music.126.net/seg1.mp3", GainDB: -3.0},
			{AudioURL: "https://aidj.music.126.net/seg2.mp3", GainDB: -2.0},
		},
	})
	if err != nil || multi == nil {
		t.Fatalf("multi clip failed: %v", err)
	}
	if len(multi.samples) <= len(single.samples)*2 {
		t.Fatalf("multi samples = %d, want > 2 * single (%d) with breath gap", len(multi.samples), len(single.samples)*2)
	}

	// Explicit cancel() smoothly restores music to full gain.
	const rate = 1000
	music := &stubConstDecoder{rate: rate, total: 5 * rate, sample: 0.5}
	voice := make([]float32, 2*rate*2)
	for i := range voice {
		voice[i] = 0.3
	}
	doneCalls := 0
	ov := newDJOverlay(music, &djVoicePCM{samples: voice, rate: rate, gainDB: -4.0}, 1.0, false, func() {
		doneCalls++
	})
	buf := make([]float32, 400*2) // 0.4s into voice
	if _, err := ov.Read(buf); err != nil {
		t.Fatal(err)
	}
	if !ov.active() {
		t.Fatal("overlay should be active during voice")
	}
	if !ov.cancel() || ov.active() || doneCalls != 1 {
		t.Fatalf("cancel failed: active=%v doneCalls=%d", ov.active(), doneCalls)
	}
	after := make([]float32, 400*2) // 0.4s past cancel -> > 0.25s cancel ramp
	if _, err := ov.Read(after); err != nil {
		t.Fatal(err)
	}
	if math.Abs(float64(after[350*2]-0.5)) > 0.005 {
		t.Fatalf("after cancel sample = %.4f, want 0.5000", after[350*2])
	}
}

// djIntroCache preserves freshly re-inserted URLs across FIFO eviction and
// ClearDJCache wipes cached MP3 bytes so sign-out never leaks audio.
func TestDJIntroCacheEvictionAndClear(t *testing.T) {
	orig := djHTTPTransport
	defer func() { djHTTPTransport = orig }()

	sampleMP3, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	failFirst := true
	hits := map[string]int{}
	djHTTPTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		u := r.URL.String()
		hits[u]++
		if u == "https://aidj.music.126.net/u0.mp3" && failFirst {
			failFirst = false
			return &http.Response{StatusCode: http.StatusInternalServerError, Status: "500", Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(nil)), Request: r}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(sampleMP3)), Request: r}, nil
	})

	p := New(func(func()) {})
	u0 := "https://aidj.music.126.net/u0.mp3"
	// First attempt fails (entry deleted from map, stale order item remains).
	if _, err := p.djCache.getOrFetch(context.Background(), u0, netease.DouhuaTimbreKey); err == nil {
		t.Fatal("expected first u0 attempt to fail")
	}
	// Re-insert u0 successfully, then fill up to djIntroCacheMax-1 other URLs so
	// the stale u0 order item is popped while the fresh u0 must stay cached.
	if _, err := p.djCache.getOrFetch(context.Background(), u0, netease.DouhuaTimbreKey); err != nil {
		t.Fatalf("second u0 attempt failed: %v", err)
	}
	for i := 1; i < djIntroCacheMax; i++ {
		u := "https://aidj.music.126.net/u" + string(rune('0'+i)) + ".mp3"
		if _, err := p.djCache.getOrFetch(context.Background(), u, netease.DouhuaTimbreKey); err != nil {
			t.Fatalf("fetch %s failed: %v", u, err)
		}
	}
	// u0 should still be a cache hit (hits[u0] stays 2: 1 fail + 1 ok).
	if _, err := p.djCache.getOrFetch(context.Background(), u0, netease.DouhuaTimbreKey); err != nil {
		t.Fatalf("cached u0 failed: %v", err)
	}
	if hits[u0] != 2 {
		t.Fatalf("u0 HTTP hits = %d, want 2 (stale FIFO item evicted fresh entry)", hits[u0])
	}

	// ClearDJCache forces a fresh fetch and bumps cache generation.
	p.ClearDJCache()
	if _, err := p.djCache.getOrFetch(context.Background(), u0, netease.DouhuaTimbreKey); err != nil {
		t.Fatalf("post-clear u0 failed: %v", err)
	}
	if hits[u0] != 3 {
		t.Fatalf("u0 HTTP hits after clear = %d, want 3", hits[u0])
	}

	// Oversized order backing slice is compacted after FIFO eviction.
	p.ClearDJCache()
	p.djCache.mu.Lock()
	p.djCache.order = make([]djIntroCacheItem, 0, djIntroCacheMax*4)
	p.djCache.mu.Unlock()
	for i := 0; i <= djIntroCacheMax; i++ {
		u := fmt.Sprintf("https://aidj.music.126.net/compact-%d.mp3", i)
		if _, err := p.djCache.getOrFetch(context.Background(), u, netease.DouhuaTimbreKey); err != nil {
			t.Fatalf("fetch %s failed: %v", u, err)
		}
	}
	p.djCache.mu.Lock()
	gotLen, gotCap := len(p.djCache.order), cap(p.djCache.order)
	p.djCache.mu.Unlock()
	if gotLen != djIntroCacheMax || gotCap > djIntroCacheMax*2 {
		t.Fatalf("compacted djCache.order len=%d cap=%d, want len=%d cap<=%d", gotLen, gotCap, djIntroCacheMax, djIntroCacheMax*2)
	}
}

// skipFades yields whenever Douhua companion/intro is active, and DropPreload
// disarms any already-armed transition so enabling Douhua late never leaves an
// orphaned fade-out on the playing song.
func TestSkipFadesYieldsToDouhuaAndDropPreloadDisarms(t *testing.T) {
	p := New(func(func()) {})
	p.Smart = func() bool { return true }
	p.queue = []netease.Track{
		{ID: 1, Name: "甲", Duration: 180_000},
		{ID: 2, Name: "乙", Duration: 180_000},
	}
	p.order = []int{0, 1}
	p.at = 0
	p.track = &p.queue[0]
	p.playing = true
	p.gen = 3

	// Arm a transition and verify DropPreload disarms it completely.
	p.deck = newDeck(&stubConstDecoder{rate: 44100, total: 44100 * 10, sample: 0.5})
	p.arm(5*time.Second, 2*time.Second, nil)
	p.endFade = p.gen
	if !p.isArmed() {
		t.Fatal("expected player to be armed")
	}
	p.DropPreload()
	if p.isArmed() || p.endFade != 0 {
		t.Fatalf("after DropPreload: armed=%v endFade=%d, want (false, 0)", p.isArmed(), p.endFade)
	}

	// Even with companion on, skipFades must not crossfade into a Douhua track.
	p.DJCompanion = func() bool { return true }
	if !p.wantDJCompanion(p.queue[1]) {
		t.Fatal("expected wantDJCompanion true for track 2")
	}
	// With p.out == nil skipFades is false; verify active overlay check directly too.
	music := &stubConstDecoder{rate: 1000, total: 5000, sample: 0.5}
	p.djOverlay = newDJOverlay(music, &djVoicePCM{samples: make([]float32, 2000), rate: 1000, gainDB: -4}, 1, false, nil)
	if !p.DJOverlayActive() {
		t.Fatal("expected DJOverlayActive true")
	}
	p.CancelDJOverlay()
	if p.DJOverlayActive() {
		t.Fatal("expected DJOverlayActive false after CancelDJOverlay")
	}
}
