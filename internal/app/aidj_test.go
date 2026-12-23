package app

import (
	"context"
	"errors"
	"fmt"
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

	// Cache eviction zeroes old slots and compacts backing slice.
	a.aidj.cache.mu.Lock()
	a.aidj.cache.order = make([]djIntroOrderItem, 0, aidjCacheMax*4)
	a.aidj.cache.mu.Unlock()
	tracks := make([]music.Track, aidjCacheMax+16)
	for i := range tracks {
		tracks[i] = namedSong(int64(1000+i), fmt.Sprintf("Song %d", i))
	}
	slots := a.aidjFetchBatch(tracks)
	for _, slot := range slots {
		<-slot.done
	}
	a.aidj.cache.mu.Lock()
	gotLen, gotCap := len(a.aidj.cache.order), cap(a.aidj.cache.order)
	a.aidj.cache.mu.Unlock()
	if gotLen != aidjCacheMax || gotCap > aidjCacheMax*2 {
		t.Fatalf("cache order len=%d cap=%d, want len=%d cap<=%d", gotLen, gotCap, aidjCacheMax, aidjCacheMax*2)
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
	fetchCompanionIntros = func(ctx context.Context, tracks []music.Track) (map[music.Ref]*music.DJIntro, error) {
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
		if len(ts) != 1 || !ts[0].HasDJIntro() || ts[0].DJIntro.Voice != music.DouhuaTimbreKey {
			t.Fatalf("expected enriched Douhua intro on scene track, got %+v", ts)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for enriched tracks")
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
	defer func() {
		verifyCompanion = origVerify
		personalFM = origFM
	}()

	verifyCompanion = func(context.Context) error { return nil }
	personalFM = func(mode string) ([]music.Track, error) { return []music.Track{namedSong(1, "Intro Song")}, nil }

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
	tt.Frame()
	if !a.settings.AIDJ {
		t.Fatal("expected clicking 私人DJ pill to enable AI DJ")
	}
}
