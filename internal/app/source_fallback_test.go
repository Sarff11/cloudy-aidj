package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/testmusic"
)

type multiTestSource struct {
	testmusic.Source
	info      music.Info
	searchFn  func(ctx context.Context, q string, kind music.SearchKind, limit, offset int) (*music.SearchResult, error)
	streamFn  func(ctx context.Context, id, quality string) (*music.Stream, error)
	searchCnt atomic.Int32
	streamCnt atomic.Int32
}

func (s *multiTestSource) Info() music.Info { return s.info }
func (s *multiTestSource) Can(what string) bool {
	return what == "search" || what == "stream"
}
func (s *multiTestSource) Search(ctx context.Context, q string, kind music.SearchKind, limit, offset int) (*music.SearchResult, error) {
	s.searchCnt.Add(1)
	if s.searchFn != nil {
		return s.searchFn(ctx, q, kind, limit, offset)
	}
	return &music.SearchResult{}, nil
}
func (s *multiTestSource) Stream(ctx context.Context, id, quality string) (*music.Stream, error) {
	s.streamCnt.Add(1)
	if s.streamFn != nil {
		return s.streamFn(ctx, id, quality)
	}
	return nil, music.ErrUnavailable
}

func TestSearchPageSourceSwitcher(t *testing.T) {
	ne := &multiTestSource{
		info: music.Info{ID: music.NetEase, Name: "网易云音乐"},
		searchFn: func(_ context.Context, q string, _ music.SearchKind, _, _ int) (*music.SearchResult, error) {
			return &music.SearchResult{
				Tracks: []music.Track{{ID: "ne-1", Name: q + " (网易云)", Unavailable: true, TakenDown: true}},
				Total:  1,
			}, nil
		},
	}
	qq := &multiTestSource{
		info: music.Info{ID: "qq", Name: "QQ 音乐"},
		searchFn: func(_ context.Context, q string, _ music.SearchKind, _, _ int) (*music.SearchResult, error) {
			return &music.SearchResult{
				Tracks: []music.Track{{ID: "qq-1", Name: q + " (QQ)"}},
				Total:  1,
			}, nil
		},
	}

	// Single source: no source switcher shown.
	withSources(t, ne)
	a := newTestApp()
	a.settings = defaultSettings()
	rMain := route{page: pageSearch, query: "花海", kind: music.SearchTracks}
	a.searches[rMain] = &searchData{
		res:  music.SearchResult{Tracks: []music.Track{{Source: music.NetEase, ID: "ne-1", Name: "花海"}}, Total: 1},
		page: paged{loaded: true},
	}
	a.route = rMain
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	if _, ok := tt.Find("搜索音源"); ok {
		t.Fatal("single source unexpectedly showed 搜索音源 switcher")
	}

	// Two search sources: switcher appears and routes search to QQ, then back to NetEase.
	sources.Set(qq)
	rQQ := route{page: pageSearch, ref: music.Ref{Source: "qq"}, query: "花海", kind: music.SearchTracks}
	a.searches[rQQ] = &searchData{
		res:  music.SearchResult{Tracks: []music.Track{{Source: "qq", ID: "qq-1", Name: "花海 (QQ)"}}, Total: 1},
		page: paged{loaded: true},
	}
	a.redraw()
	settle(tt)
	if _, ok := tt.Find("搜索音源"); !ok {
		t.Fatalf("expected 搜索音源 switcher with 2 sources, texts: %q", tt.Texts())
	}
	if err := tt.Click("QQ 音乐"); err != nil {
		t.Fatalf("click QQ 音乐: %v", err)
	}
	settle(tt)
	if a.route != rQQ {
		t.Fatalf("route = %+v, want %+v", a.route, rQQ)
	}
	if !tt.HasText("花海 (QQ)") {
		t.Fatalf("QQ results not shown: %q", tt.Texts())
	}
	if !slices.ContainsFunc(tt.Texts(), func(s string) bool { return strings.Contains(s, "搜索 · QQ 音乐") }) {
		t.Fatalf("expected QQ source subtitle, texts: %q", tt.Texts())
	}

	// New search while on QQ stays on QQ; after removing QQ, falls back to NetEase.
	a.search("晴天")
	if a.route.ref.Source != "qq" || a.route.query != "晴天" {
		t.Fatalf("follow-up search route = %+v", a.route)
	}
	sources.Remove("qq")
	a.search("夜曲")
	if a.route.ref.Source != "" || a.route.query != "夜曲" {
		t.Fatalf("after removing qq, search route = %+v", a.route)
	}
}

func TestGreySongFallbackPlayAndCache(t *testing.T) {
	ne := &multiTestSource{
		info: music.Info{ID: music.NetEase, Name: "网易云音乐"},
	}
	var gotQuality string
	var gotExtra string
	qq := &multiTestSource{
		info: music.Info{
			ID:   "qq",
			Name: "QQ 音乐",
			Qualities: []music.Quality{
				{ID: "standard", Label: "标准"},
				{ID: "exhigh", Label: "HQ"},
				{ID: "lossless", Label: "无损"},
			},
		},
		searchFn: func(_ context.Context, _ string, _ music.SearchKind, _, _ int) (*music.SearchResult, error) {
			return &music.SearchResult{
				Tracks: []music.Track{
					{
						ID:       "decoy-cover",
						Name:     "花海 (翻唱)",
						Artists:  []music.Artist{{Name: "路人"}},
						Duration: 264000,
					},
					{
						ID:       "decoy-short",
						Name:     "花海",
						Artists:  []music.Artist{{Name: "周杰伦"}},
						Duration: 60000, // ringtone, >15s off
					},
					{
						ID:       "003cI52o4daJJL",
						Name:     "花海",
						Artists:  []music.Artist{{Name: "周杰伦"}},
						Duration: 265000,
						Extra:    json.RawMessage(`{"mediaMid":"M003"}`),
					},
				},
			}, nil
		},
		streamFn: func(ctx context.Context, id, quality string) (*music.Stream, error) {
			gotQuality = quality
			if ex := music.ExtrasOf(ctx, id); len(ex) > 0 {
				gotExtra = string(ex[id])
			}
			if id != "003cI52o4daJJL" {
				return nil, music.ErrUnavailable
			}
			return &music.Stream{URL: "https://qq.test/huahai.flac", Type: "flac", Quality: quality}, nil
		},
	}

	withSources(t, ne, qq)
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.SourceQuality = map[string]string{"qq": "lossless"}
	a.useSourceFallback()
	posted := make(chan func(), 4)
	a.postHook = func(fn func()) { posted <- fn }

	grey := music.Track{
		Source:      music.NetEase,
		ID:          "185668",
		Name:        "花海",
		Artists:     []music.Artist{{Name: "周杰伦"}},
		Duration:    264000,
		Unavailable: true,
		TakenDown:   true,
	}
	played := make(chan music.Track, 1)
	a.playGrey([]music.Track{grey}, 0, func(tr music.Track) { played <- tr })

	select {
	case fn := <-posted:
		fn()
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for fallback callback")
	}
	select {
	case tr := <-played:
		if tr.Ref() != grey.Ref() {
			t.Fatalf("played = %+v, want %+v", tr.Ref(), grey.Ref())
		}
	default:
		t.Fatalf("grey song did not play; toast=%q", a.toast)
	}
	if a.toast != "已通过 QQ 音乐 替代播放" {
		t.Fatalf("toast = %q", a.toast)
	}
	if gotQuality != "lossless" {
		t.Fatalf("fallback quality = %q, want lossless", gotQuality)
	}
	if gotExtra != `{"mediaMid":"M003"}` {
		t.Fatalf("fallback extra = %q", gotExtra)
	}
	if qq.streamCnt.Load() != 1 {
		t.Fatalf("stream calls = %d, want 1", qq.streamCnt.Load())
	}

	// Player immediately consumes prefetched stream with zero extra API calls.
	st, srcID, trackID, err := a.resolveFallbackStream(t.Context(), grey, false)
	if err != nil || st == nil || srcID != "qq" || trackID != "003cI52o4daJJL" {
		t.Fatalf("prefetch consume: st=%+v src=%q id=%q err=%v", st, srcID, trackID, err)
	}
	if qq.streamCnt.Load() != 1 {
		t.Fatalf("prefetch was not reused; stream calls = %d", qq.streamCnt.Load())
	}

	// Turning SourceFallback off disables fallback cleanly.
	a.settings.SourceFallback = false
	a.syncFallbackConfig()
	a.toast = ""
	a.playGrey([]music.Track{grey}, 0, func(music.Track) { t.Fatal("played while SourceFallback off") })
	if a.toast != "这首歌暂无版权" {
		t.Fatalf("toast with fallback off = %q", a.toast)
	}
}

func TestGreySongFallbackSurfacesSourceReason(t *testing.T) {
	ne := &multiTestSource{info: music.Info{ID: music.NetEase, Name: "网易云音乐"}}
	qq := &multiTestSource{
		info: music.Info{ID: "qq", Name: "QQ 音乐"},
		searchFn: func(_ context.Context, _ string, _ music.SearchKind, _, _ int) (*music.SearchResult, error) {
			return &music.SearchResult{
				Tracks: []music.Track{{
					ID:       "vip-1",
					Name:     "晴天",
					Artists:  []music.Artist{{Name: "周杰伦"}},
					Duration: 269000,
				}},
			}, nil
		},
		streamFn: func(context.Context, string, string) (*music.Stream, error) {
			return nil, music.Fail(music.ErrUnavailable, "需要绿钻才能播放")
		},
	}
	withSources(t, ne, qq)
	a := newTestApp()
	a.settings = defaultSettings()
	a.useSourceFallback()
	posted := make(chan func(), 4)
	a.postHook = func(fn func()) { posted <- fn }

	grey := music.Track{
		Source:      music.NetEase,
		ID:          "186016",
		Name:        "晴天",
		Artists:     []music.Artist{{Name: "周杰伦"}},
		Duration:    269000,
		Unavailable: true,
		TakenDown:   true,
	}
	a.playGrey([]music.Track{grey}, 0, func(music.Track) { t.Fatal("should not play locked fallback") })
	select {
	case fn := <-posted:
		fn()
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for fallback failure callback")
	}
	if a.toast != "这首歌暂无版权；QQ 音乐：需要绿钻才能播放" {
		t.Fatalf("toast = %q", a.toast)
	}
}

func TestSourceFallbackSettingsToggle(t *testing.T) {
	ne := &multiTestSource{info: music.Info{ID: music.NetEase, Name: "网易云音乐"}}
	withSources(t, ne)
	a := newTestApp()
	a.settings = defaultSettings()
	a.useSourceFallback()
	tt := ui.NewTester(a.view, 1200, 1400)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	a.openSettings()
	a.settingsView.tab = settingsPlayback
	a.redraw()
	settle(tt)
	if !tt.HasText("灰歌自动换源播放") {
		t.Fatalf("expected 灰歌自动换源播放 setting row, texts: %q", tt.Texts())
	}
	if err := tt.Click("灰歌自动换源播放"); err != nil {
		t.Fatalf("toggle 灰歌自动换源播放: %v", err)
	}
	settle(tt)
	if a.settings.SourceFallback || a.fallback.enabled.Load() {
		t.Fatalf("expected SourceFallback off after toggle: setting=%v atomic=%v", a.settings.SourceFallback, a.fallback.enabled.Load())
	}
}

