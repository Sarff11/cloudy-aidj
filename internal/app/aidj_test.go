package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

func TestAIDJToggleVerifyAndDisable(t *testing.T) {
	origVerify := verifyCompanion
	origFetch := fetchCompanionIntros
	defer func() {
		verifyCompanion = origVerify
		fetchCompanionIntros = origFetch
	}()

	a := newTestApp()
	a.settings = defaultSettings()
	a.useAIDJ()

	// Signed-out click must not enable AI DJ.
	a.toggleAIDJ()
	if a.aidjEnabled() || a.aidj.verifying {
		t.Fatalf("signed-out toggle unexpectedly activated aidj: enabled=%v verifying=%v", a.aidjEnabled(), a.aidj.verifying)
	}
	if a.stopLoginQR != nil {
		a.stopLoginQR()
	}

	// Signed in, verification error surfaces friendly message and leaves AI DJ off.
	a = newTestApp()
	a.settings = defaultSettings()
	a.useAIDJ()
	a.profile = &music.Account{ID: "7", Name: "Listener"}
	a.pl.Cue([]music.Track{namedSong(101, "Alpha")})
	verifyCompanion = func(context.Context) error { return errAIDJUnsupported }
	posts := make(chan func(), 8)
	a.postHook = func(fn func()) { posts <- fn }
	drainPost := func() {
		t.Helper()
		select {
		case fn := <-posts:
			fn()
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for postHook")
		}
	}
	a.toggleAIDJ()
	if !a.aidj.verifying {
		t.Fatal("expected verifying=true while companion verification is in flight")
	}
	drainPost()
	if a.aidjEnabled() || a.aidj.verifying {
		t.Fatalf("expected AI DJ off after verify failure, got enabled=%v verifying=%v", a.aidjEnabled(), a.aidj.verifying)
	}
	if a.toast != errAIDJUnsupported.Error() {
		t.Fatalf("toast=%q, want %q", a.toast, errAIDJUnsupported.Error())
	}

	// Verification success enables AI DJ and prefetches upcoming intros.
	verifyCompanion = func(context.Context) error { return nil }
	fetchCompanionIntros = func(context.Context, []music.Track) (map[music.Ref]*music.DJIntro, error) {
		return map[music.Ref]*music.DJIntro{}, nil
	}
	a.toggleAIDJ()
	drainPost()
	if !a.aidjEnabled() || !a.settings.AIDJ {
		t.Fatalf("expected AI DJ enabled after verification, enabled=%v setting=%v", a.aidjEnabled(), a.settings.AIDJ)
	}

	// Clicking toggle again disables AI DJ cleanly.
	a.toggleAIDJ()
	if a.aidjEnabled() || a.settings.AIDJ {
		t.Fatalf("expected AI DJ disabled, enabled=%v setting=%v", a.aidjEnabled(), a.settings.AIDJ)
	}

	// Clicking toggle while verifying cancels pending activation.
	block := make(chan struct{})
	verifyCompanion = func(context.Context) error {
		<-block
		return nil
	}
	a.toggleAIDJ()
	if !a.aidj.verifying {
		t.Fatal("expected verifying=true")
	}
	a.toggleAIDJ()
	if a.aidj.verifying {
		t.Fatal("expected verifying=false after cancel")
	}
	close(block)
	drainPost()
	if a.aidjEnabled() {
		t.Fatal("canceled verification must not enable AI DJ")
	}
}

func TestAIDJNilPlayerSafetyAndCacheCompaction(t *testing.T) {
	origFetch := fetchCompanionIntros
	defer func() { fetchCompanionIntros = origFetch }()

	fetchCompanionIntros = func(ctx context.Context, tracks []music.Track) (map[music.Ref]*music.DJIntro, error) {
		out := make(map[music.Ref]*music.DJIntro, len(tracks))
		for _, tr := range tracks {
			out[tr.Ref()] = &music.DJIntro{
				AudioURL: fmt.Sprintf("https://aidj.music.126.net/%s.mp3", tr.ID),
				Voice:    music.DouhuaTimbreKey,
			}
		}
		return out, nil
	}

	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.Account{ID: "7", Name: "Listener"}
	a.pl = nil
	a.useAIDJ()

	// Nil-player lifecycle calls must not panic.
	_ = a.aidjActive()
	a.aidj.verifyGen = 1
	a.finishAIDJVerify(1, nil)
	if !a.settings.AIDJ || !a.aidjEnabled() {
		t.Fatal("expected finishAIDJVerify to enable AI DJ even with nil player")
	}
	a.pauseAIDJForTogether()
	a.disableAIDJ()
	a.resetAIDJ()

	// Cache eviction zeroes old slots, compacts backing slice, and strictly bounds entries.
	a.settings.AIDJ = true
	a.syncAIDJEnabled()
	a.aidj.cache.mu.Lock()
	a.aidj.cache.order = make([]djIntroOrderItem, 0, aidjCacheMax*4)
	a.aidj.cache.mu.Unlock()
	for round := 0; round < 3; round++ {
		tracks := make([]music.Track, aidjCacheMax+16)
		for i := range tracks {
			tracks[i] = namedSong(int64(1000+round*100+i), fmt.Sprintf("Song %d-%d", round, i))
		}
		slots := a.aidjFetchBatch(tracks)
		for _, slot := range slots {
			<-slot.done
		}
		a.aidj.cache.mu.Lock()
		gotLen, gotCap, gotEntries := len(a.aidj.cache.order), cap(a.aidj.cache.order), len(a.aidj.cache.entries)
		a.aidj.cache.mu.Unlock()
		if gotLen != aidjCacheMax || gotCap > aidjCacheMax*2 || gotEntries > aidjCacheMax {
			t.Fatalf("round %d: cache order len=%d cap=%d entries=%d, want len=%d cap<=%d entries<=%d", round+1, gotLen, gotCap, gotEntries, aidjCacheMax, aidjCacheMax*2, aidjCacheMax)
		}
	}
}

func TestAIDJMultiChunkAndTransientErrorNoPoison(t *testing.T) {
	origFetch := fetchCompanionIntros
	defer func() { fetchCompanionIntros = origFetch }()

	var calls atomic.Int32
	fetchCompanionIntros = func(ctx context.Context, tracks []music.Track) (map[music.Ref]*music.DJIntro, error) {
		n := calls.Add(1)
		if n == 2 {
			return nil, errors.New("temporary network glitch")
		}
		out := make(map[music.Ref]*music.DJIntro, len(tracks))
		for _, tr := range tracks {
			out[tr.Ref()] = &music.DJIntro{
				AudioURL: fmt.Sprintf("https://aidj.music.126.net/%s.mp3", tr.ID),
				Voice:    music.DouhuaTimbreKey,
			}
		}
		return out, nil
	}

	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.AIDJ = true
	a.profile = &music.Account{ID: "7", Name: "Listener"}
	a.useAIDJ()

	tracks := make([]music.Track, 10)
	for i := range tracks {
		tracks[i] = namedSong(int64(2000+i), fmt.Sprintf("T%d", i))
	}
	slots := a.aidjFetchBatch(tracks)
	for _, slot := range slots {
		<-slot.done
	}
	if calls.Load() != 2 {
		t.Fatalf("calls=%d, want 2 (8 + 2 chunks)", calls.Load())
	}
	// Chunk 1 succeeded; chunk 2 failed transiently and must not be pinned as a miss.
	if slots[tracks[0].Ref()].intro == nil {
		t.Fatal("expected chunk 1 intro populated")
	}
	if slots[tracks[9].Ref()].intro != nil {
		t.Fatal("expected failed chunk 2 intro nil on first attempt")
	}

	// Retrying track 9 should immediately refetch and succeed.
	intro := a.aidjIntroFor(context.Background(), tracks[9])
	if intro == nil || intro.Voice != music.DouhuaTimbreKey {
		t.Fatalf("expected retry to recover from transient error, got %+v", intro)
	}
}

func TestAIDJRadioOfficialSceneAndHeartPick(t *testing.T) {
	origFM := personalFM
	origFetch := fetchCompanionIntros
	defer func() {
		personalFM = origFM
		fetchCompanionIntros = origFetch
	}()

	// Verify official SCENE_RCMD mappings.
	cases := map[string]string{
		"华语":    "CHINESE",
		"伤感":    "NIGHT_EMO",
		"运动":    "EXERCISE",
		"R&B":   "RHYTHM_BLUES",
		"二次元":   "ACG",
		"伤感|日语": "",
		"法语":    "",
	}
	for label, want := range cases {
		if got := styleSceneSubMode(label); got != want {
			t.Fatalf("styleSceneSubMode(%q) = %q, want %q", label, got, want)
		}
	}

	gotModes := make(chan string, 2)
	personalFM = func(mode string) ([]music.Track, error) {
		gotModes <- mode
		return []music.Track{namedSong(5001, "Rainy Night")}, nil
	}
	var fetchCalls atomic.Int32
	fetchCompanionIntros = func(ctx context.Context, tracks []music.Track) (map[music.Ref]*music.DJIntro, error) {
		fetchCalls.Add(1)
		out := map[music.Ref]*music.DJIntro{}
		for _, tr := range tracks {
			out[tr.Ref()] = &music.DJIntro{
				AudioURL: "https://aidj.music.126.net/5001.mp3",
				Voice:    music.DouhuaTimbreKey,
			}
		}
		return out, nil
	}

	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.AIDJ = true
	a.profile = &music.Account{ID: "7", Name: "Listener"}
	a.useAIDJ()
	a.postHook = func(fn func()) { fn() }

	gotTracks := make(chan []music.Track, 1)
	a.radioFeed(styleRadio("伤感"))(func(ts []music.Track) { gotTracks <- ts })

	select {
	case mode := <-gotModes:
		if mode != music.FMScene+":NIGHT_EMO" {
			t.Fatalf("scene mode = %q, want %q", mode, music.FMScene+":NIGHT_EMO")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for SCENE_RCMD personalFM call")
	}

	select {
	case ts := <-gotTracks:
		if len(ts) != 1 {
			t.Fatalf("expected 1 scene track, got %+v", ts)
		}
		intro := a.aidjIntroFor(context.Background(), ts[0])
		if intro == nil || intro.Voice != music.DouhuaTimbreKey {
			t.Fatalf("expected prefetched Douhua intro for scene track, got %+v", intro)
		}
		if got := fetchCalls.Load(); got != 1 {
			t.Fatalf("fetchCalls = %d, want 1 (reused async prefetch)", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for scene tracks")
	}

	// heartPick honors active accountSource().
	oldMain := mainSource.Load()
	custom := "netease-aidj"
	mainSource.Store(&custom)
	defer mainSource.Store(oldMain)

	likedRef := music.Ref{Source: custom, ID: "99"}
	a.mine = []music.Playlist{{ID: "99", Fixed: true}}
	a.route = route{page: pagePlaylist, ref: likedRef}
	a.pl.AttachRadio(heartRadio, func(func([]music.Track)) {})
	tr := music.Track{Source: custom, ID: "777", Name: "Liked"}
	if !a.heartPick(&tr) {
		t.Fatal("expected heartPick to accept track from active accountSource()")
	}
}

func TestAIDJSignOutAndTogetherLifecycle(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.AIDJ = true
	a.profile = &music.Account{ID: "7", Name: "Listener"}
	a.useAIDJ()
	if !a.aidjEnabled() {
		t.Fatal("expected aidj enabled")
	}

	// Entering Together pauses AI DJ without losing persisted preference.
	a.together.in = true
	a.pauseAIDJForTogether()
	if a.aidjEnabled() || a.aidjEnabledAtomic() {
		t.Fatal("expected aidj paused during Together")
	}
	if !a.settings.AIDJ {
		t.Fatal("expected settings.AIDJ preserved during Together")
	}

	// Leaving Together restores AI DJ automatically.
	a.togetherLeft(togetherEnd{})
	if !a.aidjEnabled() || !a.aidjEnabledAtomic() {
		t.Fatal("expected aidj restored after leaving Together")
	}

	// Sign-out clears in-memory cache and disables atomic flag.
	a.aidj.cache.mu.Lock()
	a.aidj.cache.entries = map[music.Ref]*djIntroSlot{{Source: music.NetEase, ID: "1"}: {done: make(chan struct{})}}
	a.aidj.cache.mu.Unlock()
	a.resetAIDJ()
	if a.aidjEnabledAtomic() {
		t.Fatal("expected atomic enabled=false after resetAIDJ")
	}
	a.aidj.cache.mu.Lock()
	n := len(a.aidj.cache.entries)
	a.aidj.cache.mu.Unlock()
	if n != 0 {
		t.Fatalf("expected cleared cache entries after resetAIDJ, got %d", n)
	}
}

func TestAIDJFMPageUI(t *testing.T) {
	origVerify := verifyCompanion
	origFM := personalFM
	origFetch := fetchCompanionIntros
	defer func() {
		verifyCompanion = origVerify
		personalFM = origFM
		fetchCompanionIntros = origFetch
	}()

	verifyCompanion = func(context.Context) error { return nil }
	personalFM = func(mode string) ([]music.Track, error) { return []music.Track{namedSong(1, "Intro Song")}, nil }
	fetchCompanionIntros = func(context.Context, []music.Track) (map[music.Ref]*music.DJIntro, error) { return nil, nil }

	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.Account{ID: "7", Name: "Listener"}
	a.useAIDJ()
	posts := make(chan func(), 4)
	a.postHook = func(fn func()) { posts <- fn }
	a.route = route{page: pageFM}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetDark(true)
	tt.Frame()
	if err := tt.Click("私人DJ"); err != nil {
		t.Fatalf("click 私人DJ pill: %v", err)
	}
	select {
	case fn := <-posts:
		fn()
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for companion verify post")
	}
	// Wait for the radioFeed goroutine started by playFM to finish before defer
	// restores package-level stubs (personalFM, fetchCompanionIntros).
	select {
	case <-posts:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for radio feed post")
	}
	tt.Frame()
	if !a.settings.AIDJ {
		t.Fatal("expected clicking 私人DJ pill to enable AI DJ")
	}
}

func TestAIDJDegradedSilentBackoffAndRecheck(t *testing.T) {
	origVerify := verifyCompanion
	origFetch := fetchCompanionIntros
	defer func() {
		verifyCompanion = origVerify
		fetchCompanionIntros = origFetch
	}()

	var fetchCalls atomic.Int32
	fetchCompanionIntros = func(context.Context, []music.Track) (map[music.Ref]*music.DJIntro, error) {
		fetchCalls.Add(1)
		return nil, errors.New("网易云暂时未能返回私人DJ内容（code=503）")
	}
	verifyCompanion = func(context.Context) error { return nil }

	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.AIDJ = true
	a.profile = &music.Account{ID: "7", Name: "Listener"}
	a.useAIDJ()
	posts := make(chan func(), 8)
	a.postHook = func(fn func()) { posts <- fn }

	// 1st failure records degraded state silently (no toast) without cooldown.
	if got := a.aidjIntroFor(context.Background(), namedSong(8001, "S1")); got != nil {
		t.Fatalf("expected nil on failed fetch, got %+v", got)
	}
	if a.toast != "" {
		t.Fatalf("background fetch failure must be silent, got toast %q", a.toast)
	}
	status, lastErr, _, cooldown := a.aidj.cache.snapshot()
	if status != aidjStatusDegraded || lastErr == "" || !cooldown.IsZero() {
		t.Fatalf("after 1st fail: status=%v err=%q cooldown=%v", status, lastErr, cooldown)
	}

	// 2nd consecutive failure engages backoff cooldown; 3rd call skips network silently.
	_ = a.aidjIntroFor(context.Background(), namedSong(8002, "S2"))
	_, _, _, cooldown = a.aidj.cache.snapshot()
	if cooldown.IsZero() {
		t.Fatal("expected backoff cooldown after 2nd consecutive failure")
	}
	callsBefore := fetchCalls.Load()
	_ = a.aidjIntroFor(context.Background(), namedSong(8003, "S3"))
	if fetchCalls.Load() != callsBefore {
		t.Fatalf("expected silent skip during cooldown: calls %d -> %d", callsBefore, fetchCalls.Load())
	}
	if a.toast != "" {
		t.Fatalf("cooldown degradation must stay silent, got toast %q", a.toast)
	}

	// Recheck from Settings clears cooldown and restores Ready without changing settings.AIDJ.
	a.settings.AIDJ = false
	for len(posts) > 0 {
		<-posts
	}
	a.recheckAIDJ()
	select {
	case fn := <-posts:
		fn()
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for recheckAIDJ post")
	}
	status, lastErr, _, cooldown = a.aidj.cache.snapshot()
	if status != aidjStatusReady || lastErr != "" || !cooldown.IsZero() {
		t.Fatalf("after recheck: status=%v err=%q cooldown=%v", status, lastErr, cooldown)
	}
	if a.settings.AIDJ {
		t.Fatal("recheckAIDJ must not flip settings.AIDJ on when it was off")
	}
}

func TestAIDJFrequencyAndDuckSettingsUI(t *testing.T) {
	origFetch := fetchCompanionIntros
	defer func() { fetchCompanionIntros = origFetch }()

	if g := aidjDuckGain(0); g < 0.59 || g > 0.61 {
		t.Fatalf("aidjDuckGain(0) = %v, want 0.60", g)
	}
	if g := aidjDuckGain(0.72); g < 0.23 || g > 0.25 {
		t.Fatalf("aidjDuckGain(0.72) = %v, want 0.24", g)
	}
	if g := aidjDuckGain(1); g < 0.09 || g > 0.11 {
		t.Fatalf("aidjDuckGain(1) = %v, want 0.10", g)
	}

	var calls atomic.Int32
	fetchCompanionIntros = func(ctx context.Context, tracks []music.Track) (map[music.Ref]*music.DJIntro, error) {
		calls.Add(1)
		return map[music.Ref]*music.DJIntro{}, nil
	}

	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.AIDJ = true
	a.profile = &music.Account{ID: "7", Name: "Listener"}
	a.useAIDJ()

	// Normal mode batches 3 tracks in 1 call; high mode splits into 3 single-track calls.
	batch := []music.Track{namedSong(9001, "A"), namedSong(9002, "B"), namedSong(9003, "C")}
	for _, slot := range a.aidjFetchBatch(batch) {
		<-slot.done
	}
	if calls.Load() != 1 {
		t.Fatalf("normal mode calls=%d, want 1", calls.Load())
	}
	a.setAIDJFrequency(aidjFreqHigh)
	calls.Store(0)
	batchHigh := []music.Track{namedSong(9011, "D"), namedSong(9012, "E"), namedSong(9013, "F")}
	for _, slot := range a.aidjFetchBatch(batchHigh) {
		<-slot.done
	}
	if calls.Load() != 3 {
		t.Fatalf("high mode calls=%d, want 3 single-track calls", calls.Load())
	}
	a.setAIDJFrequency(aidjFreqLow)
	if a.aidjIntroGap() != 2 {
		t.Fatalf("low mode gap=%d, want 2", a.aidjIntroGap())
	}

	// Playback settings page displays Private DJ diagnostics, frequency picker, and ducking slider.
	a.settingsView.open = true
	a.settingsView.tab = settingsPlayback
	tt := ui.NewTester(a.view, 1200, 900)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	for _, want := range []string{"私人DJ", "可用性状态", "解读频率", "人声压低力度"} {
		if !tt.HasText(want) {
			t.Fatalf("playback settings missing %q", want)
		}
	}
	if err := tt.Click("高频"); err != nil {
		t.Fatalf("click 高频: %v", err)
	}
	tt.Frame()
	if a.settings.AIDJFrequency != aidjFreqHigh {
		t.Fatalf("AIDJFrequency=%q after clicking 高频, want %q", a.settings.AIDJFrequency, aidjFreqHigh)
	}
}

// Release builds of this fork keep plugin management and install entries visible
// so new listeners can install companion plugins such as cloudy-netease-aidj.
func TestAIDJReleaseShowsPlugins(t *testing.T) {
	was := appVersion
	appVersion = func() string { return "1.5.5" }
	t.Cleanup(func() { appVersion = was })

	a := bundledApp(t)
	if !a.showsPlugins() {
		t.Fatal("expected fork release build to keep showsPlugins() true")
	}
	tt := ui.NewTester(a.view, 1200, 900)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	a.login.open, a.login.pick = true, music.NetEase
	a.redraw()
	settle(tt)
	if !tt.HasText("添加插件…") {
		t.Fatalf("login window missing 添加插件… in fork 1.5.5 release: %q", tt.Texts())
	}
	a.login.open = false
	a.openSettings()
	settle(tt)
	if _, ok := tt.Find("设置分类：插件"); !ok {
		t.Fatal("settings missing 设置分类：插件 in fork 1.5.5 release")
	}
}

func TestAIDJResetStripsLiveQueueAndInFlightRadio(t *testing.T) {
	origFM := personalFM
	origFetch := fetchCompanionIntros
	defer func() {
		personalFM = origFM
		fetchCompanionIntros = origFetch
	}()

	intro := &music.DJIntro{AudioURL: "https://aidj.music.126.net/live.mp3", Voice: music.DouhuaTimbreKey}
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.AIDJ = true
	a.profile = &music.Account{ID: "7", Name: "Listener"}
	a.useAIDJ()

	// Seed live queue and current track with ephemeral DJIntro metadata.
	tr := namedSong(7001, "Live Song")
	tr.DJIntro = intro
	a.pl.Cue([]music.Track{tr})
	if a.pl.Current() == nil || !a.pl.Current().HasDJIntro() {
		t.Fatal("expected cued track to carry DJIntro before reset")
	}
	a.resetAIDJ()
	if cur := a.pl.Current(); cur != nil && cur.DJIntro != nil {
		t.Fatalf("expected resetAIDJ to strip current track DJIntro, got %+v", cur.DJIntro)
	}
	if q := a.pl.Queue(); len(q) != 1 || q[0].DJIntro != nil {
		t.Fatalf("expected resetAIDJ to strip queued track DJIntro, got %+v", q)
	}

	// In-flight radioFeed delivers tracks immediately and disableAIDJ cancels stale fetch.
	a.settings.AIDJ = true
	a.syncAIDJEnabled()
	a.aidj.cache.recordOK(time.Now())
	personalFM = func(string) ([]music.Track, error) {
		return []music.Track{namedSong(7002, "Radio Song")}, nil
	}
	fetched := make(chan struct{}, 1)
	release := make(chan struct{})
	canceled := make(chan struct{}, 1)
	fetchCompanionIntros = func(ctx context.Context, _ []music.Track) (map[music.Ref]*music.DJIntro, error) {
		select {
		case fetched <- struct{}{}:
		default:
		}
		select {
		case <-ctx.Done():
			select {
			case canceled <- struct{}{}:
			default:
			}
			return nil, ctx.Err()
		case <-release:
		}
		return map[music.Ref]*music.DJIntro{
			{Source: music.NetEase, ID: "7002"}: intro,
		}, nil
	}
	posts := make(chan func(), 4)
	a.postHook = func(fn func()) { posts <- fn }
	gotCh := make(chan []music.Track, 1)
	a.radioFeed(fmRadio(music.FMDefault))(func(ts []music.Track) { gotCh <- ts })
	select {
	case <-fetched:
	case <-time.After(3 * time.Second):
		close(release)
		t.Fatal("timed out waiting for fetchCompanionIntros")
	}
	var postFn func()
	select {
	case postFn = <-posts:
	case <-time.After(3 * time.Second):
		close(release)
		t.Fatal("timed out waiting for radioFeed post")
	}
	a.disableAIDJ()
	close(release)
	select {
	case <-canceled:
	case <-time.After(3 * time.Second):
		t.Fatal("expected disableAIDJ to cancel in-flight fetch context")
	}
	postFn()
	var got []music.Track
	select {
	case got = <-gotCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for radioFeed callback")
	}
	if len(got) != 1 || got[0].DJIntro != nil {
		t.Fatalf("expected radioFeed track delivered without stale DJIntro, got %+v", got)
	}
	if gotIntro := a.aidjIntroFor(context.Background(), got[0]); gotIntro != nil {
		t.Fatalf("expected aidjIntroFor nil after disableAIDJ, got %+v", gotIntro)
	}
}

func TestAIDJNonBlockingFMAndDisableStopsChunks(t *testing.T) {
	origFM, origFetch := personalFM, fetchCompanionIntros
	defer func() {
		personalFM, fetchCompanionIntros = origFM, origFetch
	}()

	// 1. Slow intro fetch must not delay FM track delivery.
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.AIDJ = true
	a.profile = &music.Account{ID: "7", Name: "Listener"}
	a.pl = nil
	a.useAIDJ()
	a.postHook = func(fn func()) { fn() }

	personalFM = func(string) ([]music.Track, error) {
		return []music.Track{namedSong(8101, "Fast Song")}, nil
	}
	fetchCompanionIntros = func(ctx context.Context, _ []music.Track) (map[music.Ref]*music.DJIntro, error) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(3400 * time.Millisecond):
			return nil, nil
		}
	}
	start := time.Now()
	gotCh := make(chan int, 1)
	a.radioFeed(fmRadio(music.FMDefault))(func(ts []music.Track) { gotCh <- len(ts) })
	select {
	case n := <-gotCh:
		if n != 1 || time.Since(start) > 500*time.Millisecond {
			t.Fatalf("FM delivery n=%d elapsed=%s, want n=1 and <500ms", n, time.Since(start))
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for non-blocking FM delivery")
	}
	a.disableAIDJ()

	// 2. High-freq batch stops remaining chunks immediately on disableAIDJ.
	b := newTestApp()
	b.settings = defaultSettings()
	b.settings.AIDJ = true
	b.settings.AIDJFrequency = aidjFreqHigh
	b.profile = &music.Account{ID: "7", Name: "Listener"}
	b.useAIDJ()
	b.postHook = func(func()) {}

	started, release := make(chan struct{}), make(chan struct{})
	calls := make(chan string, 3)
	fetchCompanionIntros = func(ctx context.Context, ts []music.Track) (map[music.Ref]*music.DJIntro, error) {
		calls <- ts[0].ID
		if ts[0].ID == "8201" {
			close(started)
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return nil, nil
	}
	slots := b.aidjFetchBatch([]music.Track{namedSong(8201, "A"), namedSong(8202, "B"), namedSong(8203, "C")})
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("first chunk did not start")
	}
	b.disableAIDJ()
	close(release)
	for _, s := range slots {
		select {
		case <-s.done:
		case <-time.After(3 * time.Second):
			t.Fatal("slot remained open after disableAIDJ")
		}
	}
	if len(calls) != 1 {
		t.Fatalf("calls=%d after disableAIDJ, want 1", len(calls))
	}
	if status, _, _, _ := b.aidj.cache.snapshot(); status == aidjStatusDegraded {
		t.Fatalf("cancelled fetch on disableAIDJ should not mark status degraded")
	}
}

func TestAIDJFrequencyAtomicSnapshotRaceFree(t *testing.T) {
	origFetch := fetchCompanionIntros
	defer func() { fetchCompanionIntros = origFetch }()
	fetchCompanionIntros = func(context.Context, []music.Track) (map[music.Ref]*music.DJIntro, error) {
		return map[music.Ref]*music.DJIntro{}, nil
	}

	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.AIDJ = true
	a.profile = &music.Account{ID: "7", Name: "Listener"}
	a.useAIDJ()
	a.postHook = func(func()) {}

	var wg sync.WaitGroup
	stop := make(chan struct{})
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for n := 0; ; n++ {
				select {
				case <-stop:
					return
				default:
					_ = a.aidjBatchSize()
					_ = a.aidjMissTTLDuration()
					_ = a.aidjIntroFor(context.Background(), namedSong(int64(9500+id*100+n%5), "Race"))
				}
			}
		}(i)
	}
	freqs := []string{aidjFreqLow, aidjFreqNormal, aidjFreqHigh}
	for i := 0; i < 40; i++ {
		a.setAIDJFrequency(freqs[i%len(freqs)])
	}
	close(stop)
	wg.Wait()
}
