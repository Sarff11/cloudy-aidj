package app

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
	"github.com/nya-owo/cloudy/internal/testmusic"
)

// The commands the MCP server learns from hello are the ones
// automationAction carries out: a command added to one and not the other
// would be offered and refused, or work unannounced.
func TestAutomationActionsListed(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "automation.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Carried out by the socket itself: the read-only lyrics request
	// and commands that fetch off the main thread.
	handled := []string{"get_lyrics", "play_files", "search", "play_song", "play_playlist"}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "automationAction" {
			continue
		}
		// The cases of its outer switch, not those inside one case.
		for _, s := range fn.Body.List {
			sw, ok := s.(*ast.SwitchStmt)
			if !ok {
				continue
			}
			for _, c := range sw.Body.List {
				for _, e := range c.(*ast.CaseClause).List {
					if lit, ok := e.(*ast.BasicLit); ok {
						name, _ := strconv.Unquote(lit.Value)
						handled = append(handled, name)
					}
				}
			}
		}
	}
	var listed []string
	for _, a := range automationActions {
		if a.About == "" || slices.Contains(listed, a.Name) || a.Sources != nil {
			t.Errorf("%q is listed twice, without a description or with sources fixed", a.Name)
		}
		listed = append(listed, a.Name)
	}
	slices.Sort(handled)
	slices.Sort(listed)
	if !slices.Equal(handled, listed) {
		t.Fatalf("automationAction handles %v\nautomationActions lists %v", handled, listed)
	}
	// What a source needs is said of a command or a page there is.
	for what := range automationNeeds {
		page, isPage := strings.CutPrefix(what, "page:")
		if isPage && !slices.Contains(automationPageNames(), page) || !isPage && !slices.Contains(listed, what) {
			t.Errorf("automationNeeds names %q, which is no command or page", what)
		}
	}
	if !slices.IsSorted(automationCapabilities) {
		t.Errorf("capabilities out of order: %v", automationCapabilities)
	}
}

// Setting the heart twice keeps the same edit, and a refusal restores it for both the player and MCP.
func TestAutomationSetLiked(t *testing.T) {
	old := likeSong
	defer func() { likeSong = old }()
	type call struct {
		id   int64
		like bool
	}
	calls := make(chan call, 2)
	likeSong = func(ref music.Track, like bool) error { id := neteaseNum(ref.ID); calls <- call{id, like}; return nil }
	a := newTestApp()
	a.profile = &music.Account{ID: "1"}
	tr := fixtureTrack(7, music.Track{LocalPath: "matched.mp3"})
	a.pl.Cue([]music.Track{tr})
	for _, like := range []bool{true, false} {
		req := automationRequest{Action: "set_liked", Source: music.NetEase, ID: "7", Enabled: &like}
		for range 2 {
			if err := a.automationAction(req); err != nil {
				t.Fatal(err)
			}
			if s := a.automationState(); !s.CanLike || s.Liked != like || a.isLiked(&tr) != like {
				t.Fatalf("set_liked(%t): can_like=%t, liked=%t, heart=%t", like, s.CanLike, s.Liked, a.isLiked(&tr))
			}
		}
		flushTestLike(a, neteaseNum(tr.ID))
		if got := wait(t, calls, "the heart edit"); got != (call{neteaseNum(tr.ID), like}) {
			t.Fatalf("wrong NetEase request: %+v", got)
		}
		var err error
		if !like {
			err = errors.New("offline")
		}
		a.likeAnswered(a.accountGen, tr.Ref(), like, err)
	}
	if !a.automationState().Liked || !a.isLiked(&tr) || len(a.likeEdits) != 0 {
		t.Fatal("the refused unlike did not restore the heart")
	}
}

// A stale or incomplete request, another source's song of the same ID, a
// missing account or an unmatched file must not edit a heart or open login.
func TestAutomationLikeGuards(t *testing.T) {
	sources.Set(&testmusic.Source{ID: "other"})
	defer sources.Remove("other")
	a := newTestApp()
	req := automationRequest{Action: "set_liked", Source: music.NetEase, ID: "7", Enabled: new(true)}
	reject := func(canLike bool, code string) {
		t.Helper()
		if s := a.automationState(); s.CanLike != canLike || s.Liked {
			t.Fatalf("can_like=%t, liked=%t", s.CanLike, s.Liked)
		}
		err := a.automationAction(req)
		if err == nil || !strings.HasPrefix(err.Error(), code) || a.login.open || len(a.likeEdits) != 0 || len(a.liked) != 0 {
			t.Fatalf("heart request %+v: %v, want %s", req, err, code)
		}
	}
	a.profile = &music.Account{ID: "1"}
	reject(false, "stale_target:")
	a.pl.Cue([]music.Track{fixtureTrack(-7, music.Track{LocalPath: "unknown.mp3"})})
	reject(false, "stale_target:")
	// The same number at another source is another song, and one the app
	// keeps no heart of.
	a.pl.Cue([]music.Track{testmusic.TrackFrom("other", "7")})
	reject(false, "stale_target:")
	req.Source = "other"
	reject(false, "unsupported:")
	req.Source = music.Local
	reject(false, "unsupported:")
	req.Source = music.NetEase
	a.pl.Cue([]music.Track{fixtureSong(8)})
	reject(true, "stale_target:") // song changed since the caller read track.id
	req.ID = "08"
	reject(true, "stale_target:") // another ID, though the same number
	req.ID = ""
	reject(true, "invalid_ref:")
	req.ID, req.Enabled = "8", nil
	reject(true, "invalid_args:")
	req.Enabled = new(true)
	req.Args = map[string]any{"episode_id": 3}
	reject(true, "invalid_args:")
	req.Args = nil
	a.profile = nil
	reject(false, "sign_in:")
}

// An episode is liked as itself, apart from another episode of its audio
// and from the song of that audio.
func TestAutomationLikesTheEpisode(t *testing.T) {
	old := likeProgram
	defer func() { likeProgram = old }()
	calls := make(chan music.Ref, 1)
	likeProgram = func(ref music.Ref, like bool) error { calls <- ref; return nil }
	a := newTestApp()
	a.profile = &music.Account{ID: "1"}
	first, second := testmusic.Episode("s1", "e1", "77"), testmusic.Episode("s1", "e2", "77")
	a.pl.Cue([]music.Track{first, second})
	if s := a.automationState(); !s.CanLike || s.Track.ID != "77" || s.Track.EpisodeID != "e1" {
		t.Fatalf("episode in app_state: %+v", s.Track)
	}
	req := automationRequest{Action: "set_liked", Source: first.Source, ID: "77", Enabled: new(true)}
	for _, other := range []map[string]any{nil, {"episode_id": "e2"}} {
		req.Args = other
		if err := a.automationAction(req); err == nil || !strings.HasPrefix(err.Error(), "stale_target:") || len(a.likedPrograms) != 0 {
			t.Fatalf("liked %v for the current episode: %v", other, err)
		}
	}
	req.Args = map[string]any{"episode_id": "e1"}
	if err := a.automationAction(req); err != nil {
		t.Fatal(err)
	}
	if got := wait(t, calls, "the episode's heart"); got != first.EpisodeRef() {
		t.Fatalf("liked %v", got)
	}
	if !a.automationState().Liked || a.isLiked(&second) {
		t.Fatal("the episode's heart went to the wrong episode")
	}
}

// The mode follows the player in both directions and invalid commands leave it alone.
func TestAutomationPlayMode(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{fixtureSong(7), fixtureSong(8)})
	set := func(mode any) error {
		return a.automationAction(automationRequest{Action: "set_play_mode", Args: map[string]any{"mode": mode}})
	}
	for _, tc := range []struct {
		name string
		mode player.PlayMode
	}{{"shuffle", player.ModeShuffle}, {"order", player.ModeOrder}, {"one", player.ModeOne}, {"loop", player.ModeLoop}} {
		if err := set(tc.name); err != nil {
			t.Fatal(err)
		}
		if s := a.automationState(); a.pl.Mode() != tc.mode || s.PlayMode != tc.name || s.Track.ID != "7" {
			t.Fatalf("set %q: mode=%v, play_mode=%q, track=%v", tc.name, a.pl.Mode(), s.PlayMode, s.Track)
		}
	}
	a.pl.CycleMode()
	for _, invalid := range []any{nil, "", "repeat", 1} {
		if set(invalid) == nil || a.automationState().PlayMode != "one" {
			t.Fatalf("bad mode %v accepted or changed single repeat", invalid)
		}
	}
}
