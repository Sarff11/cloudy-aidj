package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
	"github.com/nya-owo/cloudy/internal/testmusic"
)

type similarStubExtras struct {
	music.Extras
	similar func(ctx context.Context, id string, limit int) ([]music.Track, error)
}

func (e similarStubExtras) SimilarSongs(ctx context.Context, id string, limit int) ([]music.Track, error) {
	return e.similar(ctx, id, limit)
}

type similarStubSource struct {
	testmusic.Source
	ext music.Ext
}

func (s *similarStubSource) Ext() *music.Ext { return &s.ext }

func drainPosts(t *testing.T, posts <-chan func()) {
	t.Helper()
	select {
	case fn := <-posts:
		fn()
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for postHook")
	}
}

func TestCanSimilarRoam(t *testing.T) {
	withSources(t,
		&similarStubSource{Source: testmusic.Source{ID: "ne"}, ext: music.Ext{Extras: similarStubExtras{}}},
		&similarStubSource{Source: testmusic.Source{ID: "plain"}, ext: music.Ext{}},
	)
	a := newTestApp()

	cases := []struct {
		name string
		tr   *music.Track
		want bool
	}{
		{"nil", nil, false},
		{"empty id", &music.Track{Source: "ne", ID: ""}, false},
		{"local", &music.Track{Source: music.Local, ID: "1"}, false},
		{"episode", &music.Track{Source: "ne", ID: "1", EpisodeID: "ep1"}, false},
		{"no extras", &music.Track{Source: "plain", ID: "1"}, false},
		{"unknown source", &music.Track{Source: "missing", ID: "1"}, false},
		{"supported", &music.Track{Source: "ne", ID: "42"}, true},
	}
	for _, tc := range cases {
		if got := a.canSimilarRoam(tc.tr); got != tc.want {
			t.Errorf("%s: canSimilarRoam = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestStartSimilarRoamDedupesPreservesAIDJAndChecksTogether(t *testing.T) {
	origFetch := fetchSimilarSongs
	origNow := similarNow
	defer func() {
		fetchSimilarSongs = origFetch
		similarNow = origNow
	}()

	var calledID string
	var calledLimit int
	withSources(t, &similarStubSource{
		Source: testmusic.Source{ID: music.NetEase},
		ext: music.Ext{Extras: similarStubExtras{
			similar: func(_ context.Context, id string, limit int) ([]music.Track, error) {
				calledID, calledLimit = id, limit
				return []music.Track{
					{ID: "1", Name: "Seed Dup"},
					{ID: "2", Name: "Good Two"},
					{ID: "2", Name: "Dup Two"},
					{ID: "3", Name: "Unavailable", Unavailable: true},
					{ID: "", Name: "Empty ID"},
					{ID: "4", Name: "Good Four"},
				}, nil
			},
		}},
	})

	posts := make(chan func(), 4)
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.SourceFallback = false
	a.settings.AIDJ = true
	a.profile = &music.Account{ID: "1", Name: "Tester"}
	a.postHook = func(fn func()) { posts <- fn }

	seed := music.Track{Source: music.NetEase, ID: "1", Name: "Seed"}

	// Together room refuses roam without starting fetch.
	a.together.in = true
	a.startSimilarRoam(seed)
	if calledID != "" {
		t.Fatalf("expected no fetch during Together, got id=%q", calledID)
	}
	if a.toast == "" {
		t.Fatal("expected refusal toast during Together")
	}

	// Normal roam fetches 20, dedupes, preserves AIDJ toggle, starts queue with seed first.
	a.together.in = false
	a.toast = ""
	a.startSimilarRoam(seed)
	drainPosts(t, posts)

	if calledID != "1" || calledLimit != 20 {
		t.Fatalf("SimilarSongs(%q, %d), want (\"1\", 20)", calledID, calledLimit)
	}
	if !a.settings.AIDJ {
		t.Fatal("startSimilarRoam must preserve Private DJ setting")
	}
	q := a.pl.Queue()
	if len(q) != 3 || q[0].ID != "1" || q[1].ID != "2" || q[2].ID != "4" {
		t.Fatalf("queue = %+v, want IDs [1 2 4]", q)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != "1" {
		t.Fatalf("current = %+v, want seed ID 1", cur)
	}
	if a.similarRoam.starting {
		t.Fatal("expected starting=false after completion")
	}
}

func TestStartSimilarRoamErrorsAndEmptyResults(t *testing.T) {
	origFetch := fetchSimilarSongs
	defer func() { fetchSimilarSongs = origFetch }()

	withSources(t, &similarStubSource{
		Source: testmusic.Source{ID: music.NetEase},
		ext:    music.Ext{Extras: similarStubExtras{}},
	})
	posts := make(chan func(), 4)
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.SourceFallback = false
	a.postHook = func(fn func()) { posts <- fn }
	seed := music.Track{Source: music.NetEase, ID: "10", Name: "Seed"}
	existing := []music.Track{{Source: music.NetEase, ID: "99", Name: "Existing"}}
	a.pl.PlayQueue(existing, 0)

	fetchSimilarSongs = func(music.Ref, int) ([]music.Track, error) {
		return nil, errors.New("network down")
	}
	a.startSimilarRoam(seed)
	drainPosts(t, posts)
	if a.toast != "获取相似歌曲失败，请稍后再试" {
		t.Fatalf("error toast = %q", a.toast)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != "99" {
		t.Fatalf("error must not replace current queue, current = %+v", cur)
	}

	fetchSimilarSongs = func(music.Ref, int) ([]music.Track, error) {
		return []music.Track{{Source: music.NetEase, ID: "10", Name: "Only Seed"}}, nil
	}
	a.startSimilarRoam(seed)
	drainPosts(t, posts)
	if a.toast != "暂时没有找到相似歌曲" {
		t.Fatalf("empty toast = %q", a.toast)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != "99" {
		t.Fatalf("empty result must not replace current queue, current = %+v", cur)
	}
}

func TestStartSimilarRoamStaleResponseDropped(t *testing.T) {
	origFetch := fetchSimilarSongs
	defer func() { fetchSimilarSongs = origFetch }()

	withSources(t, &similarStubSource{
		Source: testmusic.Source{ID: music.NetEase},
		ext:    music.Ext{Extras: similarStubExtras{}},
	})
	posts := make(chan func(), 4)
	a := newTestApp()
	a.postHook = func(fn func()) { posts <- fn }

	fetchSimilarSongs = func(music.Ref, int) ([]music.Track, error) {
		return []music.Track{{Source: music.NetEase, ID: "2", Name: "Late"}}, nil
	}
	seed := music.Track{Source: music.NetEase, ID: "1", Name: "Seed"}
	a.startSimilarRoam(seed)
	// User chooses another song before SimilarSongs finishes.
	a.pl.PlayQueue([]music.Track{{Source: music.NetEase, ID: "77", Name: "Later Choice"}}, 0)
	drainPosts(t, posts)
	if cur := a.pl.Current(); cur == nil || cur.ID != "77" {
		t.Fatalf("stale roam overwrote user choice: current=%+v", cur)
	}
}

func TestTryAutoContinueSimilarGuardsAndAdvance(t *testing.T) {
	origFetch := fetchSimilarSongs
	origNow := similarNow
	defer func() {
		fetchSimilarSongs = origFetch
		similarNow = origNow
	}()

	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	similarNow = func() time.Time { return now }

	withSources(t, &similarStubSource{
		Source: testmusic.Source{ID: music.NetEase},
		ext:    music.Ext{Extras: similarStubExtras{}},
	})
	posts := make(chan func(), 4)
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.SourceFallback = false
	a.postHook = func(fn func()) { posts <- fn }

	t1 := music.Track{Source: music.NetEase, ID: "1", Name: "One"}
	t2 := music.Track{Source: music.NetEase, ID: "2", Name: "Two"}
	a.pl.PlayQueue([]music.Track{t1, t2}, 1)

	var calls int
	release := make(chan struct{})
	fetchSimilarSongs = func(ref music.Ref, limit int) ([]music.Track, error) {
		calls++
		<-release
		return []music.Track{
			{Source: music.NetEase, ID: "1", Name: "Dup One"},
			{Source: music.NetEase, ID: "3", Name: "Three"},
			{Source: music.NetEase, ID: "4", Name: "Four"},
		}, nil
	}

	// Disabled setting.
	a.settings.AutoSimilarContinue = false
	if a.tryAutoContinueSimilar() {
		t.Fatal("should not run when AutoSimilarContinue is false")
	}

	a.settings.AutoSimilarContinue = true

	// RepeatAll / RepeatOne blocked.
	a.pl.SetMode(player.ModeLoop)
	if a.tryAutoContinueSimilar() {
		t.Fatal("should not run in ModeLoop")
	}
	a.pl.SetMode(player.ModeOne)
	if a.tryAutoContinueSimilar() {
		t.Fatal("should not run in ModeOne")
	}
	a.pl.SetMode(player.ModeShuffle)
	if a.tryAutoContinueSimilar() {
		t.Fatal("should not run in ModeShuffle")
	}
	a.pl.SetMode(player.ModeOrder)

	// Together blocked.
	a.together.in = true
	if a.tryAutoContinueSimilar() {
		t.Fatal("should not run during Together")
	}
	a.together.in = false

	// Radio blocked.
	a.pl.AttachRadio("fm:default", func(func([]music.Track)) {})
	if a.tryAutoContinueSimilar() {
		t.Fatal("should not run during radio")
	}
	a.pl.EndRadio()

	// Not at end of queue blocked.
	a.pl.Jump(0)
	if a.tryAutoContinueSimilar() {
		t.Fatal("should not run before queue end")
	}
	a.pl.Jump(1)

	// StopAfterSong blocked.
	a.pl.StopAfterSong = true
	if a.tryAutoContinueSimilar() {
		t.Fatal("should not run when StopAfterSong is set")
	}
	a.pl.StopAfterSong = false

	// First valid call starts async fetch; second call blocked by in-flight guard.
	if !a.tryAutoContinueSimilar() {
		t.Fatal("expected tryAutoContinueSimilar to start at end of normal queue")
	}
	if a.tryAutoContinueSimilar() {
		t.Fatal("expected in-flight guard to block double-fetch")
	}
	close(release)
	drainPosts(t, posts)

	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	q := a.pl.Queue()
	if len(q) != 4 || q[2].ID != "3" || q[3].ID != "4" {
		t.Fatalf("queue after auto-continue = %+v, want [1 2 3 4]", q)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != "3" {
		t.Fatalf("expected player to advance to track 3, got %+v", cur)
	}

	// Empty response on same seed + cooldown blocks immediate retry loop.
	fetchSimilarSongs = func(music.Ref, int) ([]music.Track, error) {
		calls++
		return nil, nil
	}
	a.pl.PlayQueue([]music.Track{t1}, 0)
	if !a.tryAutoContinueSimilar() {
		t.Fatal("expected fetch for new queue")
	}
	drainPosts(t, posts)
	if a.tryAutoContinueSimilar() {
		t.Fatal("expected cooldown to prevent immediate retry loop")
	}
	now = now.Add(similarAutoCooldown + time.Second)
	if !a.tryAutoContinueSimilar() {
		t.Fatal("expected fetch allowed after cooldown expires")
	}
	drainPosts(t, posts)
}
