package app

import (
	"os"
	"path/filepath"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
func (a *app) netEaseOfferDialog() {
	v := &a.pluginUI
	a.dialog("netease-offer", 0.35, &v.offer, func(panel ui.Element) {
		ink := a.inkOn(false)
		a.dialogPane(panel, 26, false)
		panel.Style(s.Width(440), s.TextColor(ink.text))
		shut := func() { v.offer = false }
		panel.Children(func() {
			dialogHeader(ink, "网易云音乐改为插件", "网易云音乐现在由官方插件提供", shut)
			ui.Column().Style(s.Padding(0, 28), s.Gap(8)).Children(func() {
				ui.Text("装上官方网易云音乐插件后，登录、歌单、下载和听歌记录都和以前一样，不用重新登录。").Style(s.FontSize(13), s.LineHeight(1.5))
				ui.Text("以后想装，也可以在首页或「设置 › 插件」里装。").Style(s.FontSize(12.5), s.TextColor(ink.muted), s.LineHeight(1.4))
			})
			dialogFooter(func() {
				settingButton(ink, "以后再说", nil, false, false).OnClick(shut)
				primaryButton("一键安装", nil).Disabled(now(func() bool { return a.plugins.busy })).OnClick(a.installNetEase)
			})
		})
	})
}

// addSourcePage is the home page while there is no source: what Cloudy
// needs, and the official NetEase plugin to install in one click.
func (a *app) addSourcePage() {
	a.pageScroller(pagePad, 48, func() {
		a.heading(just("添加音源"), just("开始之前"))
		ui.Text("Cloudy 本身不带曲库。装一个音源插件，就能搜索、播放、管理歌单。").
			Style(s.FontSize(14), s.TextColor(pal.muted), s.LineHeight(1.5), s.Margin(0, 0, 20, 0))
		turnedOff := func() bool {
			return a.plugins.installed[music.NetEase] != nil && sourceStateOf(music.NetEase) != stateOn
		}
		card := now(func() s.Attr {
			fill, edge := a.cardColors()
			return s.Of(s.Background(fill), s.BorderWidth(0.5), s.BorderColor(edge))
		})
		ui.Row().Style(s.MaxWidth(640), s.Padding(18, 20), s.Gap(14), s.Align(s.Center), s.Radius(20), s.Dynamic(card)).Children(func() {
			ui.Icon(iconPuzzle).Style(square(20), s.Shrink(0), s.TextColor(pal.accent))
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text("网易云音乐").Style(s.FontSize(15), s.FontWeight(700))
					ink := a.inkOn(false)
					ui.Box().Style(s.Height(20), s.PaddingX(8), s.Radius(999), centered, s.Shrink(0), s.Background(ink.hover), s.BorderWidth(0.5), s.BorderColor(ink.line)).Children(func() {
						ui.Text("官方").Style(s.FontSize(11), s.FontWeight(600), s.TextColor(ink.muted))
					})
				})
				ui.Text(now(func() string {
					if turnedOff() {
						return "插件已安装，在「设置 › 插件」里" + sourceStateWords(sourceStateOf(music.NetEase))
					}
					return "搜索、播放、歌单、每日推荐、私信和一起听。用网易云账号登录"
				})).Style(s.FontSize(12.5), s.TextColor(pal.muted), s.LineHeight(1.4))
			})
			label := func() string {
				busy := a.installingNetEase()
				switch {
				case turnedOff() && busy:
					return "正在启用…"
				case turnedOff():
					return "启用"
				case busy:
					return "正在安装…"
				}
				return "安装"
			}
			busy := func() bool { return a.installingNetEase() || a.plugins.busy }
			pillButton(nil, now(label), pal.accent, pal.onAccent).OnClick(func() {
				switch {
				case busy():
				case turnedOff():
					if err := a.setSourceState(music.NetEase, stateOn); err != nil {
						a.say("plugin", pluginError(err))
					}
				default:
					a.installNetEase()
				}
			}).Style(s.Shrink(0), s.When(now(busy), s.Opacity(0.6)))
		})
		ui.Row().Style(s.Margin(14, 0, 0, 0)).Children(func() {
			pillButton(iconPuzzle, "添加其他插件…", pal.solid, pal.text).OnClick(func() {
				a.pluginUI.adding, a.pluginUI.asked = true, false
			})
		})
	})
}
