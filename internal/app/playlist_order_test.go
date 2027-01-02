package app

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// orderTestApp shows the listener's playlist 10, of five songs, and hands
// the moves it sends to calls, each answered from answers.
func orderTestApp(t *testing.T) (a *app, calls chan orderMove, answers chan error) {
	t.Helper()
	calls, answers = make(chan orderMove, 4), make(chan error, 4)
	fetched, mine := fetchPlaylist, movePlaylistSongs
	t.Cleanup(func() { fetchPlaylist, movePlaylistSongs = fetched, mine })
	a = editTestApp()
	var tracks []music.Track
	var ids []string
	for i := int64(1); i <= 5; i++ {
		tracks = append(tracks, fixtureTrack(i, music.Track{Name: fmt.Sprintf("歌曲 %d", i), Artists: []music.Artist{{Name: "歌手"}}, Duration: 200000}))
		ids = append(ids, strIDs(i)...)
	}
	a.playlists[neteaseRef(10)].Tracks = tracks
	a.motion = motionOff
	movePlaylistSongs = func(_ music.Ref, songs []string, before string) ([]string, error) {
		calls <- orderMove{songs, before}
		if err := <-answers; err != nil {
			return nil, err
		}
		ids, _ = moveIDs(ids, songs, before)
		return ids, nil
	}
	fetchPlaylist = func(music.Ref) (*music.Playlist, error) {
		return new(fixtureList(music.Playlist{ID: "10", Name: "通勤", Tracks: tracks})), nil
	}
	return a, calls, answers
}

func listed(a *app) (ids []int64) {
	for _, tr := range a.playlists[neteaseRef(10)].Tracks {
		ids = append(ids, trackNum(tr))
	}
	return ids
}

// wantCall waits for songs to be sent, to before the song before, 0 for
// the end.
func wantCall(t *testing.T, calls chan orderMove, songs []int64, before int64) {
	t.Helper()
	to := ""
	if before != 0 {
		to = strIDs(before)[0]
	}
	select {
	case m := <-calls:
		if !slices.Equal(m.songs, strIDs(songs...)) || m.before != to {
			t.Fatalf("sent %+v, want %v before %d", m, songs, before)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("nothing sent")
	}
}

// dragSong drags the row of song from to to a little under the row of song to.
func dragSong(t *testing.T, tt *ui.Tester, from, to string) {
	t.Helper()
	f, ok := tt.Find(from)
	g, ok2 := tt.Find(to)
	if !ok || !ok2 {
		t.Fatalf("no rows %q, %q in %q", from, to, tt.Texts())
	}
	y := g.Y + g.H/2 + 8
	tt.Press(ui.Point{X: f.X, Y: f.Y + f.H/2}, 0)
	for k := 1; k <= 4; k++ {
		tt.MoveTo(ui.Point{X: f.X, Y: f.Y + f.H/2 + (y-f.Y-f.H/2)*float32(k)/4})
	}
	tt.Frame()
	tt.Frame()
	tt.Release(ui.Point{X: f.X, Y: y})
	tt.Frame()
}

// A song dragged in the listener's own playlist goes there at once, and
// NetEase is told; the press plays nothing.
func TestDragSongInPlaylist(t *testing.T) {
	a, calls, answers := orderTestApp(t)
	tt := ui.NewTester(a.view, 1200, 900)
	settle(tt) // the rows come in, and Find gives them where they show
	dragSong(t, tt, "歌曲 1", "歌曲 3")
	if got := listed(a); !slices.Equal(got, []int64{2, 3, 1, 4, 5}) {
		t.Fatalf("listed %v %+v", got, a.songDrag)
	}
	answers <- nil
	wantCall(t, calls, []int64{1}, 4)
	if a.pl.Current() != nil {
		t.Error("the drag played a song")
	}
}

// The song dragged, which has the focus, once kept its old place: its number
// was wrong, and a click on it played the song that had come there (#962).
func TestDraggedSongPlaysFromItsNewPlace(t *testing.T) {
	a, _, answers := orderTestApp(t)
	answers <- nil
	tt := ui.NewTester(a.view, 1200, 900)
	settle(tt)
	dragSong(t, tt, "歌曲 1", "歌曲 3")
	if got := listed(a); !slices.Equal(got, []int64{2, 3, 1, 4, 5}) {
		t.Fatalf("listed %v", got)
	}
	time.Sleep(60 * time.Millisecond) // past the press that dragged it, which plays nothing
	f, ok := tt.Find("歌曲 1")
	if !ok {
		t.Fatal("no row of the song dragged")
	}
	p := ui.Point{X: f.X + 4, Y: f.Y + f.H/2}
	tt.Press(p, 0)
	tt.Release(p)
	tt.Frame()
	if cur := a.pl.Current(); cur == nil || cur.Name != "歌曲 1" {
		t.Errorf("a click on 歌曲 1 plays %v", cur)
	}
}

// Of songs chosen, dragging one moves them all, in their order.
func TestDragChosenSongs(t *testing.T) {
	a, calls, answers := orderTestApp(t)
	a.startBatch(neteaseRef(10))
	a.batch.selected = map[music.TrackKey]bool{neteaseKey(1): true, neteaseKey(3): true}
	tt := ui.NewTester(a.view, 1200, 900)
	settle(tt) // the rows come in, and Find gives them where they show
	dragSong(t, tt, "歌曲 3", "歌曲 4")
	if got := listed(a); !slices.Equal(got, []int64{2, 4, 1, 3, 5}) {
		t.Fatalf("listed %v", got)
	}
	answers <- nil
	wantCall(t, calls, []int64{1, 3}, 5)
	if len(a.batch.selected) != 2 {
		t.Errorf("chosen %v", a.batch.selected)
	}
}

// The liked songs are ordered too, but not while a heart is on its way; a
// move refused keeps the songs liked meanwhile.
func TestOrderLikedSongs(t *testing.T) {
	a, calls, answers := orderTestApp(t)
	pl := a.playlists[neteaseRef(10)]
	pl.Fixed = true
	a.mine = []music.Playlist{fixtureList(music.Playlist{ID: "10", Name: "小明喜欢的音乐", Fixed: true})}
	found := false
	for _, g := range a.playlistDetailsMenu(neteaseRef(10), pl) {
		for _, act := range g {
			found = found || act.label == "调整顺序"
			if act.label == "重命名" || act.label == "删除歌单" {
				t.Errorf("offers %s", act.label)
			}
		}
	}
	if !found {
		t.Error("no 调整顺序")
	}
	tt := ui.NewTester(a.view, 1200, 900)
	settle(tt) // the rows come in, and Find gives them where they show
	dragSong(t, tt, "歌曲 1", "歌曲 3")
	wantCall(t, calls, []int64{1}, 4)
	answers <- errors.New("refused")
	pl.Tracks = slices.Insert(slices.Clone(pl.Tracks), 0, namedSong(9, "新的"))
	a.moveAnswered(neteaseRef(10), a.orderEdits[neteaseRef(10)], nil, errors.New("refused"))
	if got := listed(a); !slices.Equal(got, []int64{9, 1, 2, 3, 4, 5}) {
		t.Fatalf("listed %v", got)
	}
	a.likeEdits = map[music.Ref]*likeEdit{neteaseRef(9): {}}
	if a.orderable(pl.Tracks) != nil {
		t.Error("ordered with a heart on its way")
	}
}

// Sorted, searched, or not their own, a playlist's songs stay.
func TestNotOrderable(t *testing.T) {
	a, _, _ := orderTestApp(t)
	tracks := a.playlists[neteaseRef(10)].Tracks
	a.plView.route = a.route
	if a.orderable(tracks) == nil {
		t.Fatal("their own cannot be ordered")
	}
	a.plView.sort = 1
	if a.orderable(tracks) != nil {
		t.Error("sorted by name")
	}
	a.plView.sort, a.plView.query = 0, "歌"
	if a.orderable(tracks) != nil {
		t.Error("searched")
	}
	a.plView.query = ""
	a.mine = a.mine[:1]
	if a.orderable(tracks) != nil {
		t.Error("not theirs")
	}
}

// Let go where it was, or given up with Escape, nothing is sent.
func TestDragGivenUp(t *testing.T) {
	a, calls, _ := orderTestApp(t)
	tt := ui.NewTester(a.view, 1200, 900)
	settle(tt) // the rows come in, and Find gives them where they show
	f, _ := tt.Find("歌曲 1")
	tt.Press(ui.Point{X: f.X, Y: f.Y + 8}, 0)
	tt.MoveTo(ui.Point{X: f.X, Y: f.Y + 20})
	tt.MoveTo(ui.Point{X: f.X, Y: f.Y + 10})
	tt.Release(ui.Point{X: f.X, Y: f.Y + 10})
	settle(tt) // its card settles back, over the row
	tt.Press(ui.Point{X: f.X, Y: f.Y + 8}, 0)
	tt.MoveTo(ui.Point{X: f.X, Y: f.Y + 30})
	tt.MoveTo(ui.Point{X: f.X, Y: f.Y + 130})
	tt.Frame()
	tt.Frame()
	if !a.songDrag.moving() || a.songDrag.slot != 2 {
		t.Fatalf("dragging %+v", a.songDrag)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Release(ui.Point{X: f.X, Y: f.Y + 130})
	for range 90 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if got := listed(a); !slices.Equal(got, []int64{1, 2, 3, 4, 5}) || len(calls) != 0 || a.songDrag.on {
		t.Fatalf("listed %v, sent %d, %+v", got, len(calls), a.songDrag)
	}
}

// The songs the one dragged passes make room for it where it goes, and it
// settles there.
func TestDragMakesRoom(t *testing.T) {
	a, _, answers := orderTestApp(t)
	a.motion = motionFull
	answers <- nil
	tt := ui.NewTester(a.view, 1200, 900)
	tick := func(n int) {
		for range n {
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
	}
	tick(60)
	f, _ := tt.Find("歌曲 2")
	tt.Press(ui.Point{X: f.X, Y: f.Y + 8}, 0)
	tt.MoveTo(ui.Point{X: f.X, Y: f.Y + 20})
	tt.MoveTo(ui.Point{X: f.X, Y: f.Y + 8 + 2*songRowH})
	tick(60)
	for i, want := range []int{0, 0, -1, -1, 0} {
		if got := a.songDrag.part(i); got != want {
			t.Errorf("song %d stands %d aside, want %d", i+1, got, want)
		}
	}
	tt.Release(ui.Point{X: f.X, Y: f.Y + 8 + 2*songRowH})
	tick(2)
	if !a.songDrag.settling {
		t.Fatal("does not settle")
	}
	tick(90)
	if a.songDrag.on {
		t.Fatalf("settles on: %+v", a.songDrag)
	}
	g, ok := tt.Find("歌曲 2")
	if d := g.Y - f.Y; !ok || d < 2*songRowH-1 || d > 2*songRowH+1 {
		t.Errorf("settled %v lower, %v", d, ok)
	}
}

// Moves go one at a time, the next once the one before is kept.
func TestMovesGoOneByOne(t *testing.T) {
	a, calls, answers := orderTestApp(t)
	a.moveSongs(neteaseRef(10), strIDs(5), strIDs(1)[0])
	a.moveSongs(neteaseRef(10), strIDs(1), "")
	wantCall(t, calls, []int64{5}, 1)
	select {
	case m := <-calls:
		t.Fatalf("%+v went before the one before it was kept", m)
	case <-time.After(50 * time.Millisecond):
	}
	answers <- nil
	e := a.orderEdits[neteaseRef(10)]
	a.moveAnswered(neteaseRef(10), e, strIDs(5, 1, 2, 3, 4), nil)
	wantCall(t, calls, []int64{1}, 0)
	answers <- nil
	a.profile = nil // the sidebar is not asked for
	a.moveAnswered(neteaseRef(10), e, strIDs(5, 2, 3, 4, 1), nil)
	if a.orderEdits[neteaseRef(10)] != nil || a.loadingPl[neteaseRef(10)] {
		t.Error("not done, or asked for again though it is in order")
	}
	if got := listed(a); !slices.Equal(got, []int64{5, 2, 3, 4, 1}) {
		t.Fatalf("listed %v", got)
	}
}

// Refused, the songs go back, what was still to be moved is dropped, and the
// playlist is asked for again.
func TestMoveRefused(t *testing.T) {
	a, calls, answers := orderTestApp(t)
	a.moveSongs(neteaseRef(10), strIDs(5), strIDs(1)[0])
	a.moveSongs(neteaseRef(10), strIDs(1), "")
	wantCall(t, calls, []int64{5}, 1)
	answers <- errors.New("refused")
	a.moveAnswered(neteaseRef(10), a.orderEdits[neteaseRef(10)], nil, errors.New("refused"))
	if got := listed(a); !slices.Equal(got, []int64{1, 2, 3, 4, 5}) {
		t.Fatalf("listed %v", got)
	}
	if a.toast == "" || !a.loadingPl[neteaseRef(10)] || a.orderEdits[neteaseRef(10)] != nil {
		t.Errorf("toast %q, asked again %v", a.toast, a.loadingPl[neteaseRef(10)])
	}
	select {
	case m := <-calls:
		t.Errorf("the move after it went: %+v", m)
	case <-time.After(50 * time.Millisecond):
	}
}

// Changed elsewhere meanwhile, the playlist is asked for again.
func TestMoveInAChangedPlaylist(t *testing.T) {
	a, calls, answers := orderTestApp(t)
	a.moveSongs(neteaseRef(10), strIDs(5), strIDs(1)[0])
	wantCall(t, calls, []int64{5}, 1)
	answers <- nil
	a.profile = nil
	a.moveAnswered(neteaseRef(10), a.orderEdits[neteaseRef(10)], strIDs(5, 2, 1, 3, 4), nil)
	if !a.loadingPl[neteaseRef(10)] {
		t.Error("not asked for again")
	}
}

func TestListedIn(t *testing.T) {
	tracks := []music.Track{fixtureSong(1), fixtureSong(3)}
	if !listedIn(tracks, strIDs(1, 2, 3)) {
		t.Error("a song not listed is in the way")
	}
	if listedIn(tracks, strIDs(3, 2, 1)) || listedIn(tracks, strIDs(1, 2)) {
		t.Error("in another order")
	}
}
