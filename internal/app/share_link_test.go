package app

import (
	"context"
	"errors"
	"testing"

	"github.com/nya-owo/cloudy/internal/music"
)

func TestParseLocalShareLinkAndLooksLike(t *testing.T) {
	cases := []struct {
		name     string
		raw      string
		wantKind string
		wantID   string
		wantURL  string
		wantLook bool
	}{
		{
			name:     "song hash route",
			raw:      "https://music.163.com/#/song?id=186016",
			wantKind: music.LinkTrack,
			wantID:   "186016",
			wantURL:  "https://music.163.com/#/song?id=186016",
			wantLook: true,
		},
		{
			name:     "song embedded in prose",
			raw:      "分享周杰伦的单曲《晴天》 https://y.music.163.com/m/song?id=186016&userid=12345 (@网易云音乐)",
			wantKind: music.LinkTrack,
			wantID:   "186016",
			wantURL:  "https://music.163.com/#/song?id=186016",
			wantLook: true,
		},
		{
			name:     "playlist hash route",
			raw:      "https://music.163.com/#/playlist?id=3778678",
			wantKind: music.LinkPlaylist,
			wantID:   "3778678",
			wantURL:  "https://music.163.com/#/playlist?id=3778678",
			wantLook: true,
		},
		{
			name:     "playlist path route with trailing punctuation",
			raw:      "听听这个歌单（https://music.163.com/playlist/3778678/）",
			wantKind: music.LinkPlaylist,
			wantID:   "3778678",
			wantURL:  "https://music.163.com/#/playlist?id=3778678",
			wantLook: true,
		},
		{
			name:     "mobile playlist path with creator suffix",
			raw:      "https://music.163.com/m/playlist/3778678/12345",
			wantKind: music.LinkPlaylist,
			wantID:   "3778678",
			wantURL:  "https://music.163.com/#/playlist?id=3778678",
			wantLook: true,
		},
		{
			name:     "discover toplist as playlist",
			raw:      "https://music.163.com/#/discover/toplist?id=19723756",
			wantKind: music.LinkPlaylist,
			wantID:   "19723756",
			wantURL:  "https://music.163.com/#/playlist?id=19723756",
			wantLook: true,
		},
		{
			name:     "album hash route",
			raw:      "https://music.163.com/#/album?id=18907",
			wantKind: music.LinkAlbum,
			wantID:   "18907",
			wantURL:  "https://music.163.com/#/album?id=18907",
			wantLook: true,
		},
		{
			name:     "artist hash route",
			raw:      "https://music.163.com/#/artist?id=6452",
			wantKind: music.LinkArtist,
			wantID:   "6452",
			wantURL:  "https://music.163.com/#/artist?id=6452",
			wantLook: true,
		},
		{
			name:     "djradio show route",
			raw:      "https://music.163.com/#/djradio?id=9654321",
			wantKind: music.LinkShow,
			wantID:   "9654321",
			wantURL:  "https://music.163.com/#/djradio?id=9654321",
			wantLook: true,
		},
		{
			name:     "program episode route",
			raw:      "https://music.163.com/#/program?id=2525252",
			wantKind: music.LinkEpisode,
			wantID:   "2525252",
			wantURL:  "https://music.163.com/#/program?id=2525252",
			wantLook: true,
		},
		{
			name:     "user home route",
			raw:      "https://music.163.com/#/user/home?id=1234567",
			wantKind: music.LinkUser,
			wantID:   "1234567",
			wantURL:  "https://music.163.com/#/user/home?id=1234567",
			wantLook: true,
		},
		{
			name:     "bare host without scheme",
			raw:      "music.163.com/song?id=42",
			wantKind: music.LinkTrack,
			wantID:   "42",
			wantURL:  "https://music.163.com/#/song?id=42",
			wantLook: true,
		},
		{
			name:     "glued prose around url",
			raw:      "推荐这首https://music.163.com/#/song?id=999好听",
			wantKind: music.LinkTrack,
			wantID:   "999",
			wantURL:  "https://music.163.com/#/song?id=999",
			wantLook: true,
		},
		{
			name:     "short link detected but not locally parsed",
			raw:      "分享歌单 https://163cn.tv/AbCdEf (@网易云音乐)",
			wantLook: true,
		},
		{
			name:     "ordinary search query",
			raw:      "晴天 周杰伦",
			wantLook: false,
		},
		{
			name:     "reject spoofed host suffix",
			raw:      "https://music.163.com.evil.example/#/song?id=186016",
			wantLook: false,
		},
		{
			name:     "reject spoofed short host",
			raw:      "https://evil-163cn.tv/AbCdEf",
			wantLook: false,
		},
		{
			name:     "reject userinfo spoofing",
			raw:      "https://music.163.com@evil.example/#/song?id=186016",
			wantLook: false,
		},
		{
			name:     "reject javascript scheme",
			raw:      "javascript:alert(1)//music.163.com/song?id=186016",
			wantLook: false,
		},
		{
			name:     "reject non-digit id",
			raw:      "https://music.163.com/#/song?id=186abc",
			wantLook: false,
		},
		{
			name:     "reject traversal id",
			raw:      "https://music.163.com/playlist/../../etc/passwd",
			wantLook: false,
		},
		{
			name:     "reject zero id",
			raw:      "https://music.163.com/#/album?id=0",
			wantLook: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := looksLikeShareLink(tc.raw); got != tc.wantLook {
				t.Fatalf("looksLikeShareLink(%q) = %v, want %v", tc.raw, got, tc.wantLook)
			}
			got := parseLocalShareLink(tc.raw)
			if tc.wantKind == "" {
				if got != nil {
					t.Fatalf("parseLocalShareLink(%q) = %+v, want nil", tc.raw, got)
				}
				return
			}
			if got == nil {
				t.Fatalf("parseLocalShareLink(%q) = nil, want %s/%s", tc.raw, tc.wantKind, tc.wantID)
			}
			if got.Kind != tc.wantKind || got.ID != tc.wantID || got.URL != tc.wantURL {
				t.Fatalf("parseLocalShareLink(%q) = %+v, want {%s %s %s}", tc.raw, got, tc.wantKind, tc.wantID, tc.wantURL)
			}
		})
	}
}

func TestValidateResolvedLinkRejectsUnsafe(t *testing.T) {
	if got := validateResolvedLink(music.NetEase, &music.ResolvedLink{Kind: "video", ID: "123"}); got != nil {
		t.Fatalf("expected invalid kind rejected, got %+v", got)
	}
	if got := validateResolvedLink(music.NetEase, &music.ResolvedLink{Kind: music.LinkTrack, ID: "123/456"}); got != nil {
		t.Fatalf("expected non-digit netease id rejected, got %+v", got)
	}
	if got := validateResolvedLink(music.NetEase, &music.ResolvedLink{Kind: music.LinkPlaylist, ID: "3778678", URL: "javascript:alert(1)"}); got == nil || got.URL != "https://music.163.com/#/playlist?id=3778678" {
		t.Fatalf("expected canonical netease URL, got %+v", got)
	}
	if got := validateResolvedLink("other", &music.ResolvedLink{Kind: music.LinkTrack, ID: "abc_1", URL: "javascript:alert(1)"}); got == nil || got.URL != "" {
		t.Fatalf("expected unsafe URL stripped for non-netease source, got %+v", got)
	}
}

type fakeShareSource struct {
	music.Source
	id  string
	ext *music.Ext
}

func (f fakeShareSource) Info() music.Info { return music.Info{ID: f.id, Name: f.id} }
func (f fakeShareSource) Ext() *music.Ext  { return f.ext }

type fakeShareExtras struct{ music.Extras }

func TestShareLinkNetEaseForkSource(t *testing.T) {
	if !isNetEaseSource(music.NetEase) || !isNetEaseSource("netease-aidj") {
		t.Fatal("expected netease and netease-aidj to be recognized as NetEase sources")
	}
	if isNetEaseSource("qq") || isNetEaseSource("neteasex") {
		t.Fatal("unexpected non-NetEase source matched")
	}
	if got := validateResolvedLink("netease-aidj", &music.ResolvedLink{Kind: music.LinkTrack, ID: "123abc"}); got != nil {
		t.Fatalf("expected non-digit id rejected for netease-aidj, got %+v", got)
	}
	if got := validateResolvedLink("netease-aidj", &music.ResolvedLink{Kind: music.LinkPlaylist, ID: "3778678", URL: "javascript:alert(1)"}); got == nil || got.URL != "https://music.163.com/#/playlist?id=3778678" {
		t.Fatalf("expected canonical URL for netease-aidj, got %+v", got)
	}

	freshMain(t)
	aidjID := "netease-aidj"
	withSources(t,
		fakeShareSource{id: music.NetEase, ext: &music.Ext{Extras: fakeShareExtras{}}},
		fakeShareSource{id: aidjID, ext: &music.Ext{Extras: fakeShareExtras{}}},
	)
	mainSource.Store(&aidjID)

	if got := shareLocalSource(); got != aidjID {
		t.Fatalf("shareLocalSource() = %q, want %q", got, aidjID)
	}
	if got := shareResolveSource(); got != aidjID {
		t.Fatalf("shareResolveSource() = %q, want %q", got, aidjID)
	}
}

func TestTryOpenShareLinkLocalAndShort(t *testing.T) {
	a := newTestApp()
	a.postHook = func(fn func()) { fn() }

	if a.tryOpenShareLink("晴天 周杰伦") {
		t.Fatal("ordinary query should not be intercepted")
	}

	if !a.tryOpenShareLink("https://music.163.com/#/playlist?id=3778678") {
		t.Fatal("playlist link should be intercepted")
	}
	if a.route.page != pagePlaylist || a.route.ref.ID != "3778678" {
		t.Fatalf("unexpected route after playlist link: %+v", a.route)
	}

	if !a.tryOpenShareLink("https://music.163.com/#/album?id=18907") || a.route.page != pageAlbum || a.route.ref.ID != "18907" {
		t.Fatalf("unexpected route after album link: %+v", a.route)
	}
	if !a.tryOpenShareLink("https://music.163.com/#/artist?id=6452") || a.route.page != pageArtist || a.route.ref.ID != "6452" {
		t.Fatalf("unexpected route after artist link: %+v", a.route)
	}
	if !a.tryOpenShareLink("https://music.163.com/#/djradio?id=9654321") || a.route.page != pagePodcast || a.route.ref.ID != "9654321" {
		t.Fatalf("unexpected route after show link: %+v", a.route)
	}
	if !a.tryOpenShareLink("https://music.163.com/#/user/home?id=1234567") || a.route.page != pageUser || a.route.ref.ID != "1234567" {
		t.Fatalf("unexpected route after user link: %+v", a.route)
	}

	// Short link falls back to Extras.ResolveLink via resolveShareLink.
	origResolve := resolveShareLink
	origDetails := shareTrackDetails
	defer func() {
		resolveShareLink = origResolve
		shareTrackDetails = origDetails
	}()
	resolveShareLink = func(source, text string) (*music.ResolvedLink, error) {
		return &music.ResolvedLink{Kind: music.LinkAlbum, ID: "777", URL: "https://music.163.com/#/album?id=777"}, nil
	}
	// Fake source with Extras for shareResolveSource check is bypassed only if not registered,
	// so verify the unsupported branch cleanly first:
	if !a.tryOpenShareLink("https://163cn.tv/NoExtras") {
		t.Fatal("short link should still be intercepted when unsupported")
	}
	if a.toast == "" {
		t.Fatal("expected clear toast when short link resolver unavailable")
	}

	// Verify openResolvedLink handles track lookup failure gracefully.
	detailsDone := make(chan struct{}, 1)
	shareTrackDetails = func(source string, ids []string) ([]music.Track, error) {
		return nil, errors.New("boom")
	}
	a.postHook = func(fn func()) {
		fn()
		if a.toast != "" {
			select {
			case detailsDone <- struct{}{}:
			default:
			}
		}
	}
	a.toast = ""
	a.openResolvedLink(music.NetEase, &music.ResolvedLink{Kind: music.LinkTrack, ID: "186016"})
	<-detailsDone
	if a.toast != "没能找到这首歌曲" {
		t.Fatalf("expected toast on failed track lookup, got %q", a.toast)
	}
	a.postHook = func(fn func()) { fn() }

	// Verify openResolvedLink finds a cached podcast episode if already loaded.
	showRef := music.Ref{Source: music.NetEase, ID: "900"}
	a.podcasts[showRef] = &podcastData{
		show: &music.Show{ID: "900"},
		episodes: []music.Track{
			{ID: "audio-1", Source: music.NetEase, EpisodeID: "555", Name: "EP1"},
		},
	}
	a.openResolvedLink(music.NetEase, &music.ResolvedLink{Kind: music.LinkEpisode, ID: "555"})
	if a.route.page != pagePodcast || a.route.ref != showRef {
		t.Fatalf("expected cached episode to open show page, got %+v", a.route)
	}

	_ = context.Background
}
