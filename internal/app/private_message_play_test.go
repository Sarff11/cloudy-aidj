package app

import (
	"bytes"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/local"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/picture"
)

func privateViewPixels(tt *ui.Tester, r ui.Rect) []byte {
	im := tt.Image()
	var pixels []byte
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			p := im.RGBAAt(x, y)
			pixels = append(pixels, p.R, p.G, p.B, p.A)
		}
	}
	return pixels
}

// Only cover hover reveals the centered play control; one click starts one lookup and never sends a message.
func TestPrivateCoverPlayInteraction(t *testing.T) {
	old := albumDetail
	defer func() { albumDetail = old }()
	called := make(chan int64, 4)
	var calls atomic.Int32
	albumDetail = func(ref music.Ref) (*music.AlbumPage, error) {
		id := nid(ref.ID)
		calls.Add(1)
		called <- id
		return nil, errors.New("synthetic offline")
	}
	a := privateCardApp(t)
	coverURL := "https://p1.music.126.net/synthetic-r6.jpg"
	a.art.add(picture.Sized(coverURL, 120), &artwork{bmp: ui.NewBitmap(coverTestImage()), used: time.Now(), size: 1})
	a.dm.chats["90002"].messages = []music.PrivateMessage{{ID: "1", To: music.User{System: true}, Key: "1", From: music.User{ID: "90002"},
		Text: "合成分享附言", Media: &music.MessageMedia{Kind: "album", ID: "88", Title: "合成分享专辑", CoverURL: coverURL}}}
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetDark(true)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Advance(time.Second)
	cover, ok := tt.Find("分享封面")
	if !ok {
		t.Fatal("missing cover")
	}
	before := privateViewPixels(tt, cover)
	body, _ := tt.Find("合成分享附言")
	tt.MoveTo(ui.Point{X: body.X + body.W/2, Y: body.Y + body.H/2})
	tt.Advance(time.Second)
	if !bytes.Equal(before, privateViewPixels(tt, cover)) || calls.Load() != 0 {
		t.Fatal("body hover showed the play overlay or loaded playback data")
	}
	tt.MoveTo(ui.Point{X: cover.X + 3, Y: cover.Y + 3})
	tt.Advance(time.Second)
	if bytes.Equal(before, privateViewPixels(tt, cover)) {
		t.Fatal("cover hover did not reveal the play overlay")
	}
	button, ok := tt.Find("播放分享专辑")
	if !ok || abs32(button.X+button.W/2-cover.X-cover.W/2) > 0.1 || abs32(button.Y+button.H/2-cover.Y-cover.H/2) > 0.1 || button.W > cover.W {
		t.Fatal("play button is not centered within the small cover")
	}
	if dir := os.Getenv("NM_FRAMES"); dir != "" {
		f, err := os.Create(filepath.Join(dir, "hover-play-r6.png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	tt.MoveTo(ui.Point{X: button.X + button.W/2, Y: button.Y + button.H/2})
	tt.Frame()
	hover := privateViewPixels(tt, cover)
	if err := tt.Click("播放分享专辑"); err != nil {
		t.Fatal(err)
	}
	select {
	case id := <-called:
		if id != 88 {
			t.Fatal("played wrong resource")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("click did not start metadata worker")
	}
	req := a.dm.play
	if req == nil {
		t.Fatal("click did not record its play intent")
	}
	// A pending lookup used to dim the button under a stationary pointer.
	tt.Advance(50 * time.Millisecond)
	if !bytes.Equal(hover, privateViewPixels(tt, cover)) {
		t.Fatal("the pending play request changed the hovered button")
	}
	_ = tt.Click("播放分享专辑")
	a.playPrivateMedia(music.MessageMedia{Kind: "album", ID: "88"})
	if calls.Load() != 1 || a.dm.play != req || a.dm.selected != "90002" || a.dm.chats["90002"].sending || a.route.page == pageUser {
		t.Fatal("play click repeated or triggered a chat/profile action")
	}
	a.privatePlayAnswered(req, nil, errors.New("offline"))
	a.redraw()
	tt.Frame()
	tt.Advance(50 * time.Millisecond)
	if !bytes.Equal(hover, privateViewPixels(tt, cover)) {
		t.Fatal("finishing the play request changed the hovered button")
	}
	tt.MoveTo(ui.Point{X: 0, Y: 0})
	tt.Advance(time.Second)
	if !bytes.Equal(before, privateViewPixels(tt, cover)) {
		t.Fatal("play overlay did not hide on pointer exit")
	}
	for i, msg := range []music.PrivateMessage{{Media: &music.MessageMedia{Kind: "album", Title: "缺少资源编号"}}, {Text: "纯文字没有播放操作", EchoText: "纯文字没有播放操作"}} {
		old := a.dm.chats["90002"].messages[0]
		// A message never changes: another one takes the place.
		id := sid(int64(900 + i))
		msg.ID, msg.Key, msg.Time, msg.From, msg.To = id, id, old.Time, old.From, old.To
		a.dm.chats["90002"].messages[0] = msg
		a.dm.chats["90002"].historyRows = nil
		a.redraw()
		tt.Frame()
		if tt.Click("播放分享专辑") == nil || a.dm.play != nil || calls.Load() != 1 {
			t.Fatal("plain text or ID-less share exposed a play action")
		}
	}
}

// A small cover is keyboard playable, and the same animation settles after hover and exit.
func TestPrivateCoverPlayKeyboardAndMotion(t *testing.T) {
	a, _ := privateTestApp(t)
	a.dm.open = true
	a.pl.Cue([]music.Track{{Source: music.Local, ID: "0", Name: "原曲"}})
	a.albums[neteaseRef(89)] = &albumData{album: privateAlbum("89", nil)}
	old := albumDetail
	defer func() { albumDetail = old }()
	called := make(chan int64, 2)
	albumDetail = func(ref music.Ref) (*music.AlbumPage, error) {
		id := nid(ref.ID)
		called <- id
		return nil, errors.New("offline")
	}
	media := music.MessageMedia{Kind: "album", ID: "89"}
	tt := ui.NewTester(func() {
		a.liveHere()
		c := ui.Current()
		a.pal = paletteFor(c.Theme())
		ui.Box().Style(s.Padding(24)).Children(func() { a.privateMediaCover(media) })
	}, 160, 140)
	tt.Frame()
	tt.MoveTo(ui.Point{X: 25, Y: 25})
	tt.Advance(2 * time.Second)
	tt.MoveTo(ui.Point{X: 150, Y: 130})
	tt.Advance(2 * time.Second)
	tt.Frame()
	if tt.FrameRequested() {
		t.Fatal("cover kept requesting frames after hover ended")
	}
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("播放分享专辑") {
		t.Fatal("play button cannot receive keyboard focus")
	}
	for _, key := range []ui.Key{ui.KeySpace, ui.KeyEnter} {
		tt.Key(0, key)
		select {
		case <-called:
		case <-time.After(3 * time.Second):
			t.Fatalf("%v did not start playback lookup", key)
		}
		a.privatePlayAnswered(a.dm.play, nil, errors.New("offline"))
		a.redraw()
		tt.Frame()
	}
}

// Each share kind uses its real catalog detail route and keeps album/playlist order, never a cover summary.
func TestPrivatePlayResourceRoutes(t *testing.T) {
	oldSongs, oldAlbum, oldPlaylist := trackDetails, albumDetail, fetchPlaylist
	defer func() { trackDetails, albumDetail, fetchPlaylist = oldSongs, oldAlbum, oldPlaylist }()
	trackDetails = func(source string, ids []string) ([]music.Track, error) {
		if source != "netease" || len(ids) != 1 || ids[0] != "91" {
			t.Fatal("incorrect single-song lookup")
		}
		return []music.Track{privateSong("999", ""), privateSong("91", "")}, nil
	}
	albumDetail = func(ref music.Ref) (*music.AlbumPage, error) {
		id := nid(ref.ID)
		if id != 92 {
			t.Fatal("incorrect album lookup")
		}
		return privateAlbum(ref.ID, []music.Track{privateSong("6", ""), privateSong("3", "")}), nil
	}
	fetchPlaylist = func(ref music.Ref) (*music.Playlist, error) {
		id := nid(ref.ID)
		if id != 93 {
			t.Fatal("incorrect full playlist lookup")
		}
		return privatePlaylist(ref.ID, []music.Track{privateSong("7", ""), privateSong("2", "")}), nil
	}
	for _, tc := range []struct {
		kind string
		id   int64
		want []int64
	}{{"song", 91, []int64{91}}, {"album", 92, []int64{6, 3}}, {"playlist", 93, []int64{7, 2}}} {
		got, err := privateMediaTracks(tc.kind, accountRef(sid(tc.id)))
		if err != nil || len(got) != len(tc.want) {
			t.Fatal("share did not load playable catalog tracks")
		}
		for i, id := range tc.want {
			if trackNum(got[i]) != id {
				t.Fatal("share changed resource or song order")
			}
		}
	}
}

func privatePlayFixture(t *testing.T) (*app, *privatePlayRequest, []music.Track) {
	t.Helper()
	a, _ := privateTestApp(t)
	a.dm.open = true
	a.pl.Cue([]music.Track{{Source: music.Local, ID: "0", Name: "原曲"}})
	req := &privatePlayRequest{key: privateMediaKey{"album", "92"}, account: a.accountGen, epoch: a.dm.epoch,
		queue: a.pl.RadioGeneration(), radio: a.playGen, track: a.pl.Current()}
	a.dm.play = req
	// Non-NetEase, missing local files exercise the real queue synchronously;
	// asynchronous audio/lyrics workers have no network or personal data to read.
	path := filepath.Join(t.TempDir(), "synthetic-missing.mp3")
	blocked := privateSong("1", "不可播")
	blocked.Unavailable, blocked.TakenDown = true, true
	blocked.Extra = []byte(`{"privilege":{"id":0,"st":-1,"pl":0,"cs":false}}`)
	id := strconv.FormatInt(local.FileID(path), 10)
	tracks := []music.Track{blocked, {Source: music.Local, ID: id, Name: "第一首可播", LocalPath: path}, {Source: music.Local, ID: id, Name: "下一首", LocalPath: path}}
	return a, req, tracks
}

// An accepted reply feeds the real ordered player queue, starting at the first playable song.
func TestPrivatePlayQueue(t *testing.T) {
	for _, kind := range []string{"album", "playlist"} {
		a, _, tracks := privatePlayFixture(t)
		a.dm.play = nil
		a.pl.ToggleShuffle()
		if kind == "album" {
			a.albums[neteaseRef(92)] = &albumData{album: privateAlbum("92", tracks)}
		} else {
			a.playlists[neteaseRef(92)] = privatePlaylist("92", tracks)
		}
		a.playPrivateMedia(music.MessageMedia{Kind: kind, ID: "92"})
		if a.dm.play != nil || a.pl.Shuffle() || len(a.pl.Queue()) != 3 || a.pl.Current().Name != "第一首可播" || a.pl.Queue()[2].Name != "下一首" {
			t.Fatal("share did not reuse the full list and replace the real queue in original order")
		}
	}
}

// Errors, empty rights, newer selections and account/pane changes cannot replace what the listener chose.
func TestPrivatePlayRejectedReplies(t *testing.T) {
	for _, change := range []string{"network", "empty", "rights", "new-share", "switch-song", "pause", "radio-intent", "account", "close"} {
		t.Run(change, func(t *testing.T) {
			a, req, tracks := privatePlayFixture(t)
			var err error
			switch change {
			case "network":
				err = errors.New("private server error must not be shown")
			case "empty":
				tracks = nil
			case "rights":
				tracks = tracks[:1]
			case "new-share":
				a.dm.play = &privatePlayRequest{}
			case "switch-song":
				a.pl.Cue([]music.Track{{Source: music.Local, ID: "0", Name: "后来选择"}})
			case "pause":
				a.pl.Hold(0)
			case "radio-intent":
				a.requestRadio("synthetic-station")
			case "account":
				a.accountGen++
			case "close":
				a.closePrivateMessages()
			}
			current := a.pl.Current()
			a.privatePlayAnswered(req, tracks, err)
			if a.pl.Current() != current || len(a.pl.Queue()) != 1 {
				t.Fatal("rejected result took over playback")
			}
			if (change == "network" || change == "empty" || change == "rights") && (a.toast == "" || a.toast == errString(err)) {
				t.Fatal("failure was silent or exposed the raw error")
			}
		})
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
