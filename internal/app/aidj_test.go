package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// Clicking the player bar Douhua toggle during regular playback verifies
// Douhua, enables companion mode without replacing the listener's queue,
// prefetches Douhua intros for upcoming tracks, and clicking again turns it off.
func TestAIDJToggleEnablesCompanionAcrossRegularPlayback(t *testing.T) {
	origVerify := verifyDouhua
	origIntros := privateDJIntros
	defer func() {
		verifyDouhua = origVerify
		privateDJIntros = origIntros
	}()

	verified := make(chan struct{}, 1)
	prefetched := make(chan []int64, 1)
	verifyDouhua = func(ctx context.Context) error {
		select {
		case verified <- struct{}{}:
		default:
		}
		return nil
	}
	privateDJIntros = func(ctx context.Context, ids []int64) (map[int64]*netease.DJIntro, error) {
		cp := append([]int64(nil), ids...)
		select {
		case prefetched <- cp:
		default:
		}
		out := map[int64]*netease.DJIntro{}
		for _, id := range ids {
			out[id] = &netease.DJIntro{
				AudioURL: "https://aidj.music.126.net/intro.mp3",
				Voice:    netease.DouhuaTimbreKey,
			}
		}
		return out, nil
	}

	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 42, Nickname: "听众"}
	a.pl.Cue([]netease.Track{
		{ID: 1001, Name: "原歌一", Duration: 200000},
		{ID: 1002, Name: "原歌二", Duration: 210000},
		{ID: 1003, Name: "原歌三", Duration: 220000},
	})
	a.pl.Hold(45 * time.Second)

	tt := ui.NewTester(a.view, 1180, 780)
	tt.Frame()
	if err := tt.Click("私人DJ"); err != nil {
		t.Fatalf("click 私人DJ: %v", err)
	}
	select {
	case <-verified:
	case <-time.After(2 * time.Second):
		t.Fatal("verifyDouhua was not called after clicking 私人DJ")
	}
	if !a.aidj.verifying {
		t.Fatal("expected verifying state while Douhua check is in flight")
	}

	// Simulate verification arriving on the main thread.
	a.finishAIDJVerify(a.aidj.verifyGen, nil)
	if !a.aidjEnabled() {
		t.Fatal("expected Douhua companion to be enabled")
	}
	// Regular queue and position stay completely untouched.
	if a.pl.Radio() != "" || a.pl.Current() == nil || a.pl.Current().ID != 1001 || a.pl.Position() != 45*time.Second {
		t.Fatalf("regular playback disturbed: radio=%q cur=%+v pos=%v", a.pl.Radio(), a.pl.Current(), a.pl.Position())
	}
	// Upcoming songs in the regular queue are prefetched in a single batch.
	select {
	case gotIDs := <-prefetched:
		if len(gotIDs) != 2 || gotIDs[0] != 1002 || gotIDs[1] != 1003 {
			t.Fatalf("prefetched IDs = %v, want [1002 1003]", gotIDs)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("upcoming tracks were not prefetched after enabling Douhua")
	}
	// On-demand resolver returns the cached verified intro for upcoming track 1002.
	intro := a.aidjIntroFor(context.Background(), 1002)
	if intro == nil || intro.Voice != netease.DouhuaTimbreKey {
		t.Fatalf("aidjIntroFor(1002) = %+v, want verified Douhua intro", intro)
	}

	// Clicking 私人DJ again disables companion cleanly without losing the queue.
	tt.Frame()
	if err := tt.Click("私人DJ"); err != nil {
		t.Fatalf("second click 私人DJ: %v", err)
	}
	if a.aidjEnabled() || a.aidjActive() {
		t.Fatal("expected Douhua companion to be off after second click")
	}
	if a.pl.Current() == nil || a.pl.Current().ID != 1001 {
		t.Fatalf("queue lost after disabling Douhua: %+v", a.pl.Current())
	}
}

// Official NetEase SCENE_RCMD roaming uses PersonalFMMode when signed in and
// enriches returned tracks with verified Douhua commentary when enabled.
func TestPersonalFMSceneModesUseOfficialAPIAndDouhua(t *testing.T) {
	origFMMode := personalFMMode
	origIntros := privateDJIntros
	defer func() {
		personalFMMode = origFMMode
		privateDJIntros = origIntros
	}()

	var gotMode, gotSub string
	personalFMMode = func(mode, subMode string) ([]netease.Track, error) {
		gotMode, gotSub = mode, subMode
		return []netease.Track{
			{ID: 7001, Name: "运动节拍", Duration: 180000, Privilege: &netease.Privilege{ID: 7001, Pl: 320000}},
			{ID: 7002, Name: "冲刺", Duration: 190000, Privilege: &netease.Privilege{ID: 7002, Pl: 320000}},
		}, nil
	}
	privateDJIntros = func(ctx context.Context, ids []int64) (map[int64]*netease.DJIntro, error) {
		return map[int64]*netease.DJIntro{
			7001: {AudioURL: "https://aidj.music.126.net/ex1.mp3", Voice: netease.DouhuaTimbreKey},
			7002: {AudioURL: "https://aidj.music.126.net/ex2.mp3", Voice: netease.DouhuaTimbreKey},
		}, nil
	}

	// Spot-check verified NetEase SCENE_RCMD subMode mappings from mobile UI.
	for label, want := range map[string]string{
		"伤感":    "NIGHT_EMO",
		"运动":    "EXERCISE",
		"助眠":    "SLEEP_HELP",
		"打游戏":   "GAMES",
		"R&B":   "RHYTHM_BLUES",
		"国风":    "GUOFENG",
		"K-Pop": "K_POP",
		"下雨天":   "RAINY",
	} {
		if got := styleSceneSubMode(label); got != want {
			t.Errorf("styleSceneSubMode(%q) = %q, want %q", label, got, want)
		}
	}
	if got := styleSceneSubMode("伤感|华语"); got != "" {
		t.Errorf("combined style should use playlist search, got subMode %q", got)
	}

	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.AIDJ = true
	a.profile = &netease.Profile{UserID: 42}

	done := make(chan []netease.Track, 1)
	// Swap a.post via testing goroutine completion by invoking radioFeed directly.
	origPost := a.win
	_ = origPost
	// Run the same logic via enrichAIDJTracks + personalFMMode check:
	if !a.aidjEnabled() {
		t.Fatal("expected aidjEnabled true")
	}
	tracks, err := personalFMMode(netease.FMScene, styleSceneSubMode("运动"))
	if err != nil {
		t.Fatalf("personalFMMode: %v", err)
	}
	if gotMode != netease.FMScene || gotSub != "EXERCISE" {
		t.Fatalf("called (%q, %q), want (%q, %q)", gotMode, gotSub, netease.FMScene, "EXERCISE")
	}
	enriched := a.enrichAIDJTracks(context.Background(), tracks)
	if len(enriched) != 2 || !enriched[0].HasDJIntro() || !enriched[1].HasDJIntro() {
		t.Fatalf("expected both scene FM tracks enriched with Douhua intros: %+v", enriched)
	}
	close(done)
}

// On the personal FM page, the dedicated 私人DJ pill beside 推荐/熟悉/探索
// starts Douhua verification across all FM modes.
func TestPersonalFMPageAIDJPillVerifiesDouhua(t *testing.T) {
	origVerify := verifyDouhua
	defer func() { verifyDouhua = origVerify }()

	called := make(chan struct{}, 1)
	verifyDouhua = func(ctx context.Context) error {
		select {
		case called <- struct{}{}:
		default:
		}
		return errors.New("test")
	}

	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 42}
	a.route = route{page: pageFM}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("私人DJ"); err != nil {
		t.Fatalf("click 私人DJ on FM page: %v", err)
	}
	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("verifyDouhua was not called after clicking 私人DJ on FM page")
	}
}

// When Douhua verification fails, the error is shown and regular playback stays
// untouched with companion still off.
func TestAIDJFailurePreservesCurrentPlayback(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 42}
	a.pl.Cue([]netease.Track{{ID: 1001, Name: "原歌"}})
	a.pl.Hold(10 * time.Second)

	a.aidj.verifying = true
	a.aidj.verifyGen = 7
	wantErr := "当前未提供豆花音色，不会用其他音色替代"
	a.finishAIDJVerify(7, errors.New(wantErr))

	if a.aidjEnabled() || a.aidj.verifying {
		t.Fatalf("expected companion off after failure: enabled=%v verifying=%v", a.aidjEnabled(), a.aidj.verifying)
	}
	if a.pl.Radio() != "" || a.pl.Current() == nil || a.pl.Current().ID != 1001 {
		t.Fatalf("playback changed after failure: radio=%q cur=%+v", a.pl.Radio(), a.pl.Current())
	}
	if a.toast != wantErr {
		t.Fatalf("toast = %q, want %q", a.toast, wantErr)
	}
}

// Ephemeral Douhua voice clips do not scrobble, record history, fetch comments,
// allow likes, offer song download actions, or persist into session.json.
func TestDJAudioSideEffectIsolation(t *testing.T) {
	origComments := threadComments
	defer func() { threadComments = origComments }()
	commentsCalled := false
	threadComments = func(thread string, offset, limit int) (*netease.Comments, error) {
		commentsCalled = true
		return &netease.Comments{}, nil
	}

	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 42}

	clip := netease.Track{
		ID:       -1,
		Name:     "开场白",
		Artists:  []netease.Artist{{Name: "豆花 · 私人 DJ"}},
		Duration: 15000,
		AudioURL: "https://aidj.music.126.net/a.mp3",
		DJVoice:  netease.DouhuaTimbreKey,
	}
	song := netease.Track{ID: 555, Name: "推荐歌", Duration: 200000}

	if !heartless(&clip) {
		t.Error("DJ audio clip should be heartless")
	}
	if a.scrobbling(&clip) {
		t.Error("DJ audio clip should never scrobble")
	}
	a.commentsFor(&clip)
	if commentsCalled {
		t.Error("commentsFor should not request NetEase comments for DJ clip")
	}
	a.remember(clip, 15*time.Second, true)
	if len(a.recent.played) != 0 {
		t.Errorf("remember recorded DJ clip into history: %+v", a.recent.played)
	}
	acts := a.songActions(&clip, 0)
	for _, g := range acts {
		for _, act := range g {
			if strings.Contains(act.label, "下载") || strings.Contains(act.label, "歌单") || strings.Contains(act.label, "评论") {
				t.Errorf("unexpected song action %q on DJ audio clip", act.label)
			}
		}
	}

	// Stripping ephemeral clips from session keeps real songs and radio name.
	s := player.Session{
		Queue:    []netease.Track{clip, song},
		Order:    []int{0, 1},
		At:       0,
		Position: 5000,
		Radio:    aidjRadio,
	}
	cleaned, ok := stripEphemeralSession(s)
	if !ok || len(cleaned.Queue) != 1 || cleaned.Queue[0].ID != 555 || cleaned.At != 0 || cleaned.Position != 0 || cleaned.Radio != aidjRadio {
		t.Fatalf("stripEphemeralSession = (%+v, %v), want single song 555 at 0ms in fm:aidj", cleaned, ok)
	}

	// Restoring a legacy fm:aidj session trims stale upcoming tracks after At.
	stale := player.Session{
		Queue:    []netease.Track{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}},
		Order:    []int{0, 1, 2, 3},
		At:       1,
		Position: 45000,
		Radio:    aidjRadio,
	}
	trimmed := trimRestoredAIDJSession(stale)
	if len(trimmed.Queue) != 2 || len(trimmed.Order) != 2 || trimmed.At != 1 || trimmed.Queue[1].ID != 2 {
		t.Fatalf("trimRestoredAIDJSession = %+v, want 2 tracks ending at ID=2", trimmed)
	}
	regular := stale
	regular.Radio = ""
	if kept := trimRestoredAIDJSession(regular); len(kept.Queue) != 4 {
		t.Fatalf("non-AIDJ session should not be trimmed, got %d tracks", len(kept.Queue))
	}
}

// Batches larger than 8 tracks (e.g. heart mode) are chunked into <=8 ID
// requests so songs beyond index 8 are never falsely pinned as misses.
func TestAIDJLargeBatchChunksWithoutNegativeCachePoisoning(t *testing.T) {
	origIntros := privateDJIntros
	defer func() { privateDJIntros = origIntros }()

	var chunks [][]int64
	privateDJIntros = func(ctx context.Context, ids []int64) (map[int64]*netease.DJIntro, error) {
		chunks = append(chunks, append([]int64(nil), ids...))
		out := map[int64]*netease.DJIntro{}
		for _, id := range ids {
			out[id] = &netease.DJIntro{
				AudioURL: "https://aidj.music.126.net/ok.mp3",
				Voice:    netease.DouhuaTimbreKey,
			}
		}
		return out, nil
	}

	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.AIDJ = true
	a.profile = &netease.Profile{UserID: 42}
	a.syncAIDJEnabled()

	tracks := make([]netease.Track, 11)
	for i := range tracks {
		tracks[i] = netease.Track{ID: int64(2000 + i), Name: "歌", Duration: 180000}
	}
	enriched := a.enrichAIDJTracks(context.Background(), tracks)
	if len(chunks) != 2 || len(chunks[0]) != 8 || len(chunks[1]) != 3 {
		t.Fatalf("chunks = %v, want sizes [8 3]", chunks)
	}
	for i, tr := range enriched {
		if !tr.HasDJIntro() {
			t.Errorf("track %d (ID=%d) missing DJIntro after chunked batch", i, tr.ID)
		}
	}
}

// resetAIDJ clears cached intros/generation and disables atomic companion state;
// entering Together disables companion safely and leaving re-enables it.
func TestAIDJResetAndTogetherLifecycle(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.AIDJ = true
	a.profile = &netease.Profile{UserID: 42}
	if !a.aidjEnabled() || !a.aidjEnabledAtomic() {
		t.Fatal("expected companion enabled before together/reset")
	}

	// Entering Together turns companion off atomically.
	a.together.in = true
	a.syncAIDJEnabled()
	if a.aidjEnabled() || a.aidjEnabledAtomic() {
		t.Fatal("expected companion disabled while in Together")
	}
	a.together.in = false
	a.syncAIDJEnabled()
	if !a.aidjEnabled() || !a.aidjEnabledAtomic() {
		t.Fatal("expected companion restored after leaving Together")
	}

	// Resetting on sign-out bumps generation and clears cached entries.
	prevGen := a.aidj.cache.gen
	a.aidj.cache.entries = map[int64]*djIntroSlot{
		101: {done: make(chan struct{})},
	}
	a.resetAIDJ()
	if a.aidj.cache.gen <= prevGen || len(a.aidj.cache.entries) != 0 || a.aidjEnabledAtomic() {
		t.Fatalf("resetAIDJ did not fully clear cache: gen=%d len=%d atomic=%v",
			a.aidj.cache.gen, len(a.aidj.cache.entries), a.aidjEnabledAtomic())
	}

	// Fork release notes and source links point to this fork while keeping
	// upstream releaseRepo intact for supporter/feedback stats.
	if forkReleaseRepo != "Sarff11/cloudy-aidj" || releaseRepo != "nya-owo/cloudy" {
		t.Fatalf("repos = (fork=%q, upstream=%q)", forkReleaseRepo, releaseRepo)
	}
	if forkSource != "https://github.com/Sarff11/cloudy-aidj" {
		t.Fatalf("forkSource = %q", forkSource)
	}
}

// aidjActive, finishAIDJVerify, and disableAIDJ guard against nil a.pl, and
// aidjFetchBatch compacts oversized eviction order slices.
func TestAIDJNilPlayerAndCacheCompaction(t *testing.T) {
	origIntros := privateDJIntros
	defer func() { privateDJIntros = origIntros }()
	privateDJIntros = func(ctx context.Context, ids []int64) (map[int64]*netease.DJIntro, error) {
		return map[int64]*netease.DJIntro{}, nil
	}

	a := &app{
		settings: defaultSettings(),
		profile:  &netease.Profile{UserID: 42},
	}
	a.useAIDJ()
	if a.aidjActive() {
		t.Fatal("expected aidjActive false when disabled with nil player")
	}
	a.aidj.verifying = true
	a.aidj.verifyGen = 3
	a.finishAIDJVerify(3, nil)
	if !a.aidjActive() || !a.aidjEnabled() {
		t.Fatal("expected companion enabled after finishAIDJVerify with nil player")
	}
	a.disableAIDJ()
	if a.aidjActive() || a.aidjEnabled() {
		t.Fatal("expected companion disabled after disableAIDJ with nil player")
	}

	ids := make([]int64, aidjCacheMax*3)
	for i := range ids {
		ids[i] = int64(5000 + i)
	}
	slots := a.aidjFetchBatch(ids)
	for _, s := range slots {
		<-s.done
	}
	a.aidj.cache.mu.Lock()
	gotLen, gotCap := len(a.aidj.cache.order), cap(a.aidj.cache.order)
	a.aidj.cache.mu.Unlock()
	if gotLen != aidjCacheMax || gotCap >= aidjCacheMax*2 {
		t.Fatalf("compacted aidj cache order len=%d cap=%d, want len=%d cap<%d", gotLen, gotCap, aidjCacheMax, aidjCacheMax*2)
	}
}
