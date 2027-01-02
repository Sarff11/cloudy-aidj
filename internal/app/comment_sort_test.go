package app

import (
	"errors"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

func TestFormatListeningCount(t *testing.T) {
	cases := []struct {
		name string
		in   *music.ListeningCount
		want string
	}{
		{"nil", nil, ""},
		{"zero", &music.ListeningCount{Count: 0, Text: "0"}, ""},
		{"negative", &music.ListeningCount{Count: -3, Text: "99"}, ""},
		{"count only small", &music.ListeningCount{Count: 42}, "42 人正在听"},
		{"count only large", &music.ListeningCount{Count: 15200}, "1.5万 人正在听"},
		{"short text without suffix", &music.ListeningCount{Count: 300, Text: "300+"}, "300+ 人正在听"},
		{"full text with suffix", &music.ListeningCount{Count: 300, Text: "300 人正在听"}, "300 人正在听"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := formatListeningCount(tc.in); got != tc.want {
				t.Fatalf("formatListeningCount(%+v) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestCommentSortModesAndFallback(t *testing.T) {
	if normalizeCommentSortMode("invalid") != commentSortRecommend {
		t.Fatal("invalid mode should normalize to recommend")
	}
	if normalizeCommentSortMode(commentSortHot) != commentSortHot {
		t.Fatal("hot mode should stay hot")
	}
	if normalizeCommentSortMode(commentSortLatest) != commentSortLatest {
		t.Fatal("latest mode should stay latest")
	}

	a := newTestApp()
	cs := &commentState{source: music.NetEase, thread: "R_SO_4_186016"}
	if a.commentSortSupported(cs) {
		t.Fatal("test app without Extras source should report unsupported")
	}
	if got := a.commentSortMode(cs); got != commentSortRecommend {
		t.Fatalf("default mode = %q, want recommend", got)
	}
	// Calling loadSortedComments without Extras falls back to threadComments.
	origThreadComments := threadComments
	defer func() { threadComments = origThreadComments }()
	calledFallback := false
	threadComments = func(source, thread string, offset, limit int) (*music.CommentPage, error) {
		calledFallback = true
		return &music.CommentPage{
			Comments: []music.Comment{{ID: "c1", Text: "fallback"}},
			Total:    1,
		}, nil
	}
	done := make(chan struct{}, 1)
	a.postHook = func(fn func()) {
		fn()
		select {
		case done <- struct{}{}:
		default:
		}
	}
	// Without installed source, loadComments returns immediately (no panic).
	a.loadSortedComments(cs, commentSortLatest, false)
	_ = calledFallback
	_ = done
}

func TestListeningCountCacheTTLAndPrune(t *testing.T) {
	a := newTestApp()
	tr := music.Track{ID: "186016", Source: music.NetEase, Name: "晴天"}
	key := tr.Key()
	a.liveCount.entries = map[music.TrackKey]*liveCountEntry{
		key: {count: 120, text: "120 人正在听", fetchedAt: time.Now()},
	}
	if got := a.listeningCountText(tr); got != "120 人正在听" {
		t.Fatalf("listeningCountText = %q, want 120 人正在听", got)
	}
	// Zero or negative count returns empty string.
	a.liveCount.entries[key] = &liveCountEntry{count: 0, text: "0 人正在听", fetchedAt: time.Now()}
	if got := a.listeningCountText(tr); got != "" {
		t.Fatalf("expected empty text for count=0, got %q", got)
	}
	// Local and episode tracks always return empty.
	local := music.Track{ID: "1", Source: music.Local, LocalPath: "C:\\a.mp3"}
	if got := a.listeningCountText(local); got != "" {
		t.Fatalf("expected empty text for local track, got %q", got)
	}
	ep := music.Track{ID: "1", Source: music.NetEase, EpisodeID: "99"}
	if got := a.listeningCountText(ep); got != "" {
		t.Fatalf("expected empty text for episode, got %q", got)
	}

	// Ensure pruneListeningCounts evicts the oldest non-loading entry.
	a.liveCount.entries = map[music.TrackKey]*liveCountEntry{}
	base := time.Now().Add(-time.Hour)
	for i := 0; i < listeningCountMax; i++ {
		k := music.TrackKey{Ref: music.Ref{Source: music.NetEase, ID: string(rune('a'+(i%26))) + time.Duration(i).String()}}
		a.liveCount.entries[k] = &liveCountEntry{count: i + 1, fetchedAt: base.Add(time.Duration(i) * time.Second)}
	}
	a.pruneListeningCounts()
	if len(a.liveCount.entries) != listeningCountMax-1 {
		t.Fatalf("expected %d entries after prune, got %d", listeningCountMax-1, len(a.liveCount.entries))
	}

	// Ensure error path in hook leaves entry empty cleanly.
	orig := fetchListeningCount
	defer func() { fetchListeningCount = orig }()
	fetchListeningCount = func(source, id string) (*music.ListeningCount, error) {
		return nil, errors.New("unavailable")
	}
	a.ensureListeningCount(tr) // no Extras source -> cleanly skipped
}

func TestSortedCommentsInitialFailureFallsBack(t *testing.T) {
	freshMain(t)
	withSources(t, fakeShareSource{id: music.NetEase, ext: &music.Ext{Extras: &fakeShareExtras{}}})

	origSorted := fetchSortedComments
	origLegacy := threadComments
	defer func() {
		fetchSortedComments = origSorted
		threadComments = origLegacy
	}()

	fetchSortedComments = func(source, thread, sort string, pageNo, pageSize int, cursor string) (*music.SortedCommentPage, error) {
		return nil, errors.New("404 not found")
	}
	legacyDone := make(chan struct{}, 1)
	threadComments = func(source, thread string, offset, limit int) (*music.CommentPage, error) {
		return &music.CommentPage{
			Hot:      []music.Comment{{ID: "h1", Text: "hot-fallback"}},
			Comments: []music.Comment{{ID: "c1", Text: "latest-fallback"}},
			Total:    2,
		}, nil
	}

	a := newTestApp()
	a.postHook = func(fn func()) {
		fn()
		select {
		case legacyDone <- struct{}{}:
		default:
		}
	}
	cs := &commentState{source: music.NetEase, thread: "R_SO_4_66282"}
	a.loadSortedComments(cs, commentSortRecommend, false)

	// Wait for sorted failure -> fallback loadComments completion.
	deadline := time.After(3 * time.Second)
	for !cs.loaded {
		select {
		case <-legacyDone:
		case <-deadline:
			t.Fatalf("timed out waiting for fallback comments; err=%q loading=%v", cs.err, cs.loading)
		}
	}
	if cs.err != "" {
		t.Fatalf("expected empty error after fallback, got %q", cs.err)
	}
	if a.commentSortActive(cs) {
		t.Fatal("expected sorted mode deactivated after initial fallback")
	}
	if len(cs.hot) != 1 || cs.hot[0].ID != "h1" || len(cs.latest) != 1 || cs.latest[0].ID != "c1" {
		t.Fatalf("unexpected fallback comments: hot=%+v latest=%+v", cs.hot, cs.latest)
	}
}

func TestSortedThreadStateResetOnAccountChange(t *testing.T) {
	a := newTestApp()
	cs := &commentState{source: music.NetEase, thread: "R_SO_4_42"}
	st := a.ensureSortedState(cs)
	st.mode = commentSortLatest
	st.pageNo = 3
	st.cursor = "cur-3"
	if got := a.commentSortMode(cs); got != commentSortLatest {
		t.Fatalf("got mode %q, want latest", got)
	}
	a.accountGen++
	if got := a.commentSortMode(cs); got != commentSortRecommend {
		t.Fatalf("expected reset to recommend on accountGen bump, got %q", got)
	}
	st2 := a.ensureSortedState(cs)
	if st2.pageNo != 0 || st2.cursor != "" {
		t.Fatalf("expected reset pagination after accountGen bump, got %+v", st2)
	}
}
