package app

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/audio"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/testmusic"
)

// Global glass takes effect only after confirmation, and can be turned off
// directly. Cancelling the prompt keeps the previous setting.
func TestGlobalGlassRequiresConfirmation(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsView.open, a.settingsView.tab = true, settingsAppearance
	a.settingsView.materialOpen = true
	tt := ui.NewTester(a.view, 1000, 1200)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("切换全局液态玻璃")
	if !a.settingsView.confirmGlass || a.settings.GlobalGlass {
		t.Fatal("enabling glass should wait for confirmation")
	}
	click("取消")
	if a.settingsView.confirmGlass || a.settings.GlobalGlass || !a.settingsView.open {
		t.Fatal("cancelling should leave settings open with global glass off")
	}
	click("切换全局液态玻璃")
	click("确认开启")
	if a.settingsView.confirmGlass || !a.settings.GlobalGlass || !loadSettingsFrom(a.settings.path).GlobalGlass {
		t.Fatal("confirmation should apply and save global glass")
	}
	click("切换全局液态玻璃")
	if a.settingsView.confirmGlass || a.settings.GlobalGlass || loadSettingsFrom(a.settings.path).GlobalGlass {
		t.Fatal("disabling should apply and save directly")
	}
}

// The material's segment asks for the global glass as its switch does, though
// what it picks changes nothing else.
func TestGlassSegmentAsks(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsView.open, a.settingsView.tab = true, settingsAppearance
	tt := ui.NewTester(a.view, 1000, 1200)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	for _, label := range []string{"液态玻璃", "确认开启"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	if !a.settings.GlobalGlass {
		t.Fatal("the glass confirmed is not on")
	}
}

// Switching categories keeps edited settings and each category's scroll position.
func TestSettingsCategoryNavigation(t *testing.T) {
	asked := make(chan struct{}, 1)
	defer fakeUpdateCheck(asked)()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open, a.updates = true, true
	tt := ui.NewTester(a.view, 1000, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	choose := func(label string, want settingsCategory) {
		t.Helper()
		if err := tt.Click("设置分类：" + label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.settingsView.tab != want {
			t.Fatalf("%s opened category %d", label, a.settingsView.tab)
		}
	}
	toggle := func(label, desc string) {
		t.Helper()
		// What a row has to say is under its card, or a tooltip: the row
		// is its name.
		_ = desc
		title, ok1 := tt.Find(label)
		pane, ok3 := tt.Find(settingsCategories[a.settingsView.tab].label + "设置项")
		if !ok1 || !ok3 {
			t.Fatalf("the %s control is not in this category", label)
		}
		tt.ClickAt(ui.Point{X: pane.X + pane.W - 30 - 14 - 22, Y: title.Y + title.H/2})
		tt.Frame()
	}
	choose("外观", settingsAppearance)
	wasAccent := a.settings.AccentCover
	a.settings.AccentCover = !wasAccent
	pane, _ := tt.Find("外观设置项")
	a.redraw()
	tt.Scroll(ui.Point{X: pane.X + 40, Y: pane.Y + pane.H/2}, 0, 320)
	tt.Advance(time.Second)
	tt.Frame()
	at := a.settingsView.scroll[settingsAppearance].Y()
	if at <= 0 {
		t.Fatal("the effects category did not scroll")
	}
	choose("账号", settingsAccount)
	if a.settingsView.scroll[settingsAccount].Y() != 0 || a.settings.AccentCover == wasAccent {
		t.Fatal("switching categories lost the edit or shared the scroll position")
	}
	choose("外观", settingsAppearance)
	if math.Abs(float64(a.settingsView.scroll[settingsAppearance].Y()-at)) > 1 {
		t.Fatal("returning to effects lost its scroll position")
	}
	choose("播放", settingsPlayback)
	choose("关于", settingsAbout)
	// How it updates is under the version.
	scrollAbout := func(dy float32) {
		pane, _ := tt.Find("关于设置项")
		tt.Scroll(ui.Point{X: pane.X + 40, Y: pane.Y + pane.H/2}, 0, dy)
		tt.Advance(time.Second)
		tt.Frame()
	}
	scrollAbout(200)
	toggle("自动安装更新", "后台发现新版本时直接装好，下次打开软件时生效；手动检查仍会先问你")
	if !a.settings.UpdateInstall {
		t.Fatal("the update preference did not change")
	}
	choose("账号", settingsAccount)
	choose("关于", settingsAbout)
	if !a.settings.UpdateInstall {
		t.Fatal("returning to about lost the update preference")
	}
	// 检查更新 is beside the version, at the head of the page.
	scrollAbout(-2000)
	if err := tt.Click("检查更新"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-asked:
	case <-time.After(2 * time.Second):
		t.Fatal("the about category did not check for updates")
	}
}

// With NM_FRAMES set, saves each settings category in both themes, at the
// widest and the narrowest the pane is, whole; NM_PAGE keeps to one of them.
func TestSettingsCategoryFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	save := func(name string, category settingsCategory, dark bool, w, h int, set func(a *app)) {
		if only := os.Getenv("NM_PAGE"); only != "" && !strings.Contains(name, only) {
			return
		}
		a := newTestApp()
		a.settings = defaultSettings()
		a.settingsView.open, a.updates = true, true
		a.settingsView.tab = category
		a.profile = &music.Account{ID: "1", Name: "试听者"}
		a.art.disk = &artDisk{}
		a.cacheUsed, a.otherUsed = 1331<<20, 164<<20
		if set != nil {
			set(a)
		}
		tt := ui.NewTester(a.view, float32(w), float32(h))
		tt.SetDark(dark)
		tt.SetScale(1.5)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		for range 4 {
			tt.Frame()
			tt.Advance(time.Second)
		}
		tt.Frame()
		theme := "light"
		if dark {
			theme = "dark"
		}
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s-%s-%d.png", name, theme, w)))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	for _, dark := range []bool{true, false} {
		for _, w := range []int{1000, 880} {
			for category := settingsAccount; category < settingsCategoryCount; category++ {
				save(settingsCategories[category].label, category, dark, w, 1300, nil)
			}
			for n := soundNormalize; n <= soundOutput; n++ {
				save(fmt.Sprint("播放-", n), settingsPlayback, dark, w, 1300, func(a *app) {
					a.settingsView.sound, a.settings.Effects.On = n, true
					a.settings.setTransition(transitionSmart)
					a.settings.EffectsPreset, a.settings.Effects.Bands = customPreset, [10]float64{-2, -2, -1, 1, 3, 4, 3.5, 1.5, 0, -1}
					a.outputList = outputList{at: time.Now().Add(time.Hour), outs: []audio.Output{
						{ID: "a", Name: "扬声器（Realtek(R) Audio）", Default: true}, {ID: "b", Name: "耳机（USB DAC）"}}}
				})
			}
			save("歌词-1", settingsLyrics, dark, w, 1300, func(a *app) {
				a.settingsView.lyricPlace, a.settings.DeskLyrics, a.settings.TaskbarLyrics = lyricsDesk, true, true
			})
			save("歌词-2", settingsLyrics, dark, w, 1300, func(a *app) {
				a.settings.DeskLyrics, a.settings.DeskVertical, a.settings.DeskStyle, a.settings.LyricPerspective = true, true, "outline", true
			})
			save("歌词-3", settingsLyrics, dark, w, 1000, func(a *app) { a.settings.LyricPerspective, a.settings.LyricTilt = true, 1 })
			save("歌词-4", settingsLyrics, dark, w, 1000, func(a *app) { a.settings.LyricPerspective = true })
			save("播放页-1", settingsNowPlaying, dark, w, 1300, func(a *app) {
				a.settings.Fog, a.settings.FogStyle, a.settings.Smoke, a.settings.NpCalm = true, "aurora", true, true
			})
			save("外观-1", settingsAppearance, dark, w, 1300, func(a *app) { a.settings.GlobalGlass = true })
			save("外观-2", settingsAppearance, dark, w, 1300, func(a *app) {
				s := &a.settings
				s.SidebarGlass, s.MainGlass, s.LiquidGlass, s.GlassPanels, s.BarDocked, s.UIZoom = false, false, false, false, true, 1.3
			})
			save("首页与侧栏-1", settingsHome, dark, w, 1300, func(a *app) { a.homePart = partDeck })
			save("首页与侧栏-2", settingsHome, dark, w, 1300, func(a *app) { a.homePart, a.settings.SidebarSize = partSections, "huge" })
			t.Run("sources", func(t *testing.T) {
				freshStates(t)
				withSources(t)
				sources.Set(&accountStandIn{Source: testmusic.Source{ID: accountSource()}})
				sourcesIn := func(a *app) {
					for _, m := range []string{`{"id":"kuwo","name":"酷我","version":"0.1.0"}`, `{"id":"qq","name":"QQ 音乐","version":"1.0.0","settings":[{"key":"q","label":"默认请求音质","type":"select","options":[{"label":"高","value":"h"}]}]}`, matchPlugin, `{"id":"demo","name":"功能演示","version":"1.0.0","permissions":{"network":["api.example.com"]}}`, `{"id":"long","name":"名字很长很长的一个音源","version":"2.10.0"}`} {
						p := loadPlugin(t, a, m, matchScript+accountScript)
						answered(a, p, nil)
					}
					sourceStates.Store(&map[string]string{"words": "matching", "demo": "off"})
				}
				save("插件-1", settingsPlugins, dark, w, 1000, func(a *app) { sourcesIn(a); a.pluginUI.detail = "qq" })
				save("插件-3", settingsPlugins, dark, w, 1300, func(a *app) {
					sourcesIn(a)
					for i := range 6 {
						loadPlugin(t, a, fmt.Sprintf(`{"id":"more%d","name":"音源 %d","version":"1.0.0"}`, i, i+6), matchScript+accountScript)
					}
				})
				save("插件-2", settingsPlugins, dark, w, 1000, func(a *app) { sourcesIn(a); a.pluginUI.detail = "demo" })
				save("账号-1", settingsAccount, dark, w, 700, func(a *app) { sourcesIn(a) })
				save("账号-2", settingsAccount, dark, w, 700, func(a *app) { a.profile = nil })
			})
			page := func(a *app) {
				a.support.page, a.support.fetched = true, true
				a.redraw()
			}
			save("支持页", settingsAbout, dark, w, 1700, page)
			save("感谢墙", settingsAbout, dark, w, 860, func(a *app) { page(a); a.support.all = true })
		}
	}
}

// Every category opens, and each has something in it.
func TestSettingsEveryCategory(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open, a.updates = true, true
	tt := ui.NewTester(a.view, 1000, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	for i, cat := range settingsCategories {
		if err := tt.Click("设置分类：" + cat.label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.settingsView.tab != settingsCategory(i) {
			t.Fatalf("%s opened category %d", cat.label, a.settingsView.tab)
		}
		if _, ok := tt.Find(cat.label + "设置项"); !ok {
			t.Fatalf("%s shows no settings", cat.label)
		}
	}
	for _, label := range []string{"律动效果", "桌面歌词字号", "歌词字号"} {
		// The desk lyrics' come with their place, chosen in the picture.
		if err := tt.Click("设置分类：歌词"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		_, ok := tt.Find(label)
		if want := label == "歌词字号"; ok != want {
			t.Fatalf("%s shown: %v, with its switch off", label, ok)
		}
	}
}

// The search finds settings in any category, by their words or their
// group's, and says so when nothing matches.
func TestSettingsSearch(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open, a.updates = true, true
	tt := ui.NewTester(a.view, 1000, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	search := func(q string) {
		t.Helper()
		a.settingsView.query = q
		a.redraw()
		tt.Frame()
		tt.Frame()
	}
	search("翻译")
	if !tt.HasText("歌词翻译") || tt.HasText("音量均衡") {
		t.Fatal("searching 翻译 did not find just the translation")
	}
	// Found by what is said of it, a row still looks as on its page: the
	// words stay in its tooltip.
	search("黑胶一样")
	if !tt.HasText("封面旋转") || tt.HasText("播放时播放栏里的封面像黑胶一样转动") {
		t.Fatal("a row found does not look as it does on its page")
	}
	search("缓存")
	if !tt.HasText("歌曲缓存上限") || !tt.HasText("歌曲") || !tt.HasText("下载与缓存") {
		t.Fatal("searching 缓存 did not find the cache under its category")
	}
	// A group's title shows all its rows.
	search("桌面歌词")
	if !tt.HasText("锁定") || !tt.HasText("字号") {
		t.Fatal("searching a group did not show all its rows")
	}
	search("没有这种设置")
	if !tt.HasText("没有找到「没有这种设置」相关的设置") {
		t.Fatal("an empty search said nothing")
	}
	if err := tt.Click("设置分类：播放"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settingsView.query != "" || a.settingsView.tab != settingsPlayback {
		t.Fatal("choosing a category did not leave the search")
	}
}

// Choosing 无限 for either cache limit saves the unbounded setting through the settings control.
func TestSettingsChooseUnlimitedCacheLimits(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsView.open, a.settingsView.tab = true, settingsStorage
	a.art.disk = &artDisk{dir: t.TempDir(), limit: 200 << 20, size: 0}

	tt := ui.NewTester(a.view, 1000, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	chooseUnlimited := func(label string) {
		t.Helper()
		if err := chooseItem(tt, label, "无限"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	chooseUnlimited("歌曲缓存上限")
	if a.settings.CacheMB != cacheUnlimited || loadSettingsFrom(a.settings.path).CacheMB != cacheUnlimited {
		t.Fatal("choosing unlimited did not save the song cache limit")
	}
	chooseUnlimited("图片缓存上限")
	if a.settings.OtherCacheMB != cacheUnlimited || loadSettingsFrom(a.settings.path).OtherCacheMB != cacheUnlimited {
		t.Fatal("choosing unlimited did not save the image cache limit")
	}
}

// The power saver turns the costly effects off and puts them back as they
// were; turning one on by hand leaves it.
func TestPowerSaver(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	s := &a.settings
	s.Fog, s.Smoke = true, false
	s.GlobalGlass, s.SidebarGlass, s.MainGlass = true, true, false
	a.setPowerSaver(true)
	if s.panelGlass() || s.playerGlass() || s.sidebarGlass() || s.mainGlass() || s.BarSpin || s.NpLight || s.Fog || s.Smoke || !s.PowerSaver {
		t.Fatal("the saver left an effect on")
	}
	a.setPowerSaver(false)
	if !s.LiquidGlass || !s.GlobalGlass || !s.SidebarGlass || s.MainGlass || !s.BarSpin || !s.NpLight || !s.Fog || s.Smoke || s.PowerSaver {
		t.Fatalf("the saver did not put the effects back: %+v", s)
	}
	a.setPowerSaver(true)
	s.Fog = true
	a.leavePowerSaver()
	if s.PowerSaver || s.LiquidGlass || !s.Fog {
		t.Fatal("turning an effect on did not leave the saver as it was")
	}
}

// With NM_FRAMES set, saves a search of the settings, and a category in the
// light theme.
func TestSettingsSearchFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, shot := range []struct {
		name, query string
		tab         settingsCategory
		dark        bool
	}{{"settings-search.png", "缓存", 0, true}, {"settings-light.png", "", settingsAppearance, false}} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settingsView.open, a.updates = true, true
		a.settingsView.tab, a.settingsView.query = shot.tab, shot.query
		tt := ui.NewTester(a.view, 1180, 780)
		tt.SetDark(shot.dark)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, shot.name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}

// While NetEase counts none of the plays told it, the setting shows as not
// open yet, its switch off and not to be turned on, whatever was kept.
func TestScrobbleNotOpen(t *testing.T) {
	defer func(works bool) { scrobbleWorks = works }(scrobbleWorks)
	scrobbleWorks = false
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Scrobble = true
	a.profile = &music.Account{ID: "1", Name: "试听者"}
	a.settingsView.open, a.settingsView.tab = true, settingsAccount
	tt := ui.NewTester(a.view, 1000, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if !tt.HasText("未开放") || !tt.HasText("计入网易云音乐听歌记录") {
		t.Fatal("the setting is not shown as not open")
	}
	_ = tt.Click("计入网易云音乐听歌记录（未开放）")
	tt.Frame()
	if !a.settings.Scrobble {
		t.Fatal("clicking the closed switch changed what was kept")
	}
}

// The mail is off: its button says so and sending does nothing.
func TestFeedbackMailClosed(t *testing.T) {
	if feedbackMailOpen {
		t.Skip("the mail is open")
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open, a.settingsView.tab = true, settingsAbout
	a.feedback.text, a.feedback.open = "你好", true
	tt := ui.NewTester(a.view, 1100, 900)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	pane, _ := tt.Find("关于设置项")
	tt.Scroll(ui.Point{X: pane.X + 40, Y: pane.Y + pane.H/2}, 0, 2000)
	tt.Advance(time.Second)
	tt.Frame()
	if tt.HasText("用邮件发送") || tt.HasText("添加图片") {
		t.Fatal("the mail, or its pictures, are offered while it is closed")
	}
	if !tt.HasText("发到 B 站私信") || !tt.HasText("去 GitHub 反馈") {
		t.Fatal("the ways to send feedback are not shown")
	}
	a.sendFeedback()
	if a.feedback.sending {
		t.Fatal("feedback went by mail while it is closed")
	}
}

// Enabling any glass option exits the saver without restoring unrelated effects.
func TestGlassOptionLeavesPowerSaver(t *testing.T) {
	for _, which := range []string{"global", "sidebar", "main", "panels"} {
		t.Run(which, func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.setPowerSaver(true)
			switch which {
			case "global":
				a.settings.GlobalGlass = true
			case "sidebar":
				a.settings.SidebarGlass = true
			case "main":
				a.settings.MainGlass = true
			case "panels":
				a.settings.GlassPanels = true
			}
			a.leavePowerSaver()
			if a.settings.PowerSaver || a.settings.SaverBefore != nil || a.settings.BarSpin {
				t.Fatal("glass option did not leave the saver independently")
			}
		})
	}
}
