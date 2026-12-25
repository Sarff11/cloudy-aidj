package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
	"github.com/nya-owo/cloudy/internal/store/legacy"
)

func isolateResumePath(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "resume.json")
	old := resumePath
	resumePath = func() (string, error) { return path, nil }
	t.Cleanup(func() { resumePath = old })
	return path
}

// A legacy From can belong to a later queue, even if the two playlists share the current song.
func TestSessionRestoreIgnoresLegacyFrom(t *testing.T) {
	session, resume := isolateSessionPath(t), isolateResumePath(t)
	x := fixtureTrack(-1, music.Track{Duration: 200000, LocalPath: filepath.Join(t.TempDir(), "shared.mp3")})
	write := func(path string, value any) {
		t.Helper()
		b, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(session, playbackSession{Session: player.Session{Order: []int{0}, Position: 23000}, Queue: []legacy.Saved{saved(x)}})
	spot := listSpot{Song: legacy.SongRef(neteaseNum(x.ID)), At: 85000, When: time.Now().Add(-time.Hour).Unix()}
	write(resume, map[string]any{"from": 2, "spots": map[int64]legacy.ResumeSpot{2: {Song: neteaseNum(x.ID), At: spot.At, When: spot.When}}})

	a := newTestApp()
	a.restoreSession()
	if cur := a.pl.Current(); cur == nil || trackNum(cur) != neteaseNum(x.ID) || a.pl.Position() != 23*time.Second || a.pl.Playing() {
		t.Fatalf("restored track %v at %v, playing=%v", cur, a.pl.Position(), a.pl.Playing())
	}
	a.saveSession()
	b := newTestApp()
	b.restoreSession()
	b.loadResume()
	if !b.resume.from.IsZero() || b.resume.spots[neteaseRef(2)] != spot {
		t.Fatalf("legacy source %v, playlist 2 spot %+v, want no source and %+v", b.resume.from, b.resume.spots[neteaseRef(2)], spot)
	}
}

// A failed session replacement leaves the old queue and its source together while the newer spots survive.
func TestSessionKeepsPlaylistSourceWhenSaveInterrupted(t *testing.T) {
	path := isolateSessionPath(t)
	resume := isolateResumePath(t)
	dir := t.TempDir()
	old := new(fixtureList(music.Playlist{ID: "1", Tracks: []music.Track{fixtureTrack(-1, music.Track{Duration: 200000, LocalPath: filepath.Join(dir, "a.mp3")})}}))
	next := new(fixtureList(music.Playlist{ID: "2", Tracks: []music.Track{fixtureTrack(-2, music.Track{Duration: 200000, LocalPath: filepath.Join(dir, "b.mp3")})}}))
	a := newTestApp()
	choose := func(pl *music.Playlist, at time.Duration) {
		a.playlists[neteaseRef(neteaseNum(pl.ID))] = new(*pl)
		a.route = route{page: pagePlaylist, ref: neteaseRef(neteaseNum(pl.ID))}
		a.pl.PlayQueueAt(pl.Tracks, 0, at)

		a.redraw()
	}
	// The stream may still be opening when the app quits and saves.
	block := func(path string) func() {
		t.Helper()
		part := path + ".part"
		if err := os.Mkdir(part, 0o700); err != nil {
			t.Fatal(err)
		}
		hold := filepath.Join(part, "hold")
		if err := os.WriteFile(hold, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		return func() {
			if err := os.Remove(hold); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(part); err != nil {
				t.Fatal(err)
			}
		}
	}
	choose(old, 31*time.Second)
	a.saveSession()
	snapshot, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	unblock := block(path)
	choose(next, 47*time.Second)
	a.saveSession()
	if got, err := os.ReadFile(path); err != nil || string(got) != string(snapshot) {
		t.Fatalf("interrupted save replaced old snapshot: %s %v", got, err)
	}
	spot := a.resume.spots[neteaseRef(neteaseNum(next.ID))]
	if spot.Song != legacy.SongRef(neteaseNum(next.Tracks[0].ID)) || spot.At != 47000 {
		t.Fatalf("new playlist's spot before restart: %+v", spot)
	}
	unblock()

	b := newTestApp()
	b.restoreSession()
	b.loadResume()
	if cur := b.pl.Current(); cur == nil || trackNum(cur) != neteaseNum(old.Tracks[0].ID) || b.pl.Position() != 31*time.Second {
		t.Fatalf("restored track %v at %v", cur, b.pl.Position())
	}
	b.saveSession()
	if b.resume.from != neteaseRef(neteaseNum(old.ID)) || b.resume.spots[neteaseRef(neteaseNum(next.ID))] != spot {
		t.Fatalf("restored source %v, next playlist spot %+v, want %v and %+v", b.resume.from, b.resume.spots[neteaseRef(neteaseNum(next.ID))], old.ID, spot)
	}
	check := newTestApp()
	check.loadResume()
	if check.resume.spots[neteaseRef(neteaseNum(next.ID))] != spot {
		t.Fatalf("only the wrong spot survived on disk: %+v", check.resume.spots[neteaseRef(neteaseNum(next.ID))])
	}

	a.saveSession()
	c := newTestApp()
	c.restoreSession()
	if cur := c.pl.Current(); cur == nil || trackNum(cur) != neteaseNum(next.Tracks[0].ID) || c.pl.Position() != 47*time.Second || c.resume.from != neteaseRef(neteaseNum(next.ID)) {
		t.Fatalf("retried session restored track %v at %v from %v", cur, c.pl.Position(), c.resume.from)
	}

	// A new session is also valid if the separate history could not be updated.
	unblock = block(resume)
	choose(old, 53*time.Second)
	a.saveSession()
	d := newTestApp()
	d.restoreSession()
	if d.resume.from != neteaseRef(neteaseNum(old.ID)) || d.pl.Position() != 53*time.Second || d.resume.spots[neteaseRef(neteaseNum(old.ID))].At != 31000 || d.resume.spots[neteaseRef(neteaseNum(next.ID))] != a.resume.spots[neteaseRef(neteaseNum(next.ID))] {
		t.Fatalf("new session with old history: source %v at %v, spots %v", d.resume.from, d.pl.Position(), d.resume.spots)
	}
	unblock()
}

// A one-off song stays in the restored queue without becoming a playlist's resume spot.
func TestSessionRestoresPlaylistMembership(t *testing.T) {
	isolateSessionPath(t)
	isolateResumePath(t)
	dir := t.TempDir()
	x := fixtureTrack(-1, music.Track{Duration: 200000, LocalPath: filepath.Join(dir, "a.mp3")})
	extra := fixtureTrack(-2, music.Track{Duration: 200000, LocalPath: filepath.Join(dir, "extra.mp3")})
	pl := new(fixtureList(music.Playlist{ID: "1", Tracks: []music.Track{x}}))
	a := newTestApp()
	a.playlists[accountRef(pl.ID)] = pl
	a.route = route{page: pagePlaylist, ref: accountRef(pl.ID)}
	a.pl.PlayQueueAt(pl.Tracks, 0, 20*time.Second)
	a.followResume()
	a.route = route{page: pageSearch}
	a.pl.PlayNowAt(extra, 30*time.Second)
	a.followResume()
	a.saveSession()
	spot := a.resume.spots[listRef(pl)]

	b := newTestApp()
	b.restoreSession()
	b.saveSession()
	if cur := b.pl.Current(); cur == nil || trackNum(cur) != neteaseNum(extra.ID) || b.resume.from != listRef(pl) || b.resume.spots[listRef(pl)] != spot || spot.Song != legacy.SongRef(neteaseNum(x.ID)) {
		t.Fatalf("track %v, source %v, spot %+v, want extra track in playlist %s and %+v", cur, b.resume.from, b.resume.spots[listRef(pl)], pl.ID, spot)
	}
}

func resumeTracks(n int) []music.Track {
	tracks := make([]music.Track, n)
	for i := range tracks {
		tracks[i] = fixtureTrack(int64(100+i), music.Track{Name: string(rune('A' + i)), Duration: 200000})
	}
	return tracks
}

// A negative song number in a saved spot belongs to a local file.
func TestSpotInLocalPlaylist(t *testing.T) {
	tracks := []music.Track{fixtureTrack(-1, music.Track{LocalPath: "a.mp3", Duration: 200000})}
	if i, at, ok := spotIn(tracks, listSpot{Song: legacy.SongRef(-1), At: 31000}); !ok || i != 0 || at != 31*time.Second {
		t.Fatalf("local spot: %d at %v (%v)", i, at, ok)
	}
}

// A playlist left at its third song, a minute in, goes on from there; one
// left at its start, or at its very end, starts over (#145).
func TestSpotInPlaylist(t *testing.T) {
	tracks := resumeTracks(4)
	cases := []struct {
		name   string
		spot   listSpot
		i      int
		at     time.Duration
		resume bool
	}{
		{"midway", listSpot{Song: legacy.SongRef(102), At: 60000}, 2, time.Minute, true},
		{"a song's start", listSpot{Song: legacy.SongRef(101), At: 1000}, 1, 0, true},
		{"the list's start", listSpot{Song: legacy.SongRef(100), At: 4000}, 0, 0, false},
		{"the first song well in", listSpot{Song: legacy.SongRef(100), At: 90000}, 0, 90 * time.Second, true},
		{"nearly over", listSpot{Song: legacy.SongRef(101), At: 196000}, 2, 0, true},
		{"the last song over", listSpot{Song: legacy.SongRef(103), At: 199000}, 0, 0, false},
		{"a song since removed", listSpot{Song: legacy.SongRef(999), At: 60000}, 0, 0, false},
	}
	for _, c := range cases {
		i, at, ok := spotIn(tracks, c.spot)
		if ok != c.resume || ok && (i != c.i || at != c.at) {
			t.Errorf("%s: got %d at %v (%v), want %d at %v (%v)", c.name, i, at, ok, c.i, c.at, c.resume)
		}
	}
}

// The queue played on a playlist's page is that playlist's; another queue
// is not, and the place it was left is offered on its page across launches.
func TestPlaylistResumesWhereLeft(t *testing.T) {
	isolateResumePath(t)
	a := newTestApp()
	pl := new(fixtureList(music.Playlist{ID: "9", Name: "通勤", Tracks: resumeTracks(5)}))
	a.playlists[accountRef(pl.ID)] = pl
	a.route = route{page: pagePlaylist, ref: accountRef(pl.ID)}
	a.pl.Cue(pl.Tracks)
	a.resume.gen = -1
	a.followResume()
	if a.resume.from != listRef(pl) {
		t.Fatalf("queue played on the page is of playlist %v, want %s", a.resume.from, pl.ID)
	}
	if _, _, ok := a.resumeAt(accountRef(pl.ID), pl); ok {
		t.Error("the playlist playing offers to go on")
	}

	// Left at its fourth song, 42 s in, for another queue.
	a.resume.spots[listRef(pl)] = listSpot{Song: legacy.SongRef(103), At: 42000, When: time.Now().Unix()}
	a.route = route{page: pageSearch}
	a.pl.Cue(resumeTracks(2)[1:])
	a.resume.gen = -1
	a.followResume()
	if !a.resume.from.IsZero() {
		t.Fatalf("another queue is of playlist %v", a.resume.from)
	}
	i, at, ok := a.resumeAt(accountRef(pl.ID), pl)
	if !ok || i != 3 || at != 42*time.Second {
		t.Fatalf("goes on from %d at %v (%v), want 3 at 42s", i, at, ok)
	}

	// Kept, it is offered after a restart.
	a.saveResume()
	b := newTestApp()
	b.loadResume()
	if s := b.resume.spots[listRef(pl)]; s.Song != neteaseRef(103) || s.At != 42000 {
		t.Errorf("restarted, left at %+v", s)
	}
}

// A song played now in a playlist's midst keeps the queue the playlist's,
// and says nothing of where in it playback is.
func TestSongPlayedNowKeepsPlaylist(t *testing.T) {
	songs := songIDs(resumeTracks(3))
	queue := append(resumeTracks(3), fixtureSong(7))
	if !queueHolds(queue, songs) {
		t.Error("a song put in the playlist's queue made it another's")
	}
	if queueHolds(resumeTracks(2), songs) {
		t.Error("a queue of part of the playlist is still it")
	}
}

// Places older than resumeFor, and beyond the latest resumeKeep, go.
func TestPruneSpots(t *testing.T) {
	now := time.Now()
	spots := map[music.Ref]listSpot{neteaseRef(1): {When: now.Add(-resumeFor - time.Hour).Unix()}}
	for i := range resumeKeep + 3 {
		spots[neteaseRef(int64(10+i))] = listSpot{When: now.Add(-time.Duration(i) * time.Minute).Unix()}
	}
	pruneSpots(spots, now)
	if _, ok := spots[neteaseRef(1)]; ok {
		t.Error("a place left too long ago is kept")
	}
	if len(spots) != resumeKeep {
		t.Errorf("%d places kept, want %d", len(spots), resumeKeep)
	}
	if _, ok := spots[neteaseRef(10)]; !ok {
		t.Error("the latest place went")
	}
}
