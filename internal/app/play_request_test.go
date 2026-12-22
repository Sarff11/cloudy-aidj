package app

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/nya-owo/cloudy/internal/music"
)

// missing is a song of the listener's whose file is gone: it queues as any
// other, and nothing is asked of the network.
func missing(t *testing.T, id int64) music.Track {
	return fixtureTrack(id, music.Track{LocalPath: filepath.Join(t.TempDir(), "missing.wav")})
}

func playsNow(a *app) int64 {
	if cur := a.pl.Current(); cur != nil {
		return trackNum(cur)
	}
	return 0
}

// A playlist that loads late does not replace what was chosen since (#122).
func TestLatePlaylistKeepsLaterChoice(t *testing.T) {
	a := newTestApp()
	late := new(fixtureList(music.Playlist{ID: "7", Tracks: []music.Track{missing(t, -10)}}))
	a.loadingPl[neteaseRef(7)], a.loadingPl[neteaseRef(8)] = true, true

	// A song, a song in the queue, and another playlist each go before it.
	for name, choose := range map[string]func(){
		"queue": func() { a.pl.PlayQueue([]music.Track{missing(t, -20)}, 0) },
		"song":  func() { a.pl.PlayNow(missing(t, -20)) },
		"jump":  func() { a.pl.Jump(0) },
	} {
		t.Run(name, func(t *testing.T) {
			a.pl.PlayQueue([]music.Track{missing(t, -20), missing(t, -30)}, 1)
			delete(a.playlists, neteaseRef(7))
			a.loadPlaylist(neteaseRef(7), true)
			choose()
			a.playlistAnswered(a.accountGen, neteaseRef(7), late, nil)
			if playsNow(a) != -20 {
				t.Fatalf("plays %d, the playlist replaced the later choice", playsNow(a))
			}
		})
	}

	delete(a.playlists, neteaseRef(7))
	a.loadPlaylist(neteaseRef(7), true)
	a.loadPlaylist(neteaseRef(8), true)
	a.playlistAnswered(a.accountGen, neteaseRef(8), new(fixtureList(music.Playlist{ID: "8", Tracks: []music.Track{missing(t, -40)}})), nil)
	a.playlistAnswered(a.accountGen, neteaseRef(7), late, nil)
	if playsNow(a) != -40 {
		t.Fatalf("plays %d, not the playlist asked for last", playsNow(a))
	}
}

// Skipping on, as when a song ends, does not give up on the playlist.
func TestLatePlaylistPlaysAfterSkip(t *testing.T) {
	a := newTestApp()
	a.loadingPl[neteaseRef(7)] = true
	a.pl.PlayQueue([]music.Track{missing(t, -20), missing(t, -30)}, 0)
	a.loadPlaylist(neteaseRef(7), true)
	a.pl.Next()
	a.playlistAnswered(a.accountGen, neteaseRef(7), new(fixtureList(music.Playlist{ID: "7", Tracks: []music.Track{missing(t, -10)}})), nil)
	if playsNow(a) != -10 {
		t.Fatalf("plays %d, not the playlist", playsNow(a))
	}
}

// Playing a playlist already on its way to its page plays it, once.
func TestPlaylistLoadingToShowPlays(t *testing.T) {
	a := newTestApp()
	a.loadingPl[neteaseRef(7)] = true
	a.loadPlaylist(neteaseRef(7), true)
	pl := new(fixtureList(music.Playlist{ID: "7", Tracks: []music.Track{missing(t, -10)}}))
	a.playlistAnswered(a.accountGen, neteaseRef(7), pl, nil)
	if playsNow(a) != -10 {
		t.Fatal("the press was lost")
	}
	a.pl.PlayQueue([]music.Track{missing(t, -20)}, 0)
	a.playlistAnswered(a.accountGen, neteaseRef(7), pl, nil)
	if playsNow(a) != -20 {
		t.Fatal("a refresh played the playlist again")
	}
	// Failing forgets that it was to play: opening it later only shows it.
	delete(a.playlists, neteaseRef(7))
	a.loadingPl[neteaseRef(7)] = true
	a.loadPlaylist(neteaseRef(7), true)
	a.playlistAnswered(a.accountGen, neteaseRef(7), nil, errors.New("offline"))
	a.playlistAnswered(a.accountGen, neteaseRef(7), pl, nil)
	if playsNow(a) != -20 {
		t.Fatal("a load that failed played later")
	}
}

// Asking for a playlist and a radio, the later wins, whichever answers last.
func TestPlaylistAndRadioLaterWins(t *testing.T) {
	a := newTestApp()
	a.loadingPl[neteaseRef(7)] = true
	pl := new(fixtureList(music.Playlist{ID: "7", Tracks: []music.Track{missing(t, -10)}}))
	a.loadPlaylist(neteaseRef(7), true)
	req := a.requestRadio(heartRadio)
	a.playlistAnswered(a.accountGen, neteaseRef(7), pl, nil)
	if playsNow(a) != 0 || !a.acceptRadio(req) {
		t.Fatal("the radio asked for last lost to the playlist")
	}
	delete(a.playlists, neteaseRef(7))
	a.loadingPl[neteaseRef(7)] = true
	req = a.requestRadio(heartRadio)
	a.loadPlaylist(neteaseRef(7), true)
	if a.radioStarting != "" || a.acceptRadio(req) {
		t.Fatal("the playlist asked for last did not take the radio's place")
	}
	a.playlistAnswered(a.accountGen, neteaseRef(7), pl, nil)
	if playsNow(a) != -10 {
		t.Fatal("the playlist asked for last did not play")
	}
}

// Leaving a radio that plays does not drop a playlist asked for since.
func TestExitRadioKeepsPlaylistAsked(t *testing.T) {
	a := newTestApp()
	a.pl.PlayRadio(heartRadio, []music.Track{missing(t, -20)}, func(func([]music.Track)) {})
	a.loadingPl[neteaseRef(7)] = true
	a.loadPlaylist(neteaseRef(7), true)
	a.exitRadio()
	a.playlistAnswered(a.accountGen, neteaseRef(7), new(fixtureList(music.Playlist{ID: "7", Tracks: []music.Track{missing(t, -10)}})), nil)
	if playsNow(a) != -10 {
		t.Fatal("the playlist was dropped")
	}
}

// A podcast that loads late does not replace what was chosen since, nor
// plays for another login (#144).
func TestLatePodcastKeepsLaterChoice(t *testing.T) {
	load := func(a *app, d *podcastData) {
		episode := music.Track{EpisodeID: "1"}
		episode.ID = fixtureID(60)
		loaded := testPodcast(fixtureShow(music.Show{ID: "5"}), []music.Track{episode})
		d.show, d.episodes, d.page.loaded = loaded.show, loaded.episodes, true
		a.playLoaded(d)

		a.redraw()
	}
	for _, c := range []struct {
		name string
		then func(a *app)
		want bool
	}{
		{"nothing", func(*app) {}, true},
		{"song", func(a *app) { a.pl.PlayNow(missing(t, -20)) }, false},
		{"other podcast", func(a *app) {
			a.podcasts[neteaseRef(6)] = &podcastData{loading: true, page: paged{loading: true}}
			a.playPodcast(neteaseRef(6))
		}, false},
		{"login", func(a *app) { a.accountGen++ }, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := newTestApp()
			d := &podcastData{loading: true, page: paged{loading: true}}
			a.podcasts[neteaseRef(5)] = d
			a.playPodcast(neteaseRef(5))
			c.then(a)
			load(a, d)
			if got := playsNow(a) != 0 && playsNow(a) != -20; got != c.want {
				t.Fatalf("plays %d, podcast wanted %v", playsNow(a), c.want)
			}
		})
	}
}
