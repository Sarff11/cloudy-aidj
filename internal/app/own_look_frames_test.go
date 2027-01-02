package app

import (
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

// With NM_FRAMES set, saves the fields, switches, buttons and pickers that
// took the framework's look before, to look at.
func TestOwnLookFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, dark := range []bool{false, true} {
		suffix := "-light"
		if dark {
			suffix = "-dark"
		}
		save := func(name string, tt *ui.Tester) {
			t.Helper()
			tt.SetScale(2)
			for range 3 {
				tt.Advance(500 * time.Millisecond)
				tt.Frame()
			}
			f, err := os.Create(filepath.Join(dir, name+suffix+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
		show := func(name string, set func(a *app)) (*app, *ui.Tester) {
			a := editTestApp()
			set(a)
			tt := ui.NewTester(a.view, 1200, 800)
			tt.SetDark(dark)
			save(name, tt)
			return a, tt
		}
		for _, err := range []string{"", "Cookie 无效或已过期，请重新复制 MUSIC_U"} {
			a := editTestApp()
			a.profile = nil
			a.login.open = true
			tt := ui.NewTester(a.view, 1200, 800)
			tt.SetDark(dark)
			tt.Advance(time.Second)
			tt.Frame()
			a.showCookieLogin()
			a.login.cookieText, a.login.cookieErr = "MUSIC_U=0123456789abcdef", err
			a.redraw()
			save("cookie"+strings.Repeat("-err", min(len(err), 1)), tt)
		}
		show("plugin-add", func(a *app) { a.pluginUI.adding = true })
		_, about := show("feedback", func(a *app) {
			a.settingsView.open, a.settingsView.tab, a.feedback.open = true, settingsAbout, true
		})
		about.Scroll(ui.Point{X: 760, Y: 600}, 0, 400)
		save("feedback", about)
		show("lyrics", func(a *app) { a.openLyricDownload(music.Track{Name: "一张相片"}) })
		show("accent", func(a *app) {
			a.settings.Accent = "#3D7BD9"
			a.settingsView.accentDraft = accentPick{open: true, color: s.Hex("#3D7BD9")}
		})
		show("retry", func(a *app) {
			ref := neteaseRef(77)
			a.route = route{page: pageAlbum, ref: ref}
			a.albums[ref] = &albumData{err: "专辑加载失败，请检查网络"}
		})
		_, p, _ := settingsPluginApp(t)
		show("plugin-remove", func(a *app) { a.pluginUI.removing, a.pluginUI.removeTarget = true, p })

		show("ask-lyrics", func(a *app) {
			a.askNow(overwriteQuestion(`D:\音乐\歌词`, []string{"林宥嘉 - 一张相片-原词.lrc", "林宥嘉 - 一张相片-翻译.lrc"}), func(bool) {})
		})
		show("ask-web", func(a *app) {
			a.askNow(webSignInQuestion("qqmusic", "QQ 音乐", "y.qq.com", "y.qq.com"), func(bool) {})
		})
		b, tt := show("menu-base", func(a *app) { a.pluginUI.adding, a.pluginUI.repo = true, "nya-owo/cloudy-netease" })
		tt.Key(ui.Cmd, ui.KeyA)
		if err := tt.RightClick("GitHub 仓库"); err != nil {
			t.Fatal(err)
		}
		save("menu-field", tt)
		if !b.menu.open || !b.pluginUI.adding {
			t.Errorf("menu open %v over the dialog %v", b.menu.open, b.pluginUI.adding)
		}

		// The desktop lyrics' panel is a window of its own.
		d := editTestApp()
		d.desk.more.pick = true
		dt := ui.NewTester(d.deskMoreView, deskMoreW+2*deskMoreEdge, 1900)
		dt.Frame()
		save("desk", dt)
		hex, _ := dt.Find("HEX")
		dt.RightClickAt(ui.Point{X: hex.X + hex.W/2, Y: hex.Y + hex.H + 18})
		save("menu-desk", dt)
		c, ct, _ := coverApp(t)
		ct.SetDark(dark)
		best := music.Comment{ID: "8", Text: "这首歌陪我走过了整个冬天", Likes: 2048}
		best.Author = "晚风"
		c.comments = commentState{track: neteaseKey(2), source: music.NetEase, thread: "R_SO_4_2", loaded: true, total: 1, hot: []music.Comment{best}}
		c.npComments = true
		c.redraw()
		save("comment", ct)
		words, _ := ct.Find(best.Text)
		ct.RightClickAt(ui.Point{X: words.X + 40, Y: words.Y + words.H/2})
		save("menu-comment", ct)
		a := newTestApp()
		a.playlistFilter = 3
		a.filteredPlaylists[3] = &playlistBrowseData{err: "歌单加载失败"}
		tt = ui.NewTester(func() {
			a.liveHere()
			c := ui.Current()
			a.pal = paletteFor(c.Theme())
			light, night := ui.LightTheme(), ui.DarkTheme()
			light.Font, night.Font = a.fontFamily(), a.fontFamily()
			c.SetThemes(light, night)
			c.Root().Style(s.Background(s.LightDark(s.Hex("#FFFFFF"), s.Hex("#161618"))))
			ui.Column().Style(s.Padding(20, pagePad), s.Width(800)).Children(func() {
				a.recommendedPlaylists()
				a.pageFoot(func() *paged { return &paged{more: true, err: "后面的没加载出来"} }, func() {})
				ui.Column().Style(centered, s.Gap(12), s.Height(140)).Children(func() {
					ui.Text(a.missingSource("查看评论")).Style(s.FontSize(13), s.TextColor(pal.muted))
					a.addSourceButton()
				})
			})
		}, 800, 420)
		tt.SetDark(dark)
		save("buttons", tt)
	}
}
