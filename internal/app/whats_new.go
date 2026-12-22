package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/legacy/ui"
)

// updateNotes are the release notes of an update the app installed, kept
// for the first launch of it.
type updateNotes struct {
	Version string `json:"version"`
	Notes   string `json:"notes"`
	// Back is set when it is older than the version that installed it.
	Back bool `json:"back,omitempty"`
}

// whatsNewState is the announcement board: at the first launch after an
// update, and only then, what the version brought on its left, and on its
// right what is for now, each said once: the official NetEase plugin to
// install, the call for sources, the QQ group, and what the update left to
// try. With nothing for the right it is one column of notes, as it is when
// opened again from the settings.
type whatsNewState struct {
	open    bool
	back    bool // the version is the release, from a preview
	version string
	notes   string
	loading bool // the notes are on their way from GitHub
	// cover also says that the cover backgrounds are on, which came on by
	// themselves with the update that brought them.
	cover bool
	// try also says, once, what there is to try that the update left off:
	// the liquid glass of the menus and the dialogs, and the analysis pane.
	try bool
	// plugin offers the official NetEase plugin to a listener of 1.x with
	// no source; group tells of the QQ group; call asks for help with
	// sources.
	plugin, group, call bool
	copied              time.Time // when the group's number was copied
}

// cards reports whether the board has anything for its right.
func (w *whatsNewState) cards() bool { return w.plugin || w.group || w.call || w.cover || w.try }

// releaseRepo is where the releases, and their notes, are.
const releaseRepo = "nya-owo/cloudy"

// fetchReleaseNotes asks GitHub for the notes of version's release, for an
// update the app did not install itself; tests swap it.
var fetchReleaseNotes = func(ctx context.Context, version string) (string, error) {
	url := "https://api.github.com/repos/" + releaseRepo + "/releases/tags/" + releaseTag(version)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("release notes: %s", res.Status)
	}
	var release struct {
		Body string `json:"body"`
	}
	if err := json.NewDecoder(res.Body).Decode(&release); err != nil {
		return "", err
	}
	return release.Body, nil
}

// sameVersion reports whether a and b name one version, with or without
// the v of a tag.
func sameVersion(a, b string) bool {
	a, b = strings.TrimPrefix(strings.TrimSpace(a), "v"), strings.TrimPrefix(strings.TrimSpace(b), "v")
	return a != "" && a == b
}

// noteVersion notes the version running. The first launch after an update
// opens the board, once: a first install has nothing to say, and a
// development build no version.
func (a *app) noteVersion(current string) {
	s := &a.settings
	if current == "" || sameVersion(s.LastVersion, current) {
		return
	}
	// Settings from before LastVersion was kept are an update too.
	updated := s.LastVersion != "" || s.loaded
	notes, back := "", false
	if n := s.UpdateNotes; n != nil && sameVersion(n.Version, current) {
		notes, back = n.Notes, n.Back
	}
	cover := updated && !s.CoverNoticed && !s.GlobalGlass && (s.sidebarGlass() || s.mainGlass())
	try := updated && !s.TryNoticed
	group := updated && !s.GroupNoticed
	call := updated && !s.SourcesCalled
	s.LastVersion, s.UpdateNotes, s.CoverNoticed, s.TryNoticed = current, nil, true, true
	if updated {
		s.GroupNoticed, s.SourcesCalled = true, true
	}
	s.save()
	a.settleChannel(current)
	if !updated {
		return
	}
	// The NetEase plugin, offered before the board was up, goes on it.
	plugin := a.pluginUI.offer
	a.pluginUI.offer = false
	a.whatsNew = whatsNewState{open: true, back: back, version: current, notes: notes,
		cover: cover, try: try, plugin: plugin, group: group, call: call}
	if notes == "" {
		a.fetchWhatsNew(current)
	}
}

// openWhatsNew opens the board again from the settings, on the notes of the
// version running alone.
func (a *app) openWhatsNew() {
	v := appVersion()
	a.whatsNew = whatsNewState{open: true, version: v}
	a.fetchWhatsNew(v)
}

// fetchWhatsNew fetches the notes of version from GitHub for the board.
func (a *app) fetchWhatsNew(version string) {
	a.whatsNew.loading = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		notes, err := fetchReleaseNotes(ctx, version)
		a.post(func() {
			w := &a.whatsNew
			if !sameVersion(w.version, version) {
				return
			}
			w.loading = false
			if err == nil {
				w.notes = notes
			}
			a.redraw()
		})
	}()
}

// whatsNewDialog is the board: the version updated to and what it brought,
// and beside them, the cards of what is for now.
func (a *app) whatsNewDialog(c *ui.Context) {
	w := &a.whatsNew
	p, ink := a.pal, a.inkOn(false)
	width, height := c.Size()
	wide := w.cards()
	a.dialog(c, "whats-new", 0.35, &w.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		panel.Width(560).TextColor(ink.text).Label("更新公告")
		if wide {
			panel.Width(min(980, width-64)).Height(min(700, height-56))
		}
		title := "已更新到 "
		if w.back {
			title = "已回到稳定版 "
		}
		sub := "本次更新内容"
		if previewsHere && a.updates {
			sub = "稳定版 · " + sub
			if a.settings.takesPreviews() {
				sub = "预览版 · 本次更新内容"
			}
		}
		dialogHeader(c, ink, title+strings.TrimPrefix(w.version, "v"), sub, func() { w.open = false })
		if !wide {
			ui.Column(c).Padding(0, 28).Gap(12).Children(func() { a.boardNotes(c, ink, 340) })
		} else {
			ui.Row(c).Grow(1).Shrink(1).MinHeight(0).Padding(0, 28).Gap(24).AlignItems(ui.Stretch).Children(func() {
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).MinHeight(0).Gap(12).Children(func() { a.boardNotes(c, ink, 0) })
				ui.Scroll(c.Key("board-cards")).Width(340).Shrink(0).MinHeight(0).Children(func() {
					ui.Column(c).Gap(12).Children(func() { a.boardCards(c, ink) })
				})
			})
		}
		// The foot: a quiet line to the support page on the left, and the
		// buttons on the right.
		ui.Row(c).Padding(16, 28, 22, 28).Gap(10).AlignItems(ui.Center).Children(func() {
			a.supportLine(c, ink, func() {
				w.open = false
				a.openSupport()
			})
			if !w.loading && w.notes == "" && settingButton(c.Key("github"), ink, "在 GitHub 查看", nil, false, false).Clicked() {
				mygo.Shell.OpenExternal("https://github.com/" + releaseRepo + "/releases/tag/" + releaseTag(w.version))
			}
			if primaryButton(c.Key("ok"), "知道了", nil, p, false).Clicked() {
				w.open = false
			}
		})
	})
}

// boardNotes is the board's left: the notes, in a box that scrolls, most
// tall at most, or as tall as the board lets it when most is 0.
func (a *app) boardNotes(c *ui.Context, ink paneInk, most float32) {
	w := &a.whatsNew
	switch {
	case w.loading:
		ui.Text(c, "正在获取更新内容…").FontSize(13).TextColor(ink.muted)
	case len(updateNotesLines(w.notes)) == 0:
		ui.Text(c, "没能获取更新内容，可以到 GitHub 查看。").FontSize(13).TextColor(ink.muted)
	case most > 0:
		a.notesBoxSized(c, w.version, w.notes, ink, most, 13)
	default:
		lines := updateNotesLines(w.notes)
		if sameVersion(lines[0], w.version) {
			lines = lines[1:]
		}
		ui.Scroll(c.Key("board-notes")).Grow(1).Shrink(1).MinHeight(0).Padding(14, 18).Radius(20).Background(ink.hover).Border(0.5, ink.line).Children(func() {
			ui.Column(c).Gap(7).Children(func() {
				for _, line := range lines {
					ui.Text(c, line).FontSize(13.5).TextColor(ink.text).LineHeight(1.6)
				}
			})
		})
	}
}

// boardCard is a card of the board's right, in the accent when it asks
// for something to be done.
func (a *app) boardCard(c *ui.Context, key string, ink paneInk, asks bool, body func()) {
	fill, edge := ink.hover, ink.line
	if asks {
		fill, edge = a.pal.accent.Alpha(0.1), a.pal.accent.Alpha(0.3)
	}
	ui.Column(c.Key(key)).Gap(10).Padding(16, 18).Radius(20).Background(fill).Border(0.5, edge).Children(body)
}

// boardCards are the board's cards, what asks for something first.
func (a *app) boardCards(c *ui.Context, ink paneInk) {
	w := &a.whatsNew
	p := a.pal
	if w.plugin {
		a.boardCard(c, "plugin", ink, true, func() {
			ui.Box(c).Height(20).PaddingX(8).Radius(999).Center().AlignSelf(ui.Start).Background(p.accent).Children(func() {
				ui.Text(c, "需要你处理").FontSize(11).FontWeight(700).TextColor(p.onAccent)
			})
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(40, 40).Radius(14).Center().Shrink(0).Background(p.accent.Alpha(0.16)).Children(func() {
					ui.Icon(c, iconPuzzle).Size(20, 20).TextColor(p.accent)
				})
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, "网易云音乐改为插件").FontSize(15).FontWeight(700)
					ui.Text(c, "官方 · GitHub "+netEaseRepo).FontSize(12).TextColor(ink.muted).SingleLine()
				})
			})
			ui.Text(c, "装上后登录、歌单、下载和听歌记录都和以前一样，不用重新登录。").FontSize(13).LineHeight(1.6).TextColor(ink.text)
			switch {
			case a.installingNetEase():
				ui.Text(c, "正在下载并验证签名…").FontSize(13).TextColor(p.accent)
			case !a.noSource() && a.plugins.installed != nil:
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconCheck).Size(15, 15).TextColor(p.accent)
					ui.Text(c, "已安装好").FontSize(13).FontWeight(600)
				})
			default:
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					if primaryButton(c.Key("install"), "一键安装", nil, p, a.plugins.busy).Clicked() {
						a.installNetEase()
					}
					if settingButton(c.Key("later"), ink, "以后再说", nil, false, false).Clicked() {
						w.plugin = false
					}
				})
			}
		})
	}
	if w.call {
		a.boardCard(c, "call", ink, false, func() {
			ui.Text(c, "一起来做多音源").FontSize(15).FontWeight(700)
			ui.Text(c, callForSources).FontSize(13).LineHeight(1.6).TextColor(ink.text)
			ui.Row(c).Gap(10).Wrap().Children(func() {
				if settingButton(c.Key("plugin-docs"), ink, "插件开发文档", nil, false, false).Clicked() {
					mygo.Shell.OpenExternal(pluginDocsURL)
				}
				if settingButton(c.Key("plugin-source"), ink, "网易云插件源码", nil, false, false).Clicked() {
					mygo.Shell.OpenExternal("https://github.com/" + netEaseRepo)
				}
			})
		})
	}
	if w.group {
		a.boardCard(c, "group", ink, false, func() {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, "Cloudy 交流群").FontSize(15).FontWeight(700)
					ui.Text(c, qqGroup).FontSize(22).FontWeight(700).FontFeatures("tnum").TextColor(p.accent).Selectable().SelectionColor(p.accent.Alpha(0.32))
					ui.Text(c, "聊使用、问题和新功能，以后在「设置 › 关于」里也能找到").FontSize(12).LineHeight(1.5).TextColor(ink.muted)
				})
				label := "复制群号"
				if !w.copied.IsZero() && c.Now().Sub(w.copied) < copiedFor {
					label = "已复制"
				}
				if settingButton(c.Key("copy"), ink, label, iconCopy, false, false).Clicked() && copyText(qqGroup) == nil {
					w.copied = c.Now()
					time.AfterFunc(copiedFor, func() { a.post(func() {}) })
				}
			})
		})
	}
	tip := func(key, text, button string, then func()) {
		a.boardCard(c, key, ink, false, func() {
			ui.Row(c).Gap(8).AlignItems(ui.Start).Children(func() {
				ui.Icon(c, iconSparkles).Size(16, 16).Shrink(0).TextColor(p.accent)
				ui.Text(c, text).FontSize(13).LineHeight(1.6).TextColor(ink.text).Shrink(1).MinWidth(0)
			})
			if then != nil && settingButton(c.Key(key+"-go"), ink, button, nil, false, false).AlignSelf(ui.Start).Clicked() {
				w.open = false
				then()
			}
		})
	}
	if w.cover {
		tip("cover", "侧栏和主界面的封面色背景已默认开启，开启时不再使用所选的主题色。不需要的话，可以在「设置 → 外观 → 材质」里关闭。",
			"去设置", func() { a.openSettingsAt(settingsAppearance) })
	}
	if w.try {
		tip("glass", "液态玻璃更新了：会随背景调整浓淡、边缘折射。菜单、对话框和设置默认还是毛玻璃，想试试可以在「设置 → 外观 → 自定义材质」里改成液态玻璃。",
			"去设置", func() { a.openSettingsAt(settingsAppearance) })
		var analysis func()
		if a.pl.Current() != nil {
			analysis = func() { a.nowPlaying, a.npPane = true, paneAnalysis }
		}
		tip("analysis", "播放页新增「分析」：打开播放页，点上方的「分析」，可以看立体声频谱、频谱瀑布、响度、速度（BPM）等。", "打开分析页", analysis)
	}
}

// callForSources asks, on the board and in 关于, for help with sources.
const callForSources = "Cloudy 现在能接入任何音源插件。会写 JavaScript 的朋友，欢迎来做其他平台的音源，或帮忙完善网易云插件。"

// pluginDocsURL is how a plugin is made.
// The contract lives beside the official plugin until the split reaches main.
const pluginDocsURL = "https://github.com/nya-owo/cloudy-netease/blob/main/docs/plugins.zh-CN.md"
