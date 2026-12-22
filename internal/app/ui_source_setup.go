package app

import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo/legacy/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/plugin"
)

// Since 1.5.5 Cloudy has no music of its own: NetEase comes from its official
// plugin. A listener of 1.x is offered it once, in a dialog, at the first
// launch without it; until it is installed the home page offers it, to
// them and to a new listener alike.

// netEaseRepo is where the official NetEase plugin is released.
const netEaseRepo = "nya-owo/cloudy-netease"

// fetchNetEase downloads the official NetEase plugin's latest release into
// dir. An isolated profile takes it from the zip CLOUDY_NETEASE_PLUGIN
// names, when set, to try the install before the plugin is released.
var fetchNetEase = func(dir string) (*plugin.Pending, error) {
	if zip := os.Getenv("CLOUDY_NETEASE_PLUGIN"); isolatedProfile && filepath.IsAbs(zip) {
		return plugin.Open(zip, dir)
	}
	return plugin.Fetch(netEaseRepo, dir)
}

// noSource reports whether the plugins have loaded and none is NetEase's.
func (a *app) noSource() bool {
	if a.plugins.installed == nil {
		return false
	}
	_, err := sources.Of(accountRef(""))
	return err != nil
}

// offerNetEase opens the dialog that offers the plugin, once the plugins
// have loaded, to a listener of 1.x (whose settings were there before this
// launch) who has not been offered it yet.
func (a *app) offerNetEase() {
	if !a.noSource() || !a.settings.loaded || a.settings.NetEaseOffered {
		return
	}
	a.settings.NetEaseOffered = true
	// The board of the update, if up, says it among what is for now.
	if w := &a.whatsNew; w.open {
		w.plugin = true
	} else {
		a.pluginUI.offer = true
	}
	a.changed()
}

// installNetEase downloads the official NetEase plugin and installs it
// without asking again: what it is, its signature checked, is what the
// listener asked for in one click.
func (a *app) installNetEase() {
	v := &a.pluginUI
	if err := a.preparePlugin("", fetchNetEase); err != nil {
		a.say("plugin", pluginError(err))
		return
	}
	v.oneClick, v.offer = true, false
}

// installingNetEase reports whether the one click's download or install is
// still under way.
func (a *app) installingNetEase() bool {
	return a.pluginUI.oneClick || a.plugins.busy && a.plugins.installed != nil && a.noSource()
}

// netEaseOfferDialog tells a listener of 1.x where NetEase went, and
// installs it in one click.
func (a *app) netEaseOfferDialog(c *ui.Context) {
	v := &a.pluginUI
	a.dialog(c, "netease-offer", 0.35, &v.offer, func(panel ui.Element) {
		ink := a.inkOn(false)
		panel.Width(440).TextColor(ink.text)
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			dialogHeader(c, ink, "网易云音乐改为插件", "网易云音乐现在由官方插件提供", func() { v.offer = false })
			ui.Column(c).Padding(0, 28, 0, 28).Gap(8).Children(func() {
				ui.Text(c, "装上官方网易云音乐插件后，登录、歌单、下载和听歌记录都和以前一样，不用重新登录。").
					FontSize(13).LineHeight(1.5)
				ui.Text(c, "以后想装，也可以在首页或「设置 › 插件」里装。").FontSize(12.5).TextColor(ink.muted).LineHeight(1.4)
			})
			dialogFooter(c, func() {
				if settingButton(c.Key("later"), ink, "以后再说", nil, false, false).Clicked() {
					v.offer = false
				}
				if primaryButton(c.Key("install"), "一键安装", nil, a.pal, a.plugins.busy).Clicked() {
					a.installNetEase()
				}
			})
		})
	})
}

// addSourcePage is the home page while there is no source: what Cloudy
// needs, and the official NetEase plugin to install in one click.
func (a *app) addSourcePage(c *ui.Context) {
	top, bottom := a.insets(c)
	ui.Scroll(c.Key("add-source")).Grow(1).Padding(top+pageGap, pagePad, bottom+48, pagePad).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
		a.heading(c, "添加音源", "开始之前")
		ui.Text(c, "Cloudy 本身不带曲库。装一个音源插件，就能搜索、播放、管理歌单。").
			FontSize(14).TextColor(a.pal.muted).LineHeight(1.5).Margin(0, 0, 20, 0)
		fill, edge := a.cardColors()
		turnedOff := a.plugins.installed[music.NetEase] != nil && sourceStateOf(music.NetEase) != stateOn
		ui.Row(c).MaxWidth(640).Padding(18, 20, 18, 20).Gap(14).AlignItems(ui.Center).
			Radius(20).Background(fill).Border(0.5, edge).Children(func() {
			ui.Icon(c, iconPuzzle).Size(20, 20).Shrink(0).TextColor(a.pal.accent)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "网易云音乐").FontSize(15).FontWeight(700)
					ink := a.inkOn(false)
					ui.Box(c).Height(20).PaddingX(8).Radius(999).Center().Shrink(0).Background(ink.hover).Border(0.5, ink.line).Children(func() {
						ui.Text(c, "官方").FontSize(11).FontWeight(600).TextColor(ink.muted)
					})
				})
				words := "搜索、播放、歌单、每日推荐、私信和一起听。用网易云账号登录"
				if turnedOff {
					words = "插件已安装，在「设置 › 插件」里" + sourceStateWords(sourceStateOf(music.NetEase))
				}
				ui.Text(c, words).FontSize(12.5).TextColor(a.pal.muted).LineHeight(1.4)
			})
			label, working := "安装", "正在安装…"
			if turnedOff {
				label, working = "启用", "正在启用…"
			}
			busy := a.installingNetEase()
			if busy {
				label = working
			}
			b := pillButton(c.Key("install-netease"), nil, label, a.pal.accent, a.pal.onAccent).Shrink(0)
			switch {
			case busy || a.plugins.busy:
				b.Opacity(0.6)
			case !b.Clicked():
			case turnedOff:
				if err := a.setSourceState(music.NetEase, stateOn); err != nil {
					a.say("plugin", pluginError(err))
				}
			default:
				a.installNetEase()
			}
		})
		ui.Row(c).Margin(14, 0, 0, 0).Children(func() {
			if pillButton(c.Key("add-plugin"), iconPuzzle, "添加其他插件…", a.pal.hover.Over(a.pal.bg), a.pal.text).Clicked() {
				a.pluginUI.adding, a.pluginUI.asked = true, false
			}
		})
	})
}
