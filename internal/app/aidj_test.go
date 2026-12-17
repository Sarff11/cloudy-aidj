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

// Clicking the player bar Douhua toggle during regular playback requests Douhua,
// saves the queue, switches into fm:aidj, and clicking it again restores the
// original queue and playback position.
func TestAIDJToggleSavesAndRestoresRegularQueue(t *testing.T) {
	origDJ := privateDJ
	defer func() { privateDJ = origDJ }()

	called := make(chan struct{}, 1)
	clip := netease.Track{
		ID:       -10,
		Name:     "豆花解读",
		Artists:  []netease.Artist{{Name: "豆花 · 私人 DJ"}},
		Duration: 12000,
		AudioURL: "https://aidj.music.126.net/seg.mp3",
		DJVoice:  netease.DouhuaTimbreKey,
	}
	rec := netease.Track{ID: 2001, Name: "推荐歌", Duration: 190000}
	privateDJ = func(ctx context.Context, skip map[int64]bool) ([]netease.Track, error) {
		select {
		case called <- struct{}{}:
		default:
		}
		return []netease.Track{clip, rec}, nil
	}

	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 42, Nickname: "听众"}

	// Start with a regular playlist playing at track 0, 45s in.
	a.pl.Cue([]netease.Track{
		{ID: 1001, Name: "原歌一", Duration: 200000},
		{ID: 1002, Name: "原歌二", Duration: 210000},
	})
	a.pl.Hold(45 * time.Second)

	snap := a.snapshotBeforeAIDJ()
	if snap == nil || snap.session.Position != 45000 || !snap.playing {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}

	tt := ui.NewTester(a.view, 1180, 780)
	tt.Frame()
	if err := tt.Click("豆花伴听"); err != nil {
		t.Fatalf("click 豆花伴听: %v", err)
	}
	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("privateDJ was not called after clicking 豆花伴听")
	}
	if a.radioStarting != aidjRadio {
		t.Fatalf("radioStarting = %q, want %q", a.radioStarting, aidjRadio)
	}

	// Simulate the async reply arriving on the main thread.
	req := playRequest{a.playGen, a.pl.Choice(), a.accountGen}
	a.finishAIDJStart(req, snap, []netease.Track{clip, rec}, nil)

	if a.pl.Radio() != aidjRadio {
		t.Fatalf("radio = %q, want %q", a.pl.Radio(), aidjRadio)
	}
	if cur := a.pl.Current(); cur == nil || !cur.IsDJAudio() || cur.ID != -10 {
		t.Fatalf("current = %+v, want Douhua clip -10", cur)
	}
	if !a.hasAIDJSnapshot() {
		t.Fatal("expected original playlist snapshot to be saved")
	}

	// Clicking 豆花伴听 again exits Douhua and restores the regular queue.
	tt.Frame()
	if err := tt.Click("豆花伴听"); err != nil {
		t.Fatalf("second click 豆花伴听: %v", err)
	}
	if a.pl.Radio() != "" {
		t.Fatalf("radio after exit = %q, want empty", a.pl.Radio())
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != 1001 {
		t.Fatalf("restored current = %+v, want track 1001", cur)
	}
	if len(a.pl.Queue()) != 2 || a.pl.Queue()[1].ID != 1002 {
		t.Fatalf("restored queue = %+v, want [1001, 1002]", a.pl.Queue())
	}
	if a.pl.Position() != 45*time.Second || !a.pl.Playing() {
		t.Fatalf("restored playback = (pos=%v playing=%v), want (45s, true)", a.pl.Position(), a.pl.Playing())
	}
}

// Selecting AI DJ on the personal FM page triggers Douhua private DJ.
func TestPersonalFMAIDJModeStartsPrivateDJ(t *testing.T) {
	origDJ := privateDJ
	defer func() { privateDJ = origDJ }()

	called := make(chan struct{}, 1)
	privateDJ = func(ctx context.Context, skip map[int64]bool) ([]netease.Track, error) {
		select {
		case called <- struct{}{}:
		default:
		}
		return nil, errors.New("test")
	}

	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 42}
	a.route = route{page: pageFM}
	a.pl.Cue([]netease.Track{{ID: 1, Name: "旧曲"}})
	a.pl.AttachRadio(fmRadio(netease.FMDefault), func(func([]netease.Track)) {})

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("AI DJ"); err != nil {
		t.Fatalf("click AI DJ on FM page: %v", err)
	}
	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("privateDJ was not called after selecting AI DJ in personal FM")
	}
	if a.radioStarting != aidjRadio {
		t.Fatalf("radioStarting = %q, want %q", a.radioStarting, aidjRadio)
	}
}

// When Douhua verification fails, the error is shown and the regular queue
// remains untouched.
func TestAIDJFailurePreservesCurrentPlayback(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 42}
	a.pl.Cue([]netease.Track{{ID: 1001, Name: "原歌"}})
	a.pl.Hold(10 * time.Second)

	snap := a.snapshotBeforeAIDJ()
	req := a.requestRadio(aidjRadio)
	wantErr := "当前未提供豆花音色，不会用其他音色替代"
	a.finishAIDJStart(req, snap, nil, errors.New(wantErr))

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

	// Stripping ephemeral clips from session keeps real songs and fm:aidj.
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

	// Restoring an fm:aidj session trims stale upcoming tracks after At so
	// AttachRadio immediately fetches fresh tracks carrying live DJIntro clips.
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
