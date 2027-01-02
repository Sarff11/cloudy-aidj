package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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

// updateNotesRepo is this fork, where its own releases and their notes are:
// its tags are v<version>, previews included (sync-upstream.yml).
const updateNotesRepo = "Sarff11/cloudy-aidj"

// fetchReleaseNotes asks GitHub for the notes of version's release, for an
// update the app did not install itself; tests swap it.
var fetchReleaseNotes = func(ctx context.Context, version string) (string, error) {
	get := func(tag string) (*http.Response, error) {
		url := "https://api.github.com/repos/" + updateNotesRepo + "/releases/tags/" + tag
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		return http.DefaultClient.Do(req)
	}
	res, err := get("v" + strings.TrimPrefix(version, "v"))
	if err != nil {
		return "", err
	}
	if res.StatusCode == http.StatusNotFound && isPreview(version) {
		// Previews built by preview.yml are tagged preview-<version>.
		res.Body.Close()
		if res, err = get(releaseTag(version)); err != nil {
			return "", err
		}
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
	call := updated && !s.SourcesCalled && !isRelease(current)
	s.LastVersion, s.UpdateNotes, s.CoverNoticed, s.TryNoticed = current, nil, true, true
	if updated {
		s.GroupNoticed, s.SourcesCalled = true, s.SourcesCalled || call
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
func (a *app) whatsNewDialog() {
	w := &a.whatsNew
	ink := a.inkOn(false)
	win := ui.Current().Size()
	a.dialog("whats-new", 0.35, &w.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		panel.Label("更新公告").Style(style.TextColor(ink.text),
			style.Width(func() float32 {
				if w.cards() {
					return min(980, win.Get().Width-64)
				}
				return 560
			}),
			style.Height(func() style.Length {
				if w.cards() {
					return style.Px(min(700, win.Get().Height-56))
				}
				return style.Auto
			}))
		title := "已更新到 "
		if w.back {
			title = "已回到稳定版 "
		}
		sub := "本次更新内容"
		// By the version running, whichever channel was chosen since.
		if previewsHere && a.updates {
			kind := "稳定版"
			if isPreview(w.version) {
				kind = "预览版"
			}
			sub = kind + " · " + sub
		}
		panel.Children(func() {
			close := func() { w.open = false }
			dialogHeader(ink, title+strings.TrimPrefix(w.version, "v"), sub, close)
			by(w.cards, func(wide bool) {
				if !wide {
					ui.Column().Style(style.Padding(0, 28), style.Gap(12)).Children(func() { a.boardNotes(ink, 340) })
					return
				}
				ui.Row().Style(style.Grow(1), style.Shrink(1), style.MinHeight(0), style.Padding(0, 28), style.Gap(24), style.Align(style.Stretch)).Children(func() {
					ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.MinHeight(0), style.Gap(12)).Children(func() { a.boardNotes(ink, 0) })
					barBeside(ui.ScrollView().Style(style.Width(340+barLane), style.Shrink(0), style.MinHeight(0)), barLane).Children(func() {
						ui.Column().Style(style.Gap(12)).Children(func() { a.boardCards(ink) })
					})
				})
			})
			// The foot: a quiet line to the support page on the left, and the
			// buttons on the right.
			ui.Row().Style(style.Padding(16, 28, 22, 28), style.Gap(10), style.Align(style.Center)).Children(func() {
				a.supportLine(ink, func() {
					w.open = false
					a.openSupport()
				})
				when(func() bool { return !w.loading && w.notes == "" }, func() {
					settingButton(ink, "在 GitHub 查看", nil, false, false).OnClick(func() {
						mygo.Shell.OpenExternal("https://github.com/" + updateNotesRepo + "/releases/tag/v" + strings.TrimPrefix(w.version, "v"))
					})
				})
				primaryButton("知道了", nil).OnClick(close)
			})
		})
	})
}

// boardNotes is the board's left: the notes, in a box that scrolls, most
// tall at most, or as tall as the board lets it when most is 0.
func (a *app) boardNotes(ink paneInk, most float32) {
	w := &a.whatsNew
	type at struct {
		loading bool
		notes   string
	}
	by(func() at { return at{w.loading, w.notes} }, func(at) {
		switch {
		case w.loading:
			ui.Text("正在获取更新内容…").Style(style.FontSize(13), style.TextColor(ink.muted))
		case cleanNotes(w.version, w.notes) == "":
			ui.Text("没能获取更新内容，可以到 GitHub 查看。").Style(style.FontSize(13), style.TextColor(ink.muted))
		case most > 0:
			a.notesBoxSized(w.version, w.notes, ink, most, 13)
		default:
			ui.ScrollView().Style(style.Grow(1), style.Shrink(1), style.MinHeight(0), style.Padding(14, 18), style.Radius(20), style.Background(ink.hover), style.BorderWidth(0.5), style.BorderColor(ink.line)).ScrollbarInsets(style.Pad(12, 0, 12, 0)).Children(func() {
				notesText(cleanNotes(w.version, w.notes), ink, 13.5, ink.text.Alpha(0.82))
			})
		}
	})
}

// boardCard is a card of the board's right, in the accent when it asks
// for something to be done.
func (a *app) boardCard(ink paneInk, asks bool, body func()) {
	fill, edge := ink.hover, ink.line
	if asks {
		fill, edge = pal.accent.Alpha(0.1), pal.accent.Alpha(0.3)
	}
	ui.Column().Style(style.Gap(10), style.Shrink(0), style.Padding(16, 18), style.Radius(20), style.Background(fill), style.BorderWidth(0.5), style.BorderColor(edge)).Children(body)
}

// boardCards are the board's cards, what asks for something first.
func (a *app) boardCards(ink paneInk) {
	w := &a.whatsNew
	when(func() bool { return w.plugin }, func() {
		words, icon := a.netEaseWords(), iconRefresh
		if a.showsPlugins() {
			words.sub, icon = "官方 · GitHub "+netEaseRepo, iconPuzzle
		}
		a.boardCard(ink, true, func() {
			ui.Box().Style(style.Height(20), style.PaddingX(8), style.Radius(999), centered, style.AlignSelf(style.Start), style.Background(pal.accent)).Children(func() {
				ui.Text("需要你处理").Style(style.FontSize(11), style.FontWeight(700), style.TextColor(pal.onAccent))
			})
			ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
				ui.Box().Style(square(40), style.Radius(14), centered, style.Shrink(0), style.Background(pal.accent.Alpha(0.16))).Children(func() {
					ui.Icon(icon).Style(square(20), style.TextColor(pal.accent))
				})
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
					ui.Text(words.title).Style(style.FontSize(15), style.FontWeight(700))
					if words.sub != "" {
						ui.Text(words.sub).Style(style.FontSize(12), style.TextColor(ink.muted), style.SingleLine(true))
					}
				})
			})
			ui.Text(words.why).Style(style.FontSize(13), style.LineHeight(1.6), style.TextColor(ink.text))
			type at struct{ installing, installed bool }
			by(func() at { return at{a.installingNetEase(), !a.noSource() && a.plugins.installed != nil} }, func(is at) {
				switch {
				case is.installing:
					ui.Text(words.doing).Style(style.FontSize(13), style.TextColor(pal.accent))
				case is.installed:
					ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
						ui.Icon(iconCheck).Style(square(15), style.TextColor(pal.accent))
						ui.Text(words.done).Style(style.FontSize(13), style.FontWeight(600))
					})
				default:
					ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
						primaryButton(words.do, nil).Disabled(now(func() bool { return a.plugins.busy })).OnClick(a.installNetEase)
						settingButton(ink, "以后再说", nil, false, false).OnClick(func() { w.plugin = false })
					})
				}
			})
		})
	})
	if w.call {
		a.boardCard(ink, false, func() {
			ui.Text("一起来做多音源").Style(style.FontSize(15), style.FontWeight(700))
			ui.Text(callForSources).Style(style.FontSize(13), style.LineHeight(1.6), style.TextColor(ink.text))
			ui.Row().Style(style.Gap(10), style.Wrap(true)).Children(func() {
				settingButton(ink, "插件开发文档", nil, false, false).OnClick(func() {
					mygo.Shell.OpenExternal(pluginDocsURL)
				})
				settingButton(ink, "网易云插件源码", nil, false, false).OnClick(func() {
					mygo.Shell.OpenExternal("https://github.com/" + netEaseRepo)
				})
			})
		})
	}
	if w.group {
		a.boardCard(ink, false, func() {
			ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
					ui.Text("Cloudy 交流群").Style(style.FontSize(15), style.FontWeight(700))
					ui.Text(qqGroup).Selectable().Style(style.FontSize(22), style.FontWeight(700), style.FontFeatures("tnum"), style.TextColor(pal.accent), style.SelectionColor(pal.accent.Alpha(0.32)))
					ui.Text("聊使用、问题和新功能，以后在「设置 › 关于」里也能找到").Style(style.FontSize(12), style.LineHeight(1.5), style.TextColor(ink.muted))
				})
				by(func() bool { return !w.copied.IsZero() && time.Since(w.copied) < copiedFor }, func(copied bool) {
					label := "复制群号"
					if copied {
						label = "已复制"
					}
					settingButton(ink, label, iconCopy, false, false).OnClick(func() {
						if copyText(qqGroup) == nil {
							w.copied = time.Now()
							time.AfterFunc(copiedFor, func() { a.post(func() {}) })
						}
					})
				})
			})
		})
	}
	tip := func(text, button string, then func()) {
		a.boardCard(ink, false, func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Start)).Children(func() {
				ui.Icon(iconSparkles).Style(square(16), style.Shrink(0), style.AlignSelf(style.Start), style.TextColor(pal.accent))
				ui.Text(text).Style(style.FontSize(13), style.LineHeight(1.6), style.TextColor(ink.text), style.Shrink(1), style.MinWidth(0))
			})
			if then != nil {
				settingButton(ink, button, nil, false, false).Style(style.AlignSelf(style.Start)).OnClick(func() {
					w.open = false
					then()
				})
			}
		})
	}
	if w.cover {
		tip("侧栏和主界面的封面色背景已默认开启，开启时不再使用所选的主题色。不需要的话，可以在「设置 → 外观 → 材质」里关闭。",
			"去设置", func() { a.openSettingsAt(settingsAppearance) })
	}
	if w.try {
		tip("液态玻璃更新了：会随背景调整浓淡、边缘折射。菜单、对话框和设置默认还是毛玻璃，想试试可以在「设置 → 外观 → 自定义材质」里改成液态玻璃。",
			"去设置", func() { a.openSettingsAt(settingsAppearance) })
		by(func() bool { return a.pl.Current() != nil }, func(playing bool) {
			var analysis func()
			if playing {
				analysis = func() { a.nowPlaying, a.npPane = true, paneAnalysis }
			}
			tip("播放页新增「分析」：打开播放页，点上方的「分析」，可以看立体声频谱、频谱瀑布、响度、速度（BPM）等。", "打开分析页", analysis)
		})
	}
}

// callForSources asks, on the board and in 关于, for help with sources.
const callForSources = "Cloudy 现在能接入任何音源插件。会写 JavaScript 的朋友，欢迎来做其他平台的音源，或帮忙完善网易云插件。"

// pluginDocsURL is how a plugin is made.
// The contract lives beside the official plugin until the split reaches main.
const pluginDocsURL = "https://github.com/nya-owo/cloudy-netease/blob/main/docs/plugins.zh-CN.md"
