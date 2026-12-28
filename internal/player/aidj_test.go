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
	"sync"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/audio"
	"github.com/nya-owo/cloudy/internal/music"
)

type djRoundTripFunc func(*http.Request) (*http.Response, error)

func (f djRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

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

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func TestFetchDJIntroAndResample(t *testing.T) {
	orig := djHTTPTransport
	defer func() { djHTTPTransport = orig }()

	sampleMP3, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	djHTTPTransport = djRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(sampleMP3)), Request: r}, nil
	})
	pcm, err := fetchDJIntro(context.Background(), &music.DJIntro{
		AudioURL: "https://aidj.music.126.net/intro.mp3",
		Voice:    music.DouhuaTimbreKey,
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

func TestDJOverlayDuckingMixAndSeekCancel(t *testing.T) {
	const rate = 1000
	dec := &stubConstDecoder{rate: rate, total: 5 * rate, sample: 0.5}
	voiceSamples := make([]float32, rate*2)
	for i := range voiceSamples {
		voiceSamples[i] = 0.4
	}
	doneCount := 0
	ov := newDJOverlay(dec, &djVoicePCM{samples: voiceSamples, rate: rate, gainDB: -4.0}, 1.0, false, func() {
		doneCount++
	})
	if !ov.active() {
		t.Fatal("overlay should be active initially")
	}

	buf := make([]float32, 200)
	var all []float32
	for len(all) < 4*rate*2 {
		n, err := ov.Read(buf)
		all = append(all, buf[:n]...)
		if err != nil {
			break
		}
	}
	if math.Abs(float64(all[50*2]-0.5)) > 0.005 {
		t.Fatalf("opening breath sample = %.4f, want 0.5000", all[50*2])
	}
	wantLead := float32(0.5 * djDuckGain)
	if all[235*2] <= wantLead+0.05 || all[235*2] >= 0.5-0.05 {
		t.Fatalf("ducking ramp midpoint sample = %.4f", all[235*2])
	}
	if all[800*2] <= wantLead+0.20 {
		t.Fatalf("mixed voiceover sample = %.4f, want > %.4f", all[800*2], wantLead+0.20)
	}
	if math.Abs(float64(all[3000*2]-0.5)) > 0.005 {
		t.Fatalf("restored sample = %.4f, want 0.5000", all[3000*2])
	}
	if ov.active() || doneCount != 1 {
		t.Fatalf("after completion: active=%v doneCount=%d", ov.active(), doneCount)
	}

	// Failed Decoder.SetPosition leaves overlay state untouched.
	seekErr := errors.New("seek failed")
	decErr := &stubConstDecoder{rate: rate, total: 5 * rate, sample: 0.5, setPosErr: seekErr}
	errDone := 0
	ovErr := newDJOverlay(decErr, &djVoicePCM{samples: voiceSamples, rate: rate, gainDB: -4.0}, 1.0, false, func() {
		errDone++
	})
	if err := ovErr.SetPosition(2 * rate); !errors.Is(err, seekErr) {
		t.Fatalf("SetPosition error = %v, want %v", err, seekErr)
	}
	if !ovErr.active() || errDone != 0 || ovErr.pos != 0 || ovErr.voice == nil {
		t.Fatalf("failed SetPosition mutated overlay")
	}

	// Wrapped io.EOF still closes the overlay and notifies once.
	decEOF := &stubConstDecoder{rate: rate, total: 100, sample: 0.5, eofErr: fmt.Errorf("stream ended: %w", io.EOF)}
	eofDone := 0
	ovEOF := newDJOverlay(decEOF, &djVoicePCM{samples: voiceSamples, rate: rate, gainDB: -4.0}, 1.0, false, func() {
		eofDone++
	})
	if _, err := ovEOF.Read(make([]float32, 400)); !errors.Is(err, io.EOF) {
		t.Fatalf("Read error = %v, want wrapped io.EOF", err)
	}
	if ovEOF.active() || eofDone != 1 || !ovEOF.done || ovEOF.voice != nil {
		t.Fatalf("wrapped EOF did not finish overlay")
	}
}

func TestDJIntroCacheDeduplicatesEvictsAndCompacts(t *testing.T) {
	orig := djHTTPTransport
	defer func() { djHTTPTransport = orig }()

	sampleMP3, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	hits := map[string]int{}
	djHTTPTransport = djRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		hits[r.URL.String()]++
		mu.Unlock()
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(sampleMP3)), Request: r}, nil
	})
	var cache djIntroCache
	u := "https://aidj.music.126.net/cached.mp3"
	intro := &music.DJIntro{AudioURL: u, Voice: music.DouhuaTimbreKey}
	if _, err := fetchDJIntroCached(context.Background(), &cache, intro); err != nil {
		t.Fatal(err)
	}
	if _, err := fetchDJIntroCached(context.Background(), &cache, intro); err != nil {
		t.Fatal(err)
	}
	if hits[u] != 1 {
		t.Fatalf("hits = %d, want 1", hits[u])
	}

	// Oversized order backing slice compacts after eviction.
	cache.clear()
	cache.mu.Lock()
	cache.order = make([]djIntroCacheItem, 0, djIntroCacheMax*4)
	cache.mu.Unlock()
	for i := 0; i <= djIntroCacheMax; i++ {
		url := fmt.Sprintf("https://aidj.music.126.net/compact-%d.mp3", i)
		if _, err := cache.getOrFetch(context.Background(), url, music.DouhuaTimbreKey); err != nil {
			t.Fatal(err)
		}
	}
	cache.mu.Lock()
	gotLen, gotCap := len(cache.order), cap(cache.order)
	cache.mu.Unlock()
	if gotLen != djIntroCacheMax || gotCap > djIntroCacheMax*2 {
		t.Fatalf("compacted order len=%d cap=%d", gotLen, gotCap)
	}
}

func TestMultiClipDJIntroAndCancelOverlay(t *testing.T) {
	orig := djHTTPTransport
	defer func() { djHTTPTransport = orig }()

	sampleMP3, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	djHTTPTransport = djRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(sampleMP3)), Request: r}, nil
	})
	single, err := fetchDJIntro(context.Background(), &music.DJIntro{
		AudioURL: "https://aidj.music.126.net/s1.mp3",
		Voice:    music.DouhuaTimbreKey,
	})
	if err != nil {
		t.Fatal(err)
	}
	multi, err := fetchDJIntro(context.Background(), &music.DJIntro{
		Voice: music.DouhuaTimbreKey,
		Clips: []music.DJIntroClip{
			{AudioURL: "https://aidj.music.126.net/s1.mp3", GainDB: -4.0},
			{AudioURL: "https://aidj.music.126.net/s2.mp3", GainDB: -4.0},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	wantFrames := len(single.samples)*2 + int(math.Round(0.12*float64(single.rate)))*2
	if absInt(len(multi.samples)-wantFrames) > 8 {
		t.Fatalf("multi len=%d want ~%d", len(multi.samples), wantFrames)
	}

	p := New(func(fn func()) { fn() })
	changes := 0
	p.Changed = func() { changes++ }
	ov := newDJOverlay(&stubConstDecoder{rate: 1000, total: 5000, sample: 0.5}, &djVoicePCM{samples: make([]float32, 2000), rate: 1000}, 1.0, false, nil)
	p.djOverlay = ov
	if !p.DJOverlayActive() {
		t.Fatal("expected active overlay")
	}
	p.CancelDJOverlay()
	if p.DJOverlayActive() || changes != 1 {
		t.Fatalf("after cancel: active=%v changes=%d", p.DJOverlayActive(), changes)
	}
}

func TestSkipFadesYieldsToDouhuaAndDropPreloadDisarms(t *testing.T) {
	p := New(func(fn func()) { fn() })
	p.Smart = func() bool { return true }
	p.Crossfade = func() time.Duration { return 4 * time.Second }
	tr0 := music.Track{Source: music.NetEase, ID: "100", Name: "A", Duration: 180_000}
	tr1 := music.Track{Source: music.NetEase, ID: "200", Name: "B", Duration: 180_000}
	p.queue = []music.Track{tr0, tr1}
	p.order = []int{0, 1}
	p.at = 0
	p.track = &p.queue[0]
	p.playing = true
	p.out = audio.NewPlayer(&stubConstDecoder{rate: 44100, total: 44100 * 60, sample: 0.2})
	defer p.out.Close()
	p.out.Play()

	if !p.skipFades(1) {
		t.Fatal("expected skipFades true before companion is enabled")
	}
	p.DJCompanion = func() bool { return true }
	if p.skipFades(1) {
		t.Fatal("expected skipFades false when DJCompanion is enabled")
	}

	p.gen = 7
	p.endFade = 7
	p.fadeInNext = 3 * time.Second
	p.DropPreload()
	if p.endFade != 0 || p.fadeInNext != 0 {
		t.Fatalf("DropPreload did not clear pending fade: endFade=%d fadeInNext=%v", p.endFade, p.fadeInNext)
	}
}

func TestDJOverlayCustomDuckGainAndSkipCadence(t *testing.T) {
	const rate = 1000
	dec := &stubConstDecoder{rate: rate, total: 5000, sample: 0.5}
	voice := make([]float32, 1000*2)
	ov := newDJOverlayWithDuck(dec, &djVoicePCM{samples: voice, rate: rate, gainDB: -4.0}, 1.0, false, 0.50, nil)
	buf := make([]float32, 500*2)
	if _, err := ov.Read(buf); err != nil {
		t.Fatalf("Read: %v", err)
	}
	// After lead (350 frames), silent voice leaves music ducked to custom 0.50 (0.5 * 0.50 = 0.25).
	got := buf[400*2]
	if math.Abs(float64(got)-0.25) > 0.02 {
		t.Fatalf("custom ducked sample=%v, want ~0.25", got)
	}

	// Clamping protects against extreme or invalid duck gains.
	if g := clampDJDuckGain(0.01); g != minDJDuckGain {
		t.Fatalf("clamp low=%v want %v", g, minDJDuckGain)
	}
	if g := clampDJDuckGain(0.99); g != maxDJDuckGain {
		t.Fatalf("clamp high=%v want %v", g, maxDJDuckGain)
	}
	if g := clampDJDuckGain(0); g != djDuckGain {
		t.Fatalf("clamp zero=%v want %v", g, djDuckGain)
	}

	// Quiet-song countdown disables intro & re-enables fades until cleared.
	p := New(func(fn func()) { fn() })
	p.Smart = func() bool { return true }
	p.Crossfade = func() time.Duration { return 4 * time.Second }
	p.DJCompanion = func() bool { return true }
	p.DJIntroGap = func() int { return 2 }
	tr0 := music.Track{Source: music.NetEase, ID: "100", Name: "A", Duration: 180_000}
	tr1 := music.Track{Source: music.NetEase, ID: "200", Name: "B", Duration: 180_000}
	p.queue = []music.Track{tr0, tr1}
	p.order = []int{0, 1}
	p.at = 0
	p.track = &p.queue[0]
	p.playing = true
	p.out = audio.NewPlayer(&stubConstDecoder{rate: 44100, total: 44100 * 60, sample: 0.2})
	defer p.out.Close()
	p.out.Play()

	if !p.wantIntroFor(tr1) || p.skipFades(1) {
		t.Fatal("expected intro active and fades suppressed when djSkipLeft==0")
	}
	p.djSkipLeft = p.djIntroGap()
	if p.wantIntroFor(tr1) {
		t.Fatal("expected wantIntroFor false while djSkipLeft>0")
	}
	if !p.skipFades(1) {
		t.Fatal("expected fades allowed while djSkipLeft>0")
	}
	p.ResetDJSkip()
	if !p.wantIntroFor(tr1) {
		t.Fatal("expected wantIntroFor true after ResetDJSkip")
	}
}

func TestDJCompanionRecheckClearCacheAndBackwardSeekAfterCancel(t *testing.T) {
	// Pre-attached DJIntro is honored when DJCompanion is nil (standalone),
	// but suppressed as soon as DJCompanion() reports false.
	intro := &music.DJIntro{AudioURL: "https://aidj.music.126.net/pre.mp3", Voice: music.DouhuaTimbreKey}
	tr := music.Track{Source: music.NetEase, ID: "300", Name: "Pre", Duration: 180_000, DJIntro: intro}
	p := New(func(fn func()) { fn() })
	if !p.wantIntroFor(tr) {
		t.Fatal("expected pre-attached DJIntro honored when DJCompanion is nil")
	}
	on := false
	p.DJCompanion = func() bool { return on }
	if p.wantIntroFor(tr) {
		t.Fatal("expected wantIntroFor false when DJCompanion is off even with pre-attached DJIntro")
	}

	// ClearDJCache bumps djGen, strips DJIntro from live queue/track, and discards preload.
	p.queue = []music.Track{tr}
	p.order = []int{0}
	p.track = &p.queue[0]
	preCh := make(chan struct{})
	close(preCh)
	preCtx, preCancel := context.WithCancel(context.Background())
	p.pre = &preload{cancel: preCancel, audio: preCh, words: nil, stopStarting: func() {}}
	genBefore := p.djGen
	p.ClearDJCache()
	if p.djGen == genBefore {
		t.Fatal("expected ClearDJCache to bump djGen")
	}
	if p.queue[0].DJIntro != nil || p.track.DJIntro != nil || p.pre != nil {
		t.Fatalf("expected ClearDJCache to strip queue/track intros and discard preload: q=%v t=%v pre=%v", p.queue[0].DJIntro, p.track.DJIntro, p.pre)
	}
	if preCtx.Err() == nil {
		t.Fatal("expected discarded preload context to be cancelled")
	}

	// opened must not attach djOverlay when introGen is stale or DJCompanion is off.
	on = true
	p2 := New(func(fn func()) { fn() })
	p2.DJCompanion = func() bool { return on }
	p2.queue = []music.Track{tr}
	p2.order = []int{0}
	p2.at = 0
	p2.track = &p2.queue[0]
	voicePCM := &djVoicePCM{samples: make([]float32, 2000), rate: 1000, gainDB: -4.0}
	openStub := func() *stubConstDecoder {
		return &stubConstDecoder{rate: 1000, total: 5000, sample: 0.5}
	}
	// Case 1: DJCompanion turned off before opened runs.
	on = false
	staleGen := p2.djGen
	p2.opened(1, tr, &Stream{}, &streamStub{dec: openStub()}, voicePCM, staleGen, nil, 0, 1, 0)
	if p2.djOverlay != nil {
		t.Fatal("opened attached djOverlay even though DJCompanion was off")
	}
	p2.stop()
	// Case 2: djGen bumped (e.g. ClearDJCache/DropPreload) before opened runs.
	on = true
	p2.djGen++
	p2.opened(2, tr, &Stream{}, &streamStub{dec: openStub()}, voicePCM, staleGen, nil, 0, 1, 0)
	if p2.djOverlay != nil {
		t.Fatal("opened attached djOverlay for stale djGen")
	}
	p2.stop()

	// Backward seek after cancel resets cancelFrame so gain restores cleanly.
	const rate = 1000
	dec := &stubConstDecoder{rate: rate, total: 5000, sample: 0.5}
	ov := newDJOverlay(dec, &djVoicePCM{samples: make([]float32, rate*2), rate: rate, gainDB: -4.0}, 1.0, false, nil)
	if _, err := ov.Read(make([]float32, 400*2)); err != nil {
		t.Fatalf("Read before cancel: %v", err)
	}
	if !ov.cancel() {
		t.Fatal("expected cancel to report active voiceover")
	}
	if err := ov.SetPosition(0); err != nil {
		t.Fatalf("SetPosition(0) after cancel: %v", err)
	}
	restored := make([]float32, 400*2)
	if _, err := ov.Read(restored); err != nil {
		t.Fatalf("Read after backward seek: %v", err)
	}
	if math.Abs(float64(restored[350*2]-0.5)) > 0.005 {
		t.Fatalf("sample after backward seek cancel ramp = %.4f, want 0.5000", restored[350*2])
	}
}

func TestDJOverlayCancelVoiceFadeAndShortSeekCancel(t *testing.T) {
	const rate = 1000
	voice := make([]float32, rate*4)
	for i := range voice {
		voice[i] = 0.4
	}
	// Cancel keeps voice fading smoothly instead of dropping to 0 on sample 0.
	ov := newDJOverlay(&stubConstDecoder{rate: rate, total: rate * 5, sample: 0}, &djVoicePCM{samples: voice, rate: rate}, 1, false, nil)
	buf := make([]float32, 2*700)
	if _, err := ov.Read(buf); err != nil {
		t.Fatal(err)
	}
	last := buf[len(buf)-1]
	ov.cancel()
	if _, err := ov.Read(buf[:2*251]); err != nil {
		t.Fatal(err)
	}
	if buf[0] <= 0.1 || buf[0] > last+0.01 {
		t.Fatalf("cancel first sample = %.4f, want smooth continuation from %.4f", buf[0], last)
	}
	if buf[2*45] != 0 || buf[2*250] != 0 {
		t.Fatalf("expected voice faded out after cancelVoiceRamp: mid=%.4f final=%.4f", buf[2*45], buf[2*250])
	}
	if !ov.done || ov.voice != nil {
		t.Fatalf("expected overlay done and voice released after cancelRamp")
	}

	// Short forward seek (250ms) cancels overlay; tiny snap (20ms) preserves it.
	ovSnap := newDJOverlay(&stubConstDecoder{rate: rate, total: rate * 5, sample: 0}, &djVoicePCM{samples: voice, rate: rate}, 1, false, nil)
	if _, err := ovSnap.Read(make([]float32, 2*700)); err != nil {
		t.Fatal(err)
	}
	if err := ovSnap.SetPosition(720); err != nil {
		t.Fatal(err)
	}
	if !ovSnap.active() {
		t.Fatal("tiny 20ms decoder correction should keep overlay active")
	}
	if err := ovSnap.SetPosition(950); err != nil {
		t.Fatal(err)
	}
	if ovSnap.active() {
		t.Fatal("250ms seek should cancel overlay")
	}

	// User Player.Seek cancels an active overlay even for short jumps.
	p, _ := gaplessPlayer(t)
	changes := 0
	p.Changed = func() { changes++ }
	ovUser := newDJOverlay(&stubConstDecoder{rate: rate, total: rate * 5, sample: 0}, &djVoicePCM{samples: voice, rate: rate}, 1, false, nil)
	p.djOverlay = ovUser
	p.Seek(100 * time.Millisecond)
	if p.DJOverlayActive() || changes == 0 {
		t.Fatalf("expected Player.Seek to cancel active overlay: active=%v changes=%d", p.DJOverlayActive(), changes)
	}
}

type streamStub struct {
	dec *stubConstDecoder
}

func (s *streamStub) SampleRate() int                 { return s.dec.SampleRate() }
func (s *streamStub) Channels() int                   { return s.dec.Channels() }
func (s *streamStub) Len() int64                      { return s.dec.Len() }
func (s *streamStub) Read(dst []float32) (int, error) { return s.dec.Read(dst) }
func (s *streamStub) SetPosition(frame int64) error   { return s.dec.SetPosition(frame) }
func (s *streamStub) Close() error                    { return nil }
func (s *streamStub) source() (*download, *spectrum) {
	return &download{dropView: func() {}}, nil
}
