package app

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// What the home page showed one listener does not come back for the next:
// not from a load still on its way, nor where the next load fails (#143).
func TestHomeOfEarlierLogin(t *testing.T) {
	old := fetchHome
	defer func() { fetchHome = old }()
	fetchHome = func(bool) homeReply { return homeReply{err: errors.New("offline")} }

	reply := func(id int64) homeReply {
		return homeReply{
			charts: []music.Playlist{{ID: "1"}},
			rec:    []music.Playlist{{ID: fmt.Sprint(id)}},
			daily:  []music.Track{{Source: accountSource(), ID: fmt.Sprint(id)}},
		}
	}
	a := newTestApp()
	a.loadHome()
	a.homeAnswered(a.homeGen, time.Now(), reply(100))
	if len(a.daily) != 1 || a.homeLoading {
		t.Fatal("the home page did not load")
	}

	a.loadHome()
	late := a.homeGen
	a.signedIn(nil)
	if len(a.daily) != 0 || len(a.recPlaylists) != 0 {
		t.Fatal("the earlier login's songs still show")
	}
	a.homeAnswered(late, time.Now(), reply(100))
	if len(a.daily) != 0 || len(a.recPlaylists) != 0 {
		t.Fatal("a late reply brought the earlier login's songs back")
	}
	if !a.homeLoading {
		t.Fatal("a late reply ended the load of the next login")
	}
	a.homeAnswered(a.homeGen, time.Now(), homeReply{err: errors.New("offline")})
	if len(a.daily) != 0 || a.homeLoading {
		t.Fatal("a load that failed left the earlier login's songs, or goes on")
	}

	a.homeAnswered(a.homeGen, time.Now(), reply(200))
	if len(a.daily) != 1 || a.daily[0].ID != "200" {
		t.Fatalf("daily %+v", a.daily)
	}
}

// What does not come of the home page leaves what shows as it was, and is
// asked for again after a while, longer each time.
func TestHomePartsAskedAgain(t *testing.T) {
	old := fetchHome
	defer func() { fetchHome = old }()
	asked := make(chan struct{}, 5)
	fetchHome = func(bool) homeReply { asked <- struct{}{}; return homeReply{err: errors.New("offline")} }
	a := newTestApp()
	a.daily = []music.Track{{ID: "1"}}
	a.recPlaylists = []music.Playlist{{ID: "1"}}
	off := errors.New("timeout")
	short := homeReply{featured: []music.Playlist{{ID: "2"}}, charts: []music.Playlist{{ID: "3"}}, dailyErr: off, rec: []music.Playlist{{ID: "4"}}}
	a.homeAnswered(a.homeGen, time.Now(), short)
	if len(a.daily) != 1 || a.recPlaylists[0].ID != "4" || a.featured[0].ID != "2" {
		t.Fatalf("daily %+v, playlists %+v", a.daily, a.recPlaylists)
	}
	a.freshenHome()
	if a.homeLoading {
		t.Fatal("asked for again at once")
	}
	first := time.Until(a.homeNext)
	a.homeNext = time.Now()
	a.freshenHome()
	wait(t, asked, "the home page")
	if !a.homeLoading {
		t.Fatal("not asked for again")
	}
	a.homeAnswered(a.homeGen, time.Now(), short)
	if next := time.Until(a.homeNext); next < first+20*time.Second {
		t.Fatalf("next in %v, after %v at first", next, first)
	}
	a.homeAnswered(a.homeGen, time.Now(), homeReply{featured: short.featured, daily: []music.Track{{ID: "9"}}, recErr: music.ErrUnsupported})
	if a.homeShort || a.daily[0].ID != "9" || len(a.recPlaylists) != 0 {
		t.Fatalf("all of it came: short %v, daily %+v, playlists %+v", a.homeShort, a.daily, a.recPlaylists)
	}
}

// Styles the account kept are not said to have failed as their songs do.
func TestStylesSavedSongsLater(t *testing.T) {
	a := newTestApp()
	a.style.open, a.style.saving = true, true
	a.stylesSaved(errors.New("refused"), music.StyleSongs{}, nil)
	if !a.style.open || a.style.saveErr == "" || a.style.saving {
		t.Fatalf("refused: %+v", a.style)
	}
	a.style.saveErr = ""
	a.stylesSaved(nil, music.StyleSongs{}, errors.New("timeout"))
	if a.style.open || a.style.saveErr != "" || !a.style.missed || a.homeNext.IsZero() {
		t.Fatalf("kept, no songs yet: %+v", a.style)
	}
	a.stylesSaved(nil, music.StyleSongs{Tracks: []music.Track{{ID: "1"}}}, nil)
	if !a.style.loaded || a.style.missed || len(a.style.songs.Tracks) != 1 {
		t.Fatalf("songs in: %+v", a.style)
	}
}

// A calendar page pulled halfway as the pages change falls back.
func TestDeckPullEndsWithItsPages(t *testing.T) {
	a := newTestApp()
	accentHome(a)
	a.profile = &music.Account{ID: "1", Name: "听众"}
	a.settings.DeckOff = []string{"fm", "radar", "week"}
	a.settings.DeckHints = deckHints
	a.style.songs = music.StyleSongs{Picked: music.StyleCategory{ID: "1000"}, Tracks: []music.Track{namedSong(5, "风格一")}}
	tt := ui.NewTester(a.view, 1500, 760)
	tt.Advance(time.Second)
	r, ok := tt.Find("每日推荐")
	if !ok {
		t.Fatal("no card")
	}
	at := ui.Point{X: r.X + 300, Y: r.Y + 140}
	tt.MoveTo(at)
	tt.Press(at, 0)
	for range 5 {
		at.Y -= 12
		tt.MoveTo(at)
		tt.Advance(16 * time.Millisecond)
	}
	if !a.deck.pulling {
		t.Fatal("not pulled")
	}
	a.style.loaded = true
	a.redraw()
	tt.Frame()
	tt.Release(at)
	a.redraw()
	tt.Advance(3 * time.Second)
	if l := a.deck.lifts[a.deck.front]; a.deck.pulling || l == nil || l.Peek() > 0.01 {
		t.Errorf("pulling %v, the page stands at %v", a.deck.pulling, l.Peek())
	}
}
