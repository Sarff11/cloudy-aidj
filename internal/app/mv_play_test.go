package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/testmusic"
)

type mvStubExtras struct {
	music.Extras
	mvURL func(ctx context.Context, id string) (*music.TrackMV, error)
}

func (e mvStubExtras) MVURL(ctx context.Context, id string) (*music.TrackMV, error) {
	return e.mvURL(ctx, id)
}

type mvStubSource struct {
	testmusic.Source
	ext music.Ext
}

func (s *mvStubSource) Ext() *music.Ext { return &s.ext }

func TestValidateMVURL(t *testing.T) {
	cases := []struct {
		raw  string
		want bool
	}{
		{"https://vodkgeyttp8.vod.126.net/mv.mp4", true},
		{"http://example.com/mv?id=1", true},
		{"HTTPS://EXAMPLE.COM/v.mp4", true},
		{"", false},
		{"   ", false},
		{"javascript:alert(1)", false},
		{"data:text/html,<script>", false},
		{"file:///C:/Windows/System32/cmd.exe", false},
		{"ftp://example.com/mv.mp4", false},
		{"//example.com/mv.mp4", false},
		{"https:///no-host.mp4", false},
		{"http://", false},
		{"https://example.com/mv\r\nX-Inject: 1", false},
		{"https:opaque/path", false},
	}
	for _, tc := range cases {
		got, ok := validateMVURL(tc.raw)
		if ok != tc.want {
			t.Errorf("validateMVURL(%q) ok = %v, want %v (got=%q)", tc.raw, ok, tc.want, got)
		}
	}
}

func TestCanOpenTrackMV(t *testing.T) {
	withSources(t,
		&mvStubSource{Source: testmusic.Source{ID: music.NetEase}, ext: music.Ext{Extras: mvStubExtras{}}},
		&mvStubSource{Source: testmusic.Source{ID: "plain"}, ext: music.Ext{}},
	)
	a := newTestApp()

	if !a.canOpenTrackMV(&music.Track{Source: music.NetEase, ID: "1"}) {
		t.Fatal("expected Extras source track to support MV")
	}
	if a.canOpenTrackMV(nil) ||
		a.canOpenTrackMV(&music.Track{Source: music.NetEase, ID: ""}) ||
		a.canOpenTrackMV(&music.Track{Source: music.Local, ID: "1"}) ||
		a.canOpenTrackMV(&music.Track{Source: music.NetEase, ID: "1", EpisodeID: "ep1"}) ||
		a.canOpenTrackMV(&music.Track{Source: "plain", ID: "1"}) {
		t.Fatal("unexpected canOpenTrackMV=true for unsupported track")
	}
}

func TestOpenTrackMVSuccessMissingErrorAndBlockedScheme(t *testing.T) {
	origFetch := fetchTrackMV
	origOpen := openURL
	defer func() {
		fetchTrackMV = origFetch
		openURL = origOpen
	}()

	var opened string
	openURL = func(u string) error {
		opened = u
		return nil
	}

	var nextMV *music.TrackMV
	var nextErr error
	withSources(t, &mvStubSource{
		Source: testmusic.Source{ID: music.NetEase},
		ext: music.Ext{Extras: mvStubExtras{
			mvURL: func(_ context.Context, id string) (*music.TrackMV, error) {
				if id != "123" {
					t.Errorf("MVURL id = %q, want 123", id)
				}
				return nextMV, nextErr
			},
		}},
	})

	posts := make(chan func(), 4)
	a := newTestApp()
	a.postHook = func(fn func()) { posts <- fn }
	drain := func() {
		t.Helper()
		select {
		case fn := <-posts:
			fn()
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for postHook")
		}
	}
	tr := music.Track{Source: music.NetEase, ID: "123", Name: "Song"}

	// Valid HTTPS MV opens externally.
	nextMV, nextErr = &music.TrackMV{MVID: "9", Title: "Song MV", URL: "https://example.com/9.mp4"}, nil
	a.openTrackMV(tr)
	drain()
	if opened != "https://example.com/9.mp4" {
		t.Fatalf("opened = %q, want https://example.com/9.mp4", opened)
	}

	// Nil MV shows clear no-MV toast and never calls openURL.
	opened = ""
	nextMV, nextErr = nil, nil
	a.openTrackMV(tr)
	drain()
	if opened != "" || a.toast != "这首歌暂时没有 MV" {
		t.Fatalf("opened=%q toast=%q", opened, a.toast)
	}

	// Plugin error shows failure toast and never calls openURL.
	nextMV, nextErr = nil, errors.New("boom")
	a.openTrackMV(tr)
	drain()
	if opened != "" || a.toast != "获取 MV 失败，请稍后再试" {
		t.Fatalf("opened=%q toast=%q", opened, a.toast)
	}

	// Dangerous URL scheme is blocked even if returned directly.
	nextMV, nextErr = &music.TrackMV{MVID: "9", URL: "javascript:alert(1)"}, nil
	a.openTrackMV(tr)
	drain()
	if opened != "" || a.toast != "MV 链接无效，已阻止打开" {
		t.Fatalf("opened=%q toast=%q", opened, a.toast)
	}

	// External open error surfaces friendly toast.
	openURL = func(string) error { return errors.New("no browser") }
	nextMV, nextErr = &music.TrackMV{MVID: "9", URL: "https://example.com/9.mp4"}, nil
	a.openTrackMV(tr)
	drain()
	if a.toast != "无法打开 MV 链接" {
		t.Fatalf("toast = %q, want 无法打开 MV 链接", a.toast)
	}
}
