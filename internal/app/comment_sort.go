package app

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// commentSortMode identifies the sort order for Extras.SortedComments.
type commentSortMode string

const (
	commentSortRecommend commentSortMode = music.CommentSortRecommend
	commentSortHot       commentSortMode = music.CommentSortHot
	commentSortLatest    commentSortMode = music.CommentSortLatest
)

var commentSortModes = []struct {
	mode  commentSortMode
	label string
}{
	{commentSortRecommend, "推荐"},
	{commentSortHot, "最热"},
	{commentSortLatest, "最新"},
}

const (
	listeningCountTTL    = 60 * time.Second
	listeningCountErrTTL = 30 * time.Second
	listeningCountMax    = 128
)

// Test hooks so unit tests run without a live plugin host.
var (
	fetchSortedComments = func(source, thread, sort string, pageNo, pageSize int, cursor string) (*music.SortedCommentPage, error) {
		ex := sourceExtensions(music.Ref{Source: source}).Extras
		if ex == nil {
			return nil, music.ErrUnsupported
		}
		ctx, cancel := sourceContext()
		defer cancel()
		return ex.SortedComments(ctx, thread, sort, pageNo, pageSize, cursor)
	}
	fetchListeningCount = func(source, id string) (*music.ListeningCount, error) {
		ex := sourceExtensions(music.Ref{Source: source}).Extras
		if ex == nil {
			return nil, music.ErrUnsupported
		}
		ctx, cancel := sourceContext()
		defer cancel()
		return ex.ListeningCount(ctx, id)
	}
)

type sortedThreadState struct {
	mode       commentSortMode
	pageNo     int
	cursor     string
	gen        uint64
	accountGen int
}

type liveCountEntry struct {
	count     int
	text      string
	fetchedAt time.Time
	loading   bool
}

// liveCountState holds TTL-cached real-time listening counts and per-thread
// sorted comment pagination state. All fields are read and mutated on the UI
// main thread (no embedded mutexes).
type liveCountState struct {
	entries map[music.TrackKey]*liveCountEntry
	sorts   map[string]*sortedThreadState
}

func commentSortKey(cs *commentState) string {
	return cs.source + ":" + cs.thread
}

func normalizeCommentSortMode(mode commentSortMode) commentSortMode {
	switch mode {
	case commentSortRecommend, commentSortHot, commentSortLatest:
		return mode
	}
	return commentSortRecommend
}

func (a *app) commentSortSupported(cs *commentState) bool {
	return cs != nil && cs.source != "" && cs.thread != "" && sourceExtensions(music.Ref{Source: cs.source}).Extras != nil
}

func (a *app) ensureSortedState(cs *commentState) *sortedThreadState {
	if a.liveCount.sorts == nil {
		a.liveCount.sorts = map[string]*sortedThreadState{}
	}
	key := commentSortKey(cs)
	st := a.liveCount.sorts[key]
	if st == nil || st.accountGen != a.accountGen {
		st = &sortedThreadState{
			mode:       commentSortRecommend,
			accountGen: a.accountGen,
		}
		a.liveCount.sorts[key] = st
	}
	return st
}

func (a *app) commentSortMode(cs *commentState) commentSortMode {
	if cs == nil || a.liveCount.sorts == nil {
		return commentSortRecommend
	}
	st := a.liveCount.sorts[commentSortKey(cs)]
	if st == nil || st.accountGen != a.accountGen {
		return commentSortRecommend
	}
	return normalizeCommentSortMode(st.mode)
}

func (a *app) commentSortIndex(cs *commentState) int {
	mode := a.commentSortMode(cs)
	for i, item := range commentSortModes {
		if item.mode == mode {
			return i
		}
	}
	return 0
}

func (a *app) commentSortActive(cs *commentState) bool {
	if !a.commentSortSupported(cs) || a.liveCount.sorts == nil {
		return false
	}
	st := a.liveCount.sorts[commentSortKey(cs)]
	return st != nil && st.accountGen == a.accountGen
}

// commentSortBar renders the 推荐 / 最热 / 最新 segmented control when the
// thread's source supports Extras.SortedComments, otherwise falls back cleanly
// to Cloudy's existing 精彩 / 最新 switcher.
func (a *app) commentSortBar(cs *commentState) {
	if cs == nil {
		return
	}
	if !a.commentSortSupported(cs) {
		when(cs.choosable, func() {
			views := ui.Box().Style(s.Margin(0, 6, 0, 0))
			a.enters(views, came{fade: true}, motionFade)
			views.Children(func() {
				a.segmented(func() int {
					if cs.showsNewest() {
						return 1
					}
					return 0
				}, func(i int) { cs.showNewest(i == 1) }, commentViews...)
			})
		})
		return
	}
	labels := make([]string, len(commentSortModes))
	for i, m := range commentSortModes {
		labels[i] = m.label
	}
	views := ui.Box().Style(s.Margin(0, 6, 0, 0))
	a.enters(views, came{fade: true}, motionFade)
	views.Children(func() {
		a.segmented(func() int { return a.commentSortIndex(cs) }, func(i int) {
			if i < 0 || i >= len(commentSortModes) {
				return
			}
			next := commentSortModes[i].mode
			if next == a.commentSortMode(cs) && a.commentSortActive(cs) {
				return
			}
			a.loadSortedComments(cs, next, false)
		}, labels...)
	})
}

// loadMoreComments continues pagination using Extras.SortedComments when a
// sorted mode is active, or falls back to Cloudy's default loadComments.
func (a *app) loadMoreComments(cs *commentState) {
	if a.commentSortActive(cs) {
		a.loadSortedComments(cs, a.commentSortMode(cs), cs.loaded)
		return
	}
	a.loadComments(cs)
}

// loadSortedComments fetches sorted comments for cs. When Extras is absent, it
// gracefully delegates to the default loadComments flow.
func (a *app) loadSortedComments(cs *commentState, mode commentSortMode, more bool) {
	if cs == nil || cs.thread == "" || !installedSource(cs.source) {
		return
	}
	if !a.commentSortSupported(cs) {
		a.loadComments(cs)
		return
	}
	mode = normalizeCommentSortMode(mode)
	st := a.ensureSortedState(cs)
	reset := !more || st.mode != mode
	if !reset && (cs.loading || (cs.loaded && !cs.more)) {
		return
	}
	if reset {
		st.gen++
		st.mode = mode
		st.pageNo = 0
		st.cursor = ""
		cs.latest = nil
		cs.hot = nil
		cs.next = 0
		cs.more = false
		cs.loaded = false
		cs.err = ""
		cs.newest = true
		cs.swapped = true
		if cs.scroll != nil {
			cs.scroll.ScrollTo(0, 0, motionPage)
		}
		if cs.scrollNew != nil {
			cs.scrollNew.ScrollTo(0, 0, motionPage)
		}
	}
	reqGen := st.gen
	nextPage := st.pageNo + 1
	cursor := st.cursor
	source, thread, accountGen := cs.source, cs.thread, a.accountGen
	cs.loading, cs.err = true, ""
	go func() {
		page, err := fetchSortedComments(source, thread, string(mode), nextPage, commentPage, cursor)
		a.post(func() {
			if cs.thread != thread || cs.source != source || a.accountGen != accountGen {
				return
			}
			cur := a.liveCount.sorts[commentSortKey(cs)]
			if cur == nil || cur.gen != reqGen || cur.mode != mode {
				return
			}
			cs.loading = false
			if err != nil || page == nil {
				if !more {
					delete(a.liveCount.sorts, commentSortKey(cs))
					cs.newest = false
					a.loadComments(cs)
					return
				}
				cs.err = "评论加载失败"
				return
			}
			seen := make(map[string]bool, len(cs.latest))
			for _, cm := range cs.latest {
				seen[cm.ID] = true
			}
			for _, cm := range page.Comments {
				if !seen[cm.ID] {
					seen[cm.ID] = true
					cs.latest = append(cs.latest, cm)
				}
			}
			cur.pageNo = nextPage
			cur.cursor = page.Cursor
			cs.loaded = true
			cs.newest = true
			cs.next = len(cs.latest)
			if page.Total > 0 {
				cs.total = page.Total
			} else if cs.total < len(cs.latest) {
				cs.total = len(cs.latest)
			}
			cs.more = page.More && len(page.Comments) > 0
		})
	}()
}

// formatListeningCount renders a safe, concise "X 人正在听" label, or "" when
// the count is zero or unavailable.
func formatListeningCount(lc *music.ListeningCount) string {
	if lc == nil || lc.Count <= 0 {
		return ""
	}
	text := strings.TrimSpace(lc.Text)
	if text != "" {
		if strings.Contains(text, "听") {
			return text
		}
		return text + " 人正在听"
	}
	return fmt.Sprintf("%s 人正在听", count(lc.Count))
}

func (a *app) pruneListeningCounts() {
	if len(a.liveCount.entries) < listeningCountMax {
		return
	}
	var oldestKey music.TrackKey
	var oldestAt time.Time
	found := false
	for k, entry := range a.liveCount.entries {
		if entry.loading {
			continue
		}
		if !found || entry.fetchedAt.Before(oldestAt) {
			oldestKey, oldestAt, found = k, entry.fetchedAt, true
		}
	}
	if found {
		delete(a.liveCount.entries, oldestKey)
	}
}

// ensureListeningCount fetches and TTL-caches the real-time listener count for
// tr when its source supports Extras.ListeningCount.
func (a *app) ensureListeningCount(tr music.Track) {
	ref := tr.Ref()
	if ref.IsZero() || tr.LocalPath != "" || tr.IsEpisode() {
		return
	}
	if sourceExtensions(ref).Extras == nil {
		return
	}
	if a.liveCount.entries == nil {
		a.liveCount.entries = map[music.TrackKey]*liveCountEntry{}
	}
	key := tr.Key()
	if entry := a.liveCount.entries[key]; entry != nil {
		if entry.loading {
			return
		}
		ttl := listeningCountErrTTL
		if entry.count > 0 {
			ttl = listeningCountTTL
		}
		if !entry.fetchedAt.IsZero() && time.Since(entry.fetchedAt) < ttl {
			return
		}
	}
	a.pruneListeningCounts()
	entry := &liveCountEntry{loading: true}
	a.liveCount.entries[key] = entry
	source, id, gen := tr.Source, tr.ID, a.accountGen
	go func() {
		lc, err := fetchListeningCount(source, id)
		a.post(func() {
			if a.accountGen != gen || a.liveCount.entries[key] != entry {
				return
			}
			entry.loading = false
			entry.fetchedAt = time.Now()
			if err != nil || lc == nil || lc.Count <= 0 {
				entry.count = 0
				entry.text = ""
				return
			}
			entry.count = lc.Count
			entry.text = formatListeningCount(lc)
		})
	}()
}

// listeningCountText returns the cached "X 人正在听" badge text for tr, or ""
// when unavailable or count <= 0.
func (a *app) listeningCountText(tr music.Track) string {
	ref := tr.Ref()
	if ref.IsZero() || tr.LocalPath != "" || tr.IsEpisode() || a.liveCount.entries == nil {
		return ""
	}
	entry := a.liveCount.entries[tr.Key()]
	if entry == nil || entry.count <= 0 {
		return ""
	}
	return entry.text
}

// listeningCountBadge renders the compact "X 人正在听" pill in Now Playing
// beside the quality badge when a live listener count is available.
func (a *app) listeningCountBadge(tr func() *music.Track, accent func() s.Color) {
	by(func() string {
		cur := tr()
		if cur == nil {
			return ""
		}
		a.ensureListeningCount(*cur)
		return a.listeningCountText(*cur)
	}, func(label string) {
		if label == "" {
			return
		}
		ui.Box().Style(s.Height(16), s.PaddingX(6), s.Radius(4), centered, s.Background(white.Alpha(0.1))).
			Label("正在听：" + label).
			Children(func() {
				ui.Text(label).Style(s.FontSize(10.5), s.FontWeight(600), s.SingleLine(true),
					s.TextColor(func() s.Color { return accent().Mix(white, 0.55).Alpha(0.85) }))
			})
	})
}
