package app

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// barPixels are the pixels scroll bars take in tt's view: what differs
// between the view with every bar shown and with none, and goes back.
func barPixels(t *testing.T, name string, tt *ui.Tester) []image.Point {
	t.Helper()
	shot := func(always bool) *image.RGBA {
		tt.SetPreferences(ui.Preferences{AlwaysShowScrollbars: always, ReduceMotion: true})
		for range 3 {
			tt.Advance(700 * time.Millisecond)
			tt.Frame()
		}
		return tt.Image()
	}
	tt.MoveTo(ui.Point{X: 1, Y: 1})
	shot(false) // what the preferences change comes to rest
	off, on, again := shot(false), shot(true), shot(false)
	if dir := os.Getenv("NM_FRAMES"); dir != "" {
		f, err := os.Create(filepath.Join(dir, "lane-"+name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		png.Encode(f, on)
	}
	var bar []image.Point
	b := on.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if c := off.RGBAAt(x, y); c != on.RGBAAt(x, y) && c == again.RGBAAt(x, y) {
				bar = append(bar, image.Pt(x, y))
			}
		}
	}
	return bar
}

// No scroll bar lies over the rows it scrolls: each keeps a lane of its own.
// The menus' lay over what their rows say at the right, and the end of the
// row under the pointer (the owner, 2026-12-31).
func TestScrollBarsKeepOffRows(t *testing.T) {
	songs := func(n int) (list []music.Track) {
		for i := range n {
			list = append(list, fixtureTrack(int64(100+i), music.Track{Name: fmt.Sprintf("第 %d 首", i+1), Artists: []music.Artist{{Name: "某人"}}, Duration: 200000}))
		}
		return list
	}
	open := func(a *app, w, h float32) *ui.Tester {
		tt := ui.NewTester(a.view, w, h)
		tt.Advance(time.Second)
		tt.Frame()
		return tt
	}
	click := func(t *testing.T, tt *ui.Tester, label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	playing := func(n int) *app {
		a := newTestApp()
		a.settings = defaultSettings()
		a.pl.Cue(songs(n))
		a.pl.SetLyrics(nil)
		return a
	}
	messages := func(t *testing.T) (*app, *ui.Tester) {
		a, _ := privateTestApp(t)
		for i := range 20 {
			u := music.User{ID: fmt.Sprint(91000 + i), Name: fmt.Sprintf("联系人 %d", i)}
			a.dm.contacts = append(a.dm.contacts, music.Conversation{User: u, Summary: "摘要", Time: 1794801600000})
		}
		chat := a.dm.chats["90002"]
		for i := range 40 {
			id, text := fmt.Sprint(i+1), fmt.Sprintf("消息 %d", i)
			chat.messages = append(chat.messages, music.PrivateMessage{ID: id, Key: id, From: music.User{ID: "90001"}, To: chat.user, Time: 1794801600000, Text: text, EchoText: text})
		}
		a.openPrivateMessages(&chat.user)
		tt := open(a, 1180, 700)
		privateShowContents(tt)
		return a, tt
	}
	for _, c := range []struct {
		name string
		rows []string // how what the bar must keep off starts
		show func(t *testing.T) *ui.Tester
	}{
		{"menu", []string{"音效", "音质", "再听一遍", "复制", "下载", "添加到"}, func(t *testing.T) *ui.Tester {
			a := playing(1)
			a.nowPlaying = true
			tt := open(a, 1200, 380)
			click(t, tt, "更多")
			return tt
		}},
		{"queue", []string{"第 "}, func(t *testing.T) *ui.Tester {
			tt := open(playing(40), 1200, 700)
			click(t, tt, "播放列表")
			return tt
		}},
		{"np-queue", []string{"第 "}, func(t *testing.T) *ui.Tester {
			a := playing(40)
			a.nowPlaying, a.npPane = true, paneQueue
			return open(a, 1200, 700)
		}},
		{"settings", []string{"设置分类："}, func(t *testing.T) *ui.Tester {
			a := playing(1)
			a.settingsView.open = true
			return open(a, 1200, 420)
		}},
		{"downloads", []string{"等待 "}, func(t *testing.T) *ui.Tester {
			a := queueTestApp()
			for i := range 30 {
				a.dl.queue.waiting = append(a.dl.queue.waiting, fixtureTrack(int64(50+i), music.Track{Name: fmt.Sprintf("等待 %d", i)}))
			}
			return open(a, 1200, 700)
		}},
		{"tray", []string{"播放", "下一首", "上一首", "退出", "设置"}, func(t *testing.T) *ui.Tester {
			a, _ := trayPopupFixture(t)
			a.pl.Cue(songs(1))
			tt := ui.NewTester(a.trayPopupView, trayPopupWidth, 300)
			tt.Frame()
			return tt
		}},
		{"mini-queue", []string{"第 "}, func(t *testing.T) *ui.Tester {
			tt := ui.NewTester(playing(40).miniMoreView, miniMoreW+2*deskMoreEdge, miniMoreH+2*deskMoreEdge)
			tt.Frame()
			return tt
		}},
		{"messages", []string{"会话：", "消息 ", "查看主页"}, func(t *testing.T) *ui.Tester {
			_, tt := messages(t)
			return tt
		}},
		{"stickers", []string{"表情组 ", "插入"}, func(t *testing.T) *ui.Tester {
			a, tt := messages(t)
			for i := range 12 {
				a.dm.stickers.groups = append(a.dm.stickers.groups, music.StickerGroup{ID: fmt.Sprint(i + 1), Name: fmt.Sprintf("表情组 %d", i)})
			}
			a.dm.stickers.emoji = true
			a.redraw()
			tt.Frame()
			click(t, tt, "平台表情")
			return tt
		}},
		{"board", []string{"安装", "以后再说"}, func(t *testing.T) *ui.Tester {
			a := playing(1)
			a.whatsNew = whatsNewState{open: true, version: "1.5.5", group: true, plugin: true, notes: strings.Repeat("- 新功能\n", 40)}
			return open(a, 1200, 420)
		}},
		{"comments", []string{"评论者"}, func(t *testing.T) *ui.Tester {
			a, tt, _ := coverApp(t)
			var hot []music.Comment
			for i := range 20 {
				cm := music.Comment{ID: fmt.Sprint(i + 1), Text: "这首歌陪我走过了整个冬天", Likes: 2048}
				cm.Author = fmt.Sprintf("评论者 %d", i)
				hot = append(hot, cm)
			}
			a.comments = commentState{track: neteaseKey(2), source: music.NetEase, thread: "R_SO_4_2", loaded: true, total: 20, hot: hot}
			a.npComments = true
			a.redraw()
			return tt
		}},
		{"album-index", []string{"专辑 "}, func(t *testing.T) *ui.Tester {
			a := playing(1)
			ref := neteaseRef(7)
			list := songs(30)
			for i := range list {
				list[i].Album = music.Album{ID: fmt.Sprint(i + 1), Name: fmt.Sprintf("专辑 %d", i)}
			}
			a.playlists[ref] = new(fixtureList(music.Playlist{ID: "7", Name: "歌单", Tracks: list, TrackCount: 30}))
			a.open(route{page: pagePlaylist, ref: ref})
			tt := open(a, 1200, 700)
			a.plView.sort, a.plView.indexOpen = sortAlbum, true
			a.redraw()
			return tt
		}},
		{"desk-fonts", []string{"默认", "Font "}, func(t *testing.T) *ui.Tester {
			a := deskTestApp("夜空中最亮的星")
			tt := ui.NewTester(a.deskMoreView, deskMoreW+2*deskMoreEdge, 1900)
			tt.Advance(time.Second)
			click(t, tt, "桌面歌词字体")
			return tt
		}},
		{"days", []string{"11/"}, func(t *testing.T) *ui.Tester {
			a := playing(1)
			a.profile = &music.Account{ID: "1", Name: "me"}
			a.hist = historyDaily{forUser: 1, asked: true, date: "2026-11-19", songs: songs(3)}
			for d := 19; d > 0; d-- {
				a.hist.days = append(a.hist.days, fmt.Sprintf("2026-11-%02d", d))
			}
			a.open(route{page: pageHistoryDaily})
			return open(a, 1000, 700)
		}},
		{"filters", []string{"歌单分类："}, func(t *testing.T) *ui.Tester {
			a := newTestApp()
			tt := ui.NewTester(func() {
				a.liveHere()
				a.pal = paletteFor(ui.Current().Theme())
				ui.Column().Style(s.Width(420), s.Padding(20)).Children(a.playlistFilterMenu)
			}, 420, 120)
			tt.Frame()
			return tt
		}},
		{"login", []string{"源 "}, func(t *testing.T) *ui.Tester {
			a := newTestApp()
			tt := ui.NewTester(func() {
				a.liveHere()
				a.pal = paletteFor(ui.Current().Theme())
				var list []loginSource
				for i := range 14 {
					list = append(list, loginSource{id: fmt.Sprint(i), name: fmt.Sprintf("源 %d", i), status: "未登录"})
				}
				a.login.pick = "0"
				ui.Row().Style(s.Height(400), s.Align(s.Stretch)).Children(func() { a.loginColumn(a.inkOn(false), list) })
			}, 260, 400)
			tt.Frame()
			return tt
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			tt := c.show(t)
			defer tt.Close()
			bar := barPixels(t, c.name, tt)
			if len(bar) < 60 {
				t.Fatalf("no bar shows, %d pixels", len(bar))
			}
			seen := 0
			for _, el := range tt.AccessAll() {
				if el.Bounds.W <= 0 || el.Bounds.H <= 0 || el.Bounds.H > 200 || el.Bounds.W > 800 {
					continue // out of view, or of the page behind the pane
				}
				for _, row := range c.rows {
					if !strings.HasPrefix(el.Name, row) {
						continue
					}
					seen++
					r, over := el.Bounds, 0
					for _, p := range bar {
						if x, y := float32(p.X)+.5, float32(p.Y)+.5; x > r.X && x < r.X+r.W && y > r.Y && y < r.Y+r.H {
							over++
						}
					}
					if over > 0 {
						t.Errorf("a bar lies over %q at %+v, %d pixels of it", el.Name, r, over)
					}
				}
			}
			if seen < 2 {
				t.Errorf("only %d of the rows among %q", seen, tt.Texts())
			}
		})
	}
}
