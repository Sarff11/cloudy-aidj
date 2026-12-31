package app

import (
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
	"github.com/nya-owo/cloudy/internal/together"
)

// togetherTestApp is an app in a room of two, me with account 1 or 2 (the
// creator is 1), playing song 1 of three at 10 s, the room told as much.
func togetherTestApp(me int64) *app {
	a := newTestApp()
	a.profile = &music.Account{ID: strconv.FormatInt(me, 10), Name: "我"}
	a.pl.Cue([]music.Track{privateSong("1", "一"), privateSong("2", "二"), privateSong("3", "三")})
	a.pl.Hold(10 * time.Second)
	t := &a.together
	t.in, t.sent = true, make(chan togetherReport, 16)
	t.room = together.Room{ID: "r", Creator: "1", Connected: true,
		Members: []music.User{{ID: "1", Name: "阿梨"}, {ID: "2", Name: "阿梨"}}}
	l := a.togetherLocal()
	t.told = togetherTold{song: l.Song, playing: l.Playing, pos: l.Position, at: time.Now(), list: localKey(l)}
	t.toldTrack = a.pl.Current()
	t.them = t.told
	a.pl.Changed = a.togetherNoteLocal
	return a
}

// known is tracks as the room's songs known here, by ID.
func known(tracks ...music.Track) map[string]music.Track {
	out := make(map[string]music.Track, len(tracks))
	for _, tr := range tracks {
		out[tr.ID] = tr
	}
	return out
}

// reports takes what was sent to the room.
func reports(a *app) []togetherReport {
	var out []togetherReport
	for {
		select {
		case r := <-a.together.sent:
			out = append(out, r)
		default:
			return out
		}
	}
}

// The room hears what the listener does here, once, and nothing while
// nothing changed: the player says it changed far more often than that.
func TestTogetherTellsTheRoomOnlyWhatChanged(t *testing.T) {
	a, loads := togetherLoadingApp(t)
	a.togetherNoteLocal()
	if got := reports(a); len(got) != 0 {
		t.Fatalf("nothing changed, and the room was told %d times", len(got))
	}

	a.pl.Hold(80 * time.Second) // a seek
	a.togetherNoteLocal()
	a.togetherNoteLocal()
	got := reports(a)
	if len(got) != 1 || !got[0].seek || got[0].l.Position != 80*time.Second {
		t.Fatalf("a seek told %+v, want once, as a seek to 80 s", got)
	}

	a.pl.Jump(1)
	a.pl.Hold(0)
	a.togetherNoteLocal()
	loads.settle(t, a, 1)
	if got := reports(a); len(got) != 1 || got[0].l.Song != "2" {
		t.Fatalf("another song told %+v, want song 2 once", got)
	}
}

// When a song ends by itself, the member who is not the leader does not
// tell the room to go on: the leader does, and both would skip a song.
func TestTogetherOnlyTheLeaderMovesOn(t *testing.T) {
	for _, me := range []int64{1, 2} {
		a := togetherTestApp(me)
		a.together.natural = true
		a.pl.Cue([]music.Track{privateSong("2", "二"), privateSong("3", "三"), privateSong("1", "一")})
		a.pl.Hold(0)
		a.togetherNoteLocal()
		got := reports(a)
		if leader := me == 1; leader != (len(got) == 1) {
			t.Fatalf("account %d (leader %v) told the room %d times", me, leader, len(got))
		}
		if a.together.told.song != "2" {
			t.Fatalf("account %d: the room taken to play %s, want 2", me, a.together.told.song)
		}
	}
}

// What the other member does is done here, said, and not told back.
func TestTogetherFollowsTheOther(t *testing.T) {
	a, loads := togetherLoadingApp(t)
	a.togetherPlay(&together.Follow{Command: true, Song: "1", Playing: false, Position: 30 * time.Second}, nil, false)
	if a.pl.Playing() || a.pl.Position() != 30*time.Second {
		t.Fatalf("playing %v at %v, want paused at 30 s", a.pl.Playing(), a.pl.Position())
	}
	if !strings.Contains(a.toast, "阿梨 暂停了") {
		t.Fatalf("said %q, want who paused", a.toast)
	}
	a.togetherNoteLocal()
	if got := reports(a); len(got) != 0 {
		t.Fatalf("what the room asked for was told back: %+v", got)
	}

	// The first state of a room is taken quietly.
	a.toast = ""
	a.togetherPlay(&together.Follow{Command: true, Song: "3", Playing: true}, nil, true)
	loads.settle(t, a, 1)
	if a.pl.Current().ID != "3" || a.toast != "" {
		t.Fatalf("playing %v, said %q; want 3, nothing said", a.pl.Current().ID, a.toast)
	}
	if got := reports(a); len(got) != 0 {
		t.Fatalf("opening the first room song sent %+v", got)
	}
}

// Changing the room's list and song together used to hide the song change behind Share.
func TestTogetherFollowsListAndSong(t *testing.T) {
	a, loads := togetherLoadingApp(t)
	tracks := loads.tracks
	a.togetherPlay(&together.Follow{Queue: []string{"2", "3"}, Command: true, Song: "2", Position: time.Second, Mode: music.RoomOrderLoop},
		known(tracks[1], tracks[2]), false)
	loads.settle(t, a, 1)
	if got := playsNow(a); got != 2 || a.pl.Queue()[0].ID != "2" {
		t.Fatalf("playing %d from %v, want song 2 and the new list", got, a.pl.Queue())
	}
	if !strings.Contains(a.toast, "阿梨 切到了《二》") || a.together.songs != 1 {
		t.Fatalf("said %q and counted %d songs, want one announced song", a.toast, a.together.songs)
	}
	if got := reports(a); len(got) != 0 {
		t.Fatalf("the room's list or song was told back: %+v", got)
	}

	a.togetherPlay(&together.Follow{Queue: []string{"3", "2"}, Mode: music.RoomOrderLoop},
		known(tracks[1], tracks[2]), false)
	if got := reports(a); len(got) != 0 || playsNow(a) != 2 || a.together.songs != 1 {
		t.Fatalf("reordering the list sent %+v, selected %d and counted %d songs", got, playsNow(a), a.together.songs)
	}
}

// A song missing from the local queue used to be counted and recorded as played.
func TestTogetherDoesNotClaimMissingSong(t *testing.T) {
	a := togetherTestApp(1)
	a.togetherPlay(&together.Follow{Command: true, Song: "99", Position: time.Minute}, nil, false)
	if playsNow(a) != 1 || a.together.told.song != "1" || a.together.told.pos != 10*time.Second || !a.together.told.playing {
		t.Fatalf("playing %d, baseline %+v, want song 1 still playing at 10 s", playsNow(a), a.together.told)
	}
	if a.together.them.song != "99" || a.together.songs != 0 || a.toast != "" {
		t.Fatalf("other member on %s, counted %d, said %q, want no local song change", a.together.them.song, a.together.songs, a.toast)
	}
	a.togetherNoteLocal()
	if got := reports(a); len(got) != 0 {
		t.Fatalf("the missed command was told back: %+v", got)
	}
}

// Opening the room's song can land at a different position when the audio is shorter than the room's copy.
func TestTogetherDoesNotEchoAnOpenedSong(t *testing.T) {
	a, loads := togetherLoadingApp(t)
	requested := 10 * time.Minute
	a.togetherPlay(&together.Follow{Command: true, Song: "2", Position: requested}, nil, false)
	loads.settle(t, a, 1)
	if a.pl.Err() != "" || a.pl.Position() >= requested {
		t.Fatalf("opened at %v with error %q, want a successful open short of %v", a.pl.Position(), a.pl.Err(), requested)
	}
	if got := reports(a); len(got) != 0 {
		t.Fatalf("opening the room's song sent %+v", got)
	}
	if a.together.told.pos != a.pl.Position() || a.together.them.pos != requested {
		t.Fatalf("local position %v, other member %v, want %v and %v", a.together.told.pos, a.together.them.pos, a.pl.Position(), requested)
	}
}

// An unplayable room song used to report its local fallback as a cut to the next song.
func TestTogetherDoesNotReportAnUnplayableSkip(t *testing.T) {
	a, loads := togetherLoadingApp(t)
	tracks := loads.tracks
	tracks[1].LocalPath = filepath.Join(t.TempDir(), "song.unsupported")
	if err := os.WriteFile(tracks[1].LocalPath, nil, 0600); err != nil {
		t.Fatal(err)
	}
	a.pl.Cue(tracks)
	a.togetherPlay(&together.Follow{Command: true, Song: "2"}, nil, false)
	loads.settle(t, a, 2)
	if got := playsNow(a); got != 3 {
		t.Fatalf("playing %d, want local fallback song 3", got)
	}
	if got := reports(a); len(got) != 0 || a.together.them.song != "2" {
		t.Fatalf("fallback sent %+v, other member on %s, want no report and song 2", got, a.together.them.song)
	}
	if got := a.togetherForPoll(); got.Song != "2" {
		t.Fatalf("heartbeat would report song %s, want the room's song 2", got.Song)
	}

	a.pl.Next()
	loads.settle(t, a, 1)
	if got := reports(a); len(got) != 1 || got[0].l.Song != "1" {
		t.Fatalf("manual Next sent %+v, want one report of song 1", got)
	}
}

type togetherTestLoads struct {
	tracks []music.Track
	posted chan func()
	lyrics chan struct{}
}

func togetherLoadingApp(t *testing.T) (*app, togetherTestLoads) {
	loads := togetherTestLoads{
		tracks: []music.Track{privateSong("1", "一"), privateSong("2", "二"), privateSong("3", "三")},
		posted: make(chan func(), 16),
		lyrics: make(chan struct{}, 16),
	}
	old := player.OwnLyrics
	player.OwnLyrics = func(music.Track) []lyrics.Line {
		loads.lyrics <- struct{}{}
		return []lyrics.Line{{Text: "歌词"}}
	}
	t.Cleanup(func() { player.OwnLyrics = old })
	a := togetherTestApp(1)
	a.pl = player.New(func(fn func()) { loads.posted <- fn })
	for i := range loads.tracks {
		loads.tracks[i].LocalPath = "../player/testdata/seek.mp3"
	}
	a.pl.Cue(loads.tracks)
	a.pl.Hold(10 * time.Second)
	a.together.toldTrack = a.pl.Current()
	a.pl.Changed = a.togetherNoteLocal
	t.Cleanup(a.pl.Clear)
	return a, loads
}

// settle runs the player's posts and waits for lyrics requests too, so the
// network stub can be restored even if an earlier load was skipped.
func (l togetherTestLoads) settle(t *testing.T, a *app, requests int) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for a.pl.Loading() || requests > 0 {
		select {
		case fn := <-l.posted:
			fn()
		case <-l.lyrics:
			requests--
		case <-deadline:
			t.Fatal("player did not finish opening the song")
		}
	}
}

// 一起听… heads a song's menu, 下一首播放 under it (the user,
// 2026-12-03), and names the other member in a room.
func TestTogetherInTheSongMenu(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := privateSong("5", "五")
	if a.songActions(&tr, music.Ref{})[0][0].label == "一起听…" {
		t.Fatal("room offered while signed out")
	}
	a.profile = &music.Account{ID: "1"}
	groups := a.songActions(&tr, music.Ref{})
	if groups[0][0].label != "一起听…" || groups[0][0].icon != iconTogether {
		t.Fatalf("first row %q, want 一起听…", groups[0][0].label)
	}
	if groups[0][1].label != "下一首播放" {
		t.Fatalf("second row %q, want 下一首播放", groups[0][1].label)
	}
	b := togetherTestApp(1)
	if act := b.togetherAction(tr); act.label != "一起听" || act.note != "阿梨" {
		t.Fatalf("in a room the row says %q %q, want 一起听 and who", act.label, act.note)
	}
}

// Only NetEase's songs go to a room: not a file of the listener's own, nor
// a podcast's episode.
func TestShareable(t *testing.T) {
	for _, c := range []struct {
		tr   music.Track
		want bool
	}{
		{privateSong("7", ""), true},
		{music.Track{Source: music.NetEase, ID: "7", URL: "https://music.163.com/song?id=7", Thread: "R_SO_4_7", LocalPath: `C:\a.flac`}, true},
		{music.Track{Source: music.Local, ID: "-3", LocalPath: `C:\b.flac`}, false},
		{music.Track{Source: music.NetEase, ID: "8", EpisodeID: "9", URL: "https://music.163.com/program?id=9", Thread: "A_DJ_1_9"}, false},
	} {
		if got := shareable(&c.tr); got != c.want {
			t.Errorf("shareable(%+v) = %v, want %v", c.tr, got, c.want)
		}
	}
	if shareable(nil) {
		t.Error("nothing is shareable")
	}
	// Another source's song 7 is not the room's song 7.
	other := &music.Track{Source: "other", ID: "7", Name: "七"}
	if shareable(other) || roomSong(other) != "" {
		t.Error("another source's song went to the room")
	}
}

func TestTogetherLength(t *testing.T) {
	for d, want := range map[time.Duration]string{
		30 * time.Second: "不到 1 分钟",
		23 * time.Minute: "23 分钟",
		time.Hour:        "1 小时",
		72 * time.Minute: "1 小时 12 分钟",
	} {
		if got := togetherLength(d); got != want {
			t.Errorf("togetherLength(%v) = %q, want %q", d, got, want)
		}
	}
}

// A drop arrives where it goes without passing it, and a step a few points
// long, as playing moves it, is taken at once.
func TestDropFollowArrivesWithoutOvershoot(t *testing.T) {
	for _, k := range []float32{dropThemStiffness, dropMeStiffness} {
		x, v := float32(0), float32(0)
		for range 120 {
			x, v = dropFollow(x, v, 200, k, 1.0/120)
			if x > 200.001 {
				t.Fatalf("stiffness %v: went past to %v", k, x)
			}
		}
		if x != 200 {
			t.Fatalf("stiffness %v: at %v after a second, want 200", k, x)
		}
	}
	if x, v := dropFollow(50, 0, 51.5, dropMeStiffness, 1.0/60); x != 51.5 || v != 0 {
		t.Fatalf("a small step glided: %v, %v", x, v)
	}
}

// With NM_FRAMES set, saves the panel of 一起听 in each of its states, the
// bar and Now Playing in a room, light and dark.
func TestTogetherFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	save := func(tt *ui.Tester, name string) {
		f, _ := os.Create(filepath.Join(dir, name+".png"))
		png.Encode(f, tt.Image())
		f.Close()
	}
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, state := range []string{"start", "wait", "room"} {
			a := togetherTestApp(1)
			a.settings = defaultSettings()
			a.pl.Cue([]music.Track{{Source: music.NetEase, ID: "1", URL: "https://music.163.com/song?id=1", Thread: "R_SO_4_1", Name: "かたわれ時", Artists: []music.Artist{{Name: "RADWIMPS"}}, Duration: 168000},
				{Source: music.NetEase, ID: "2", URL: "https://music.163.com/song?id=2", Thread: "R_SO_4_2", Name: "Citrus Love", Duration: 251000}, {Source: music.Local, ID: "-3", Name: "睡前录音", LocalPath: `C:\a.m4a`, Duration: 60000}})
			a.pl.Hold(41 * time.Second)
			tg := &a.together
			tg.s = together.New(nil, "1", time.Now)
			tg.friends = []music.User{{ID: "11", Name: "阿梨"}, {ID: "12", Name: "鲸落不语"}}
			tg.asked, tg.invited = true, map[string]bool{"12": true}
			tg.since, tg.songs = time.Now().Add(-18*time.Minute), 7
			switch state {
			case "start":
				tg.in, tg.room = false, together.Room{}
				tg.clip = "https://st.music.163.com/listen-together/share/?roomId=a&inviterId=2"
			case "wait":
				tg.room.Connected = false
				tg.room.Members = tg.room.Members[:1]
			}
			tg.open = true
			tt := ui.NewTester(a.view, 1100, 720)
			tt.SetDark(dark)
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			save(tt, "together-"+state+"-"+theme)
			if state != "room" {
				continue
			}
			tg.open = false
			tg.them = togetherTold{song: "1", playing: true, pos: 112 * time.Second, at: time.Now()}
			a.redraw()
			tt.Advance(time.Second)
			tt.Frame()
			save(tt, "together-bar-"+theme)
			a.nowPlaying = true
			a.redraw()
			tt.Advance(2 * time.Second)
			tt.Frame()
			save(tt, "together-np-apart-"+theme)
			tg.them = togetherTold{song: "1", playing: true, pos: a.pl.Position() + 400*time.Millisecond, at: time.Now()}
			a.redraw()
			tt.Advance(time.Second)
			tt.Frame()
			save(tt, "together-np-met-"+theme)
			a.npPane = paneQueue
			a.redraw()
			tt.Advance(time.Second)
			tt.Frame()
			save(tt, "together-np-queue-"+theme)
		}
	}
}

// A room command whose song is not known here still brings the room's list:
// the song playing goes on in it, and nothing is told back.
func TestTogetherTakesTheListWithoutItsSong(t *testing.T) {
	a, loads := togetherLoadingApp(t)
	tracks := loads.tracks
	a.togetherPlay(&together.Follow{Queue: []string{"3", "1"}, Command: true, Song: "99", Position: time.Minute, Mode: music.RoomOrderLoop},
		known(tracks[0], tracks[2]), false)
	q := a.pl.Queue()
	if len(q) != 2 || q[0].ID != "3" || q[1].ID != "1" {
		t.Fatalf("queue %v, want the room's list 3, 1", q)
	}
	if playsNow(a) != 1 || a.pl.Loading() {
		t.Fatalf("playing %d (loading %v), want song 1 going on", playsNow(a), a.pl.Loading())
	}
	if a.together.them.song != "99" || a.together.songs != 0 || a.toast != "" {
		t.Fatalf("other member on %s, counted %d, said %q, want 99, 0 and nothing", a.together.them.song, a.together.songs, a.toast)
	}
	a.togetherNoteLocal()
	if got := reports(a); len(got) != 0 {
		t.Fatalf("the room's list was told back: %+v", got)
	}
}

// Opening the panel must retain only an approved invitation, never clipboard prose.
func TestTogetherCandidate(t *testing.T) {
	const link = "https://st.music.163.com/listen-together/share/?inviterId=7&roomId=r"
	if got := togetherCandidate("private https://example.org/ " + link + "&note=secret#fragment。"); got != link {
		t.Fatal(got)
	}
	if got := togetherCandidate("分享 https://163cn.tv/abc?other=secret"); got != "https://163cn.tv/abc" {
		t.Fatal(got)
	}
	for _, raw := range []string{"http://163cn.tv/x", "https://163cn.tv.evil/x", "https://a@163cn.tv/x", "https://163cn.tv:88/x", "https://st.music.163.com/other"} {
		if togetherCandidate(raw) != "" {
			t.Fatal(raw)
		}
	}
}

// Pending copies coalesce and a different room generation cannot use the result.
func TestTogetherInviteGeneration(t *testing.T) {
	a := togetherTestApp(1)
	room := &a.together
	r := &roomInvite{room: room.room.ID, user: a.profile.ID, song: room.told.song, gen: room.gen}
	room.invite = r
	a.togetherCopyLink()
	if !r.copy || room.invite != r {
		t.Fatal("copy did not join pending link")
	}
	old := copyText
	t.Cleanup(func() { copyText = old })
	var copied []string
	copyText = func(link string) error { copied = append(copied, link); return nil }
	a.togetherLinkReady(r, "cached", nil)
	if a.togetherLink(false) != "cached" || len(copied) != 1 || copied[0] != "cached" {
		t.Fatal("cache miss")
	}
	room.told.song = "another"
	if a.currentInvite(r) {
		t.Fatal("old song")
	}
	room.told.song = r.song
	room.gen++
	a.togetherLinkReady(r, "expired", nil)
	if len(copied) != 1 || room.invite != nil {
		t.Fatal("copied or retained a stale invitation")
	}
}

// Leaving stops the loop and disconnects the report queue before End can answer.
func TestTogetherLeaveStopsReports(t *testing.T) {
	a := togetherTestApp(1)
	stop := make(chan struct{})
	a.together.stop = stop
	a.together.s = together.New(nil, "1", time.Now)
	gen := a.together.gen
	a.togetherLeave()
	select {
	case <-stop:
	default:
		t.Fatal("polling still active")
	}
	if a.together.sent != nil || a.together.gen == gen {
		t.Fatal("old reports still active")
	}
}

// Only the source can tell whether a small or opaque ID belongs to a system account.
func TestFriendsUseSystemFlag(t *testing.T) {
	got := friendsOf([]music.Conversation{
		{User: music.User{ID: "robot", Name: "Notice", System: true}},
		{User: music.User{ID: "1", Name: "One"}},
		{User: music.User{ID: "alice", Name: "Alice"}},
	})
	if len(got) != 2 || got[0].ID != "1" || got[1].ID != "alice" {
		t.Fatal(got)
	}
}

// A room found gone while telling it something is left here too.
func TestTogetherRoomFoundGone(t *testing.T) {
	a := togetherTestApp(1)
	a.togetherPolled(a.together.gen, nil, nil, together.Room{}, false, false)
	if a.together.in {
		t.Fatal("still in a room that is gone")
	}
}

// The room's songs not loaded, what plays here is not told to the room, and
// a load that comes late, or after a song the listener picked, is not played.
func TestTogetherListStillToLoad(t *testing.T) {
	a := togetherTestApp(2)
	tg := &a.together
	details := roomDetails
	defer func() { roomDetails = details }()
	asked := make(chan bool, 4)
	roomDetails = func(string, []string) ([]music.Track, error) { asked <- true; return nil, nil }
	theirs := &together.Follow{Queue: []string{"7", "8"}, Mode: music.RoomOrderLoop, Command: true, Song: "8", Playing: false, Position: 20 * time.Second}
	songs := known(privateSong("7", "七"), privateSong("8", "八"))
	loaded := func(follow int, err error) {
		var tracks []music.Track
		if err == nil {
			tracks = []music.Track{songs["7"], songs["8"]}
		}
		a.togetherLoaded(tg.gen, tg.loads, follow, theirs, map[string]music.Track{}, tracks, err, false, time.Now())
	}

	a.togetherFollow(tg.gen, theirs, false)
	wait(t, asked, "the room's songs")
	loaded(tg.follows, errors.New("timeout"))
	if !tg.behind || tg.missed != 1 {
		t.Fatalf("behind %v, missed %d", tg.behind, tg.missed)
	}
	a.pl.Hold(40 * time.Second) // a seek of the old song
	a.togetherNoteLocal()
	if got := reports(a); len(got) != 0 {
		t.Fatalf("the room was told %+v of a song it does not play", got)
	}
	if l := a.togetherForPoll(); l.Song != "8" {
		t.Fatalf("beats for %q, want the room's song 8", l.Song)
	}

	// Another command came meanwhile: this load is behind it.
	a.togetherFollow(tg.gen, &together.Follow{Command: true, Song: "7", Position: time.Second}, false)
	loaded(1, nil)
	if roomSong(a.pl.Current()) != "1" || !tg.behind {
		t.Fatalf("a load gone past was played: %v", a.pl.Current().Name)
	}
	loaded(tg.follows, nil)
	if roomSong(a.pl.Current()) != "8" || tg.behind || a.pl.Position() != 20*time.Second {
		t.Fatalf("not in step: %v at %v", a.pl.Current().Name, a.pl.Position())
	}

	// A song the listener picks while a list loads is the room's.
	reports(a)
	theirs.Queue = []string{"5", "6"}
	a.togetherFollow(tg.gen, theirs, false)
	wait(t, asked, "the room's songs")
	follow := tg.follows
	a.pl.Jump(0)
	a.togetherNoteLocal()
	if got := reports(a); len(got) != 1 || got[0].l.Song != "7" {
		t.Fatalf("told %+v, want song 7", got)
	}
	loaded(follow, nil)
	if roomSong(a.pl.Current()) != "7" {
		t.Fatal("the room's list replaced what the listener picked")
	}
}

// The other member changes the list the song here plays in. Until it is loaded,
// what the listener does to the song is told all the same, in that list, and
// is not undone as the list comes.
func TestTogetherToldWhileItsListLoads(t *testing.T) {
	details := roomDetails
	defer func() { roomDetails = details }()
	roomDetails = func(string, []string) ([]music.Track, error) { return nil, nil }
	songs := known(privateSong("1", "一"), privateSong("2", "二"), privateSong("9", "九"))
	for _, c := range []struct {
		name  string
		f     together.Follow
		tells bool
	}{
		{"its list", together.Follow{Queue: []string{"1", "9", "2"}, Mode: music.RoomOrderLoop}, true},
		{"its list, played again", together.Follow{Queue: []string{"1", "9", "2"}, Mode: music.RoomOrderLoop, Command: true, Song: "1", Position: 11 * time.Second}, true},
		{"another list, its song to come", together.Follow{Queue: []string{"9", "2"}, Mode: music.RoomOrderLoop}, false},
		{"another song", together.Follow{Queue: []string{"1", "9", "2"}, Mode: music.RoomOrderLoop, Command: true, Song: "9"}, false},
	} {
		a := togetherTestApp(2)
		tg := &a.together
		a.togetherFollow(tg.gen, &c.f, false)
		a.pl.Hold(40 * time.Second)
		a.togetherNoteLocal()
		got := reports(a)
		if !c.tells {
			if len(got) != 0 {
				t.Errorf("%s: told %+v", c.name, got)
			}
			continue
		}
		if len(got) != 1 || !got[0].seek || got[0].l.Song != "1" || !slices.Equal(got[0].l.Queue, c.f.Queue) {
			t.Errorf("%s: told %+v, want the seek, in the room's list", c.name, got)
		}
		a.togetherLoaded(tg.gen, tg.loads, tg.follows, &c.f, map[string]music.Track{}, []music.Track{songs["1"], songs["2"], songs["9"]}, nil, false, time.Now())
		if tg.behind || len(a.pl.Queue()) != 3 || roomSong(a.pl.Current()) != "1" || a.pl.Position() != 40*time.Second {
			t.Errorf("%s: then %d songs, %s at %v", c.name, len(a.pl.Queue()), roomSong(a.pl.Current()), a.pl.Position())
		}
	}
}

// Of lists changed one after another only the last one's load counts: those
// before it neither play nor have the room asked again.
func TestTogetherOnlyTheLastLoadCounts(t *testing.T) {
	details := roomDetails
	defer func() { roomDetails = details }()
	roomDetails = func(string, []string) ([]music.Track, error) { return nil, nil }
	a := togetherTestApp(2)
	tg := &a.together
	one := &together.Follow{Queue: []string{"1", "8"}, Mode: music.RoomOrderLoop}
	two := &together.Follow{Queue: []string{"1", "8", "9"}, Mode: music.RoomOrderLoop}
	a.togetherFollow(tg.gen, one, true)
	a.togetherFollow(tg.gen, two, false)
	tracks := []music.Track{privateSong("1", "一"), privateSong("8", "八"), privateSong("9", "九")}
	a.togetherLoaded(tg.gen, 1, 1, one, map[string]music.Track{}, nil, errors.New("timeout"), true, time.Now())
	if !tg.behind || tg.missed != 0 || !tg.fresh || len(a.pl.Queue()) != 3 {
		t.Fatalf("behind %v, missed %d, fresh %v, %d songs", tg.behind, tg.missed, tg.fresh, len(a.pl.Queue()))
	}
	a.togetherLoaded(tg.gen, 2, 2, two, map[string]music.Track{}, tracks, nil, false, time.Now())
	if tg.behind || len(a.pl.Queue()) != 3 || a.pl.Queue()[2].ID != "9" {
		t.Fatalf("behind %v, queue %+v", tg.behind, a.pl.Queue())
	}
}

// While the room is slow, the last of what the listener did is what waits.
func TestTogetherKeepsTheLastReport(t *testing.T) {
	a := togetherTestApp(1)
	a.together.sent = make(chan togetherReport, 1)
	for i := 1; i <= 20; i++ {
		a.pl.Hold(time.Duration(10+i*5) * time.Second)
		a.togetherNoteLocal()
	}
	if got := reports(a); len(got) != 1 || !got[0].seek || got[0].l.Position != 110*time.Second {
		t.Fatalf("waiting: %+v, want the seek to 110 s", got)
	}
}

// Going to a song of another list, the other member tells the room of the
// list first. Until the song is told as well, what plays here plays on.
func TestTogetherListBeforeItsSong(t *testing.T) {
	list := &together.Follow{Queue: []string{"2", "3"}, Mode: music.RoomOrderLoop}
	a, loads := togetherLoadingApp(t)
	tr := loads.tracks
	at := a.pl.Position()
	a.togetherPlay(list, known(tr[1], tr[2]), false)
	if playsNow(a) != 1 || a.pl.Position() != at || !a.together.behind || len(reports(a)) != 0 {
		t.Fatalf("song %d at %v, behind %v", playsNow(a), a.pl.Position(), a.together.behind)
	}
	a.togetherPlay(&together.Follow{Queue: list.Queue, Mode: list.Mode, Command: true, Song: "3", Playing: true, Position: time.Second}, known(tr[1], tr[2]), false)
	loads.settle(t, a, 1)
	if playsNow(a) != 3 || a.together.behind || len(a.pl.Queue()) != 2 || len(reports(a)) != 0 {
		t.Errorf("then song %d of %d, behind %v", playsNow(a), len(a.pl.Queue()), a.together.behind)
	}

	// No song comes with it still: what plays here goes on, in their list.
	for _, mode := range []string{music.RoomOrderLoop, music.RoomRandom} {
		a, loads = togetherLoadingApp(t)
		at = a.pl.Position()
		f := &together.Follow{Queue: []string{"2", "3"}, Shuffled: []string{"3", "2"}, Mode: mode}
		a.togetherPlay(f, known(tr[1], tr[2]), false)
		a.togetherPlay(f, known(tr[1], tr[2]), false)
		if playsNow(a) != 1 || a.pl.Position() != at || a.together.behind || len(a.pl.Queue()) != 3 || a.pl.Shuffle() != (mode == music.RoomRandom) {
			t.Errorf("%s: song %d of %d at %v", mode, playsNow(a), len(a.pl.Queue()), a.pl.Position())
		}
	}
}

// The next song and back again, before the room is told of either: it is
// told that there was more than the one it hears of.
func TestTogetherTellsOfMerged(t *testing.T) {
	a, loads := togetherLoadingApp(t)
	a.together.sent = make(chan togetherReport, 1)
	a.pl.Jump(1)
	loads.settle(t, a, 1)
	a.pl.Jump(0)
	loads.settle(t, a, 1)
	if r := reports(a); len(r) != 1 || !r[0].merged || r[0].l.Song != "1" {
		t.Errorf("told %+v", r)
	}
}
