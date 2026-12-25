package app

import (
	_ "embed"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/plugin"
)

// Since 1.5.5 Cloudy has no music of its own: NetEase comes from its official
// plugin, a release of which Cloudy carries and installs as it starts, for a
// new listener to sign in at once and one of 1.x to stay signed in. The
// listener may remove it in a preview: the home page offers it then. A
// release says nothing of plugins (showsPlugins), so has no way to remove it,
// and brings it back. Should it not install, a listener of 1.x is told so
// once, in a dialog or on the board.

// netEaseRepo is where the official NetEase plugin is released.
const netEaseRepo = "nya-owo/cloudy-netease"

// The release Cloudy carries (RELEASING.md, "The NetEase plugin").
var (
	//go:embed bundled/netease.zip
	netEaseZip []byte
	//go:embed bundled/netease.sig
	netEaseSig []byte
)

var bundledNetEase = plugin.Bundled{Repo: netEaseRepo, Zip: netEaseZip, Sig: netEaseSig}

// fetchNetEase unpacks the official NetEase plugin into dir, to install.
var fetchNetEase = func(dir string) (*plugin.Pending, error) { return bundledNetEase.Open(dir) }

// settleNetEase installs the NetEase plugin Cloudy carries in dir, or puts it
// in place of an earlier version, before the plugins load. It reports whether
// the plugin has been there, as seen says it has: missing since, it was
// removed by the listener and stays away, except in a release with no other
// plugin.
func settleNetEase(dir string, secrets plugin.Secrets, seen, offered bool) (bool, error) {
	if isRelease(appVersion()) && !otherPlugins(dir) {
		seen, offered = false, false
	}
	if !seen && offered {
		// The previews before 1.5.5 offered the plugin and did not note it
		// once installed, but it left this as it first loaded. On its own
		// that says nothing: test builds share the keychain.
		_, err := secrets.Get(claimedMarker)
		seen = err == nil
	}
	err := bundledNetEase.Settle(dir, !seen)
	_, missing := os.Stat(filepath.Join(dir, music.NetEase))
	return seen || missing == nil, err
}

// otherPlugins reports whether dir has a plugin besides NetEase's.
func otherPlugins(dir string) bool {
	found, _ := filepath.Glob(filepath.Join(dir, "*", "plugin.json"))
	return slices.ContainsFunc(found, func(path string) bool {
		id := filepath.Base(filepath.Dir(path))
		return id != music.NetEase && !strings.HasPrefix(id, ".")
	})
}

// netEaseSeen notes that the NetEase plugin has been installed.
func (a *app) netEaseSeen() {
	if !a.settings.NetEaseSeen {
		a.settings.NetEaseSeen = true
		a.changed()
	}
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
// have loaded and it could not be installed, to a listener of 1.x (whose
// settings were there before this launch) who has not been offered it yet.
func (a *app) offerNetEase() {
	if !a.noSource() || !a.settings.loaded || a.settings.NetEaseSeen || a.settings.NetEaseOffered {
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

// netEaseFailed is what a release says of any trouble with the plugin.
const netEaseFailed = "网易云音乐还是没有准备好，请稍后再试"

// sayNetEase says that the plugin did not install, or turn on.
func (a *app) sayNetEase(err error) {
	if a.showsPlugins() {
		a.say("plugin", pluginError(err))
		return
	}
	log.Printf("plugin: %v", err)
	a.say("plugin", netEaseFailed)
}

// installNetEase installs the official NetEase plugin without asking again:
// what it is, its signature checked, is what the listener asked for in one
// click.
func (a *app) installNetEase() {
	v := &a.pluginUI
	if err := a.preparePlugin("", fetchNetEase); err != nil {
		a.sayNetEase(err)
		return
	}
	v.oneClick, v.offer = true, false
}

// installingNetEase reports whether the one click's install is still under
// way.
func (a *app) installingNetEase() bool {
	return a.pluginUI.oneClick || a.plugins.busy && a.plugins.installed != nil && a.noSource()
}

// netEaseOfferDialog tells a listener of 1.x that the NetEase plugin did not
// install, and tries again in one click.
func (a *app) netEaseOfferDialog() {
	v := &a.pluginUI
	a.dialog("netease-offer", 0.35, &v.offer, func(panel ui.Element) {
		ink := a.inkOn(false)
		a.dialogPane(panel, 26, false)
		panel.Style(s.Width(440), s.TextColor(ink.text))
		shut := func() { v.offer = false }
		panel.Children(func() {
			w := a.netEaseWords()
			dialogHeader(ink, w.title, w.sub, shut)
			ui.Column().Style(s.Padding(0, 28), s.Gap(8)).Children(func() {
				ui.Text(w.why).Style(s.FontSize(13), s.LineHeight(1.5))
				ui.Text(w.later).Style(s.FontSize(12.5), s.TextColor(ink.muted), s.LineHeight(1.4))
			})
			dialogFooter(func() {
				settingButton(ink, "以后再说", nil, false, false).OnClick(shut)
				primaryButton(w.do, nil).Disabled(now(func() bool { return a.plugins.busy })).OnClick(a.installNetEase)
			})
		})
	})
}

// netEaseWords are the words for the NetEase plugin not being there, on the
// dialog, the board and the home page.
type netEaseWords struct{ title, sub, why, later, do, doing, done string }

func (a *app) netEaseWords() netEaseWords {
	if a.showsPlugins() {
		return netEaseWords{"网易云插件没有装上", "网易云音乐现在由官方插件提供，Cloudy 自带",
			"这次没能自动装上，可以再试一次，不用联网。装上后登录、歌单、下载和听歌记录都和以前一样，不用重新登录。",
			"以后想装，也可以在首页装。", "安装", "正在安装…", "已安装好"}
	}
	return netEaseWords{"网易云音乐没有准备好", "",
		"可以再试一次，不用联网。准备好后登录、歌单、下载和听歌记录都和以前一样，不用重新登录。",
		"以后也可以在首页重试。", "重试", "正在准备…", "已准备好"}
}

// notReadyPage is the home page of a release whose NetEase plugin is not
// there, or was turned off in a preview: it tries again.
func (a *app) notReadyPage() {
	w := a.netEaseWords()
	busy := func() bool { return a.installingNetEase() || a.plugins.busy }
	a.pageScroller(pagePad, 48, func() {
		a.heading(just(w.title), just("开始之前"))
		ui.Text("再试一次就好，不用联网。").Style(s.FontSize(14), s.TextColor(pal.muted), s.LineHeight(1.5), s.Margin(0, 0, 20, 0))
		ui.Row().Children(func() {
			label := func() string {
				if busy() {
					return w.doing
				}
				return w.do
			}
			pillButton(iconRefresh, now(label), pal.accent, pal.onAccent).OnClick(func() {
				switch {
				case busy():
				case a.netEaseOff():
					if err := a.setSourceState(music.NetEase, stateOn); err != nil {
						a.sayNetEase(err)
					}
				default:
					a.installNetEase()
				}
			}).Style(s.When(now(busy), s.Opacity(0.6)))
		})
	})
}

// netEaseOff reports whether the plugin is there, turned off.
func (a *app) netEaseOff() bool {
	return a.plugins.installed[music.NetEase] != nil && sourceStateOf(music.NetEase) != stateOn
}

// addSourcePage is the home page while there is no source, as after the
// listener removed NetEase's: what Cloudy needs, and the official NetEase
// plugin to install in one click.
func (a *app) addSourcePage() {
	a.pageScroller(pagePad, 48, func() {
		a.heading(just("添加音源"), just("开始之前"))
		ui.Text("Cloudy 本身不带曲库。装一个音源插件，就能搜索、播放、管理歌单。").
			Style(s.FontSize(14), s.TextColor(pal.muted), s.LineHeight(1.5), s.Margin(0, 0, 20, 0))
		turnedOff := a.netEaseOff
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
					return "Cloudy 自带，不用联网下载。装上后用网易云账号登录"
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
						a.sayNetEase(err)
					}
				default:
					a.installNetEase()
				}
			}).Style(s.Shrink(0), s.When(now(busy), s.Opacity(0.6)))
		})
		ui.Row().Style(s.Margin(14, 0, 0, 0)).Children(func() {
			softPill(iconPuzzle, "添加其他插件…", pal.text).OnClick(func() {
				a.pluginUI.adding, a.pluginUI.asked = true, false
			})
		})
	})
}
