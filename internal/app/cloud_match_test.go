package app

import (
	"context"
	"errors"
	"testing"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/testmusic"
)

type cloudMatchStubExtras struct {
	music.Extras
	match func(ctx context.Context, fileID, targetID string) error
}

func (e cloudMatchStubExtras) CloudMatch(ctx context.Context, fileID, targetID string) error {
	return e.match(ctx, fileID, targetID)
}

type cloudMatchStubSource struct {
	testmusic.Source
	ext music.Ext
}

func (s *cloudMatchStubSource) Ext() *music.Ext { return &s.ext }

func TestCanCloudMatchAndFileID(t *testing.T) {
	withSources(t,
		&cloudMatchStubSource{Source: testmusic.Source{ID: music.NetEase}, ext: music.Ext{Extras: cloudMatchStubExtras{}}},
		&cloudMatchStubSource{Source: testmusic.Source{ID: "plain"}, ext: music.Ext{}},
	)
	a := newTestApp()
	inDrive := music.Track{Source: music.NetEase, ID: "matched-song-id", Name: "Song"}
	a.cloud.drive = &music.CloudDrive{
		Tracks: []music.Track{inDrive},
		Files:  []music.CloudFile{{ID: "drive-file-99", Size: 1234}},
	}

	if !a.canCloudMatch(&inDrive) {
		t.Fatal("expected drive track to support cloud match")
	}
	fid, ok := a.cloudFileID(&inDrive)
	if !ok || fid != "drive-file-99" {
		t.Fatalf("cloudFileID = (%q, %v), want (\"drive-file-99\", true)", fid, ok)
	}

	badged := music.Track{Source: music.NetEase, ID: "cloud-42", Badges: []string{music.BadgeCloud}}
	if !a.canCloudMatch(&badged) {
		t.Fatal("expected badged cloud track to support cloud match")
	}

	plain := music.Track{Source: "plain", ID: "cloud-1", Badges: []string{music.BadgeCloud}}
	if a.canCloudMatch(&plain) {
		t.Fatal("source without Extras must not support cloud match")
	}

	regular := music.Track{Source: music.NetEase, ID: "not-in-cloud"}
	if a.canCloudMatch(&regular) {
		t.Fatal("non-cloud track must not support cloud match")
	}
}

func TestOpenSearchSubmitAndUnmatchCloudTrack(t *testing.T) {
	origSearch := searchCloudMatchCandidates
	origApply := applyCloudMatch
	origFetchCloud := fetchCloud
	defer func() {
		searchCloudMatchCandidates = origSearch
		applyCloudMatch = origApply
		fetchCloud = origFetchCloud
	}()

	var gotFileID, gotTargetID string
	var gotSource, gotQuery string
	var reloaded bool
	withSources(t, &cloudMatchStubSource{
		Source: testmusic.Source{ID: music.NetEase},
		ext: music.Ext{Extras: cloudMatchStubExtras{
			match: func(_ context.Context, fileID, targetID string) error {
				gotFileID, gotTargetID = fileID, targetID
				return nil
			},
		}},
	})
	searchCloudMatchCandidates = func(source, query string, limit int) ([]music.Track, error) {
		gotSource, gotQuery = source, query
		return []music.Track{{Source: music.NetEase, ID: "official-88", Name: "Official Song"}}, nil
	}
	tr := music.Track{
		Source:  music.NetEase,
		ID:      "orig-song",
		Name:    "My Upload",
		Artists: []music.Artist{{Name: "Artist A"}},
	}
	fetchCloud = func() (*music.CloudDrive, error) {
		reloaded = true
		return &music.CloudDrive{
			Tracks: []music.Track{tr},
			Files:  []music.CloudFile{{ID: "file-77"}},
		}, nil
	}

	posts := make(chan func(), 8)
	a := newTestApp()
	a.profile = &music.Account{ID: "7", Name: "User"}
	a.postHook = func(fn func()) { posts <- fn }
	a.cloud.drive = &music.CloudDrive{
		Tracks: []music.Track{tr},
		Files:  []music.CloudFile{{ID: "file-77"}},
	}

	a.openCloudMatch(tr)
	if !a.cloudMatch.open || a.cloudMatch.fileID != "file-77" {
		t.Fatalf("unexpected cloudMatch state after open: %+v", a.cloudMatch)
	}
	drainPosts(t, posts)
	if gotSource != music.NetEase || gotQuery != "My Upload Artist A" {
		t.Fatalf("search got (%q, %q), want (netease, \"My Upload Artist A\")", gotSource, gotQuery)
	}
	if len(a.cloudMatch.candidates) != 1 || a.cloudMatch.candidates[0].ID != "official-88" {
		t.Fatalf("unexpected candidates: %+v", a.cloudMatch.candidates)
	}

	// Match candidate.
	a.submitCloudMatch("official-88", "Official Song")
	drainPosts(t, posts) // submit completion
	if gotFileID != "file-77" || gotTargetID != "official-88" {
		t.Fatalf("CloudMatch got (%q, %q), want (\"file-77\", \"official-88\")", gotFileID, gotTargetID)
	}
	if a.cloudMatch.open {
		t.Fatal("expected dialog to close after successful match")
	}
	drainPosts(t, posts) // loadCloud(true) completion
	if !reloaded {
		t.Fatal("expected loadCloud(true) after successful match")
	}

	// Unmatch calls targetID = "0".
	reloaded = false
	a.openCloudMatch(tr)
	drainPosts(t, posts)
	a.submitCloudMatch("0", "")
	drainPosts(t, posts)
	if gotFileID != "file-77" || gotTargetID != "0" {
		t.Fatalf("unmatch got (%q, %q), want (\"file-77\", \"0\")", gotFileID, gotTargetID)
	}
	drainPosts(t, posts)
	if !reloaded {
		t.Fatal("expected loadCloud(true) after successful unmatch")
	}
}

func TestCloudMatchFailureKeepsDialogOpen(t *testing.T) {
	origSearch := searchCloudMatchCandidates
	origApply := applyCloudMatch
	defer func() {
		searchCloudMatchCandidates = origSearch
		applyCloudMatch = origApply
	}()

	withSources(t, &cloudMatchStubSource{
		Source: testmusic.Source{ID: music.NetEase},
		ext:    music.Ext{Extras: cloudMatchStubExtras{}},
	})
	searchCloudMatchCandidates = func(string, string, int) ([]music.Track, error) { return nil, nil }
	applyCloudMatch = func(string, string, string) error { return errors.New("denied") }

	posts := make(chan func(), 4)
	a := newTestApp()
	a.profile = &music.Account{ID: "7", Name: "User"}
	a.postHook = func(fn func()) { posts <- fn }
	tr := music.Track{Source: music.NetEase, ID: "1", Name: "Track", Badges: []string{music.BadgeCloud}}
	a.openCloudMatch(tr)
	drainPosts(t, posts)

	a.submitCloudMatch("target-1", "Target")
	drainPosts(t, posts)
	if !a.cloudMatch.open {
		t.Fatal("dialog must remain open after match failure")
	}
	if a.cloudMatch.busy {
		t.Fatal("busy must reset after failure")
	}
	if a.toast == "" {
		t.Fatal("expected failure toast")
	}
}

func TestCloudMatchEmptyQueryDoesNotSearch(t *testing.T) {
	origSearch := searchCloudMatchCandidates
	defer func() { searchCloudMatchCandidates = origSearch }()

	called := false
	searchCloudMatchCandidates = func(string, string, int) ([]music.Track, error) {
		called = true
		return nil, nil
	}
	withSources(t, &cloudMatchStubSource{
		Source: testmusic.Source{ID: music.NetEase},
		ext:    music.Ext{Extras: cloudMatchStubExtras{}},
	})
	a := newTestApp()
	tr := music.Track{Source: music.NetEase, ID: "1", Name: "   ", Badges: []string{music.BadgeCloud}}
	a.openCloudMatch(tr)
	if called {
		t.Fatal("empty query must not trigger candidate search")
	}
	if !a.cloudMatch.open {
		t.Fatal("dialog should still open for empty title")
	}
}
