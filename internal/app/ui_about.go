package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/cloudmark"
	"github.com/nya-owo/cloudy/internal/diag"
)

// qqGroup is the listeners' QQ group.
const qqGroup = "573579446"

// copiedFor is how long 复制群号 says 已复制 after a copy.
const copiedFor = 1600 * time.Millisecond

// settingsAboutPage is 关于: the app and its updates, who has supported it,
// where to talk, and where its source is.
func (a *app) settingsAboutPage(k *settingsKit) {
	k.lead("", func() {
		k.block("软件信息 版本 当前版本 检查更新 更新公告 更新内容 "+appVersion(), func() { a.aboutHero(k) })
		if a.updates {
			a.updateRows(k)
		}
	})
	k.bare("", supportWords, func() { a.supportStrip(k) })
	a.talkGroup(k)
	words := "源码 开源 GitHub AGPL 原项目 " + appOriginName
	if a.showsPlugins() {
		words += " 插件开发文档 " + callForSources
	}
	k.bare("", words, func() { a.aboutLinks(k) })
}

// The about picture is the C over the clouds, aboutArtW wide, its disc's
// middle at aboutMarkX, aboutMarkY; the rings round it are painted.
const (
	aboutArtW, aboutArtH   = 660, 292
	aboutMarkX, aboutMarkY = 488, 136
)

var aboutArt = themed(aboutArtW, aboutArtH, func(dark bool) string {
	from, to := pick2(dark, "#c3b8ff", "#463d80"), pick2(dark, "#ff9fae", "#ef8a9e")
	back, front := pick2(dark, "#8f6699", "#fff5f7"), pick2(dark, "#6b5088", "#ffffff")
	const scale = 3.5
	return fmt.Sprintf(`<defs><linearGradient id="m" x1=".2" y1="0" x2=".7" y2="1"><stop offset="0" stop-color="%s"/><stop offset="1" stop-color="%s"/></linearGradient></defs>`, from, to) +
		fmt.Sprintf(`<g transform="translate(%.1f %.1f) scale(%.1f)"><path d="%s" fill="url(#m)"/></g>`,
			aboutMarkX-cloudmark.CX*scale, aboutMarkY-cloudmark.CY*scale, scale, markD()) +
		`<path d="M362 292V270A24 24 0 0 1 384 246A35 35 0 0 1 450 232A27 27 0 0 1 494 250A22 22 0 0 1 520 272V292Z" fill="` + back + `"/>` +
		`<path d="M470 292V282A21 21 0 0 1 492 262A31 31 0 0 1 551 250A40 40 0 0 1 626 246A26 26 0 0 1 660 262V292Z" fill="` + front + `"/>`
})

// aboutHero is the app, large: its name, whose it is, its version and how
// that stands, with the check for a newer one, and its C over the clouds.
// While it checks, a ring runs out from the C.
func (a *app) aboutHero(k *settingsKit) {
	ink := k.ink
	tone := func(dark, light string) func() style.Color {
		return now(func() style.Color { return style.Hex(pick2(a.pal.dark, dark, light)) })
	}
	soft := tone("#dcd9ee", "#4c4768")
	checking := func() bool { return a.update.checking && a.supportMoves() }
	box := ui.Column().Style(style.Height(aboutArtH), style.Padding(32, 28, 0, 28), style.Align(style.Start))
	redrawn(box, func() { checking() })
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		dark := a.pal.dark
		clipTop(p, r, mainRadius, func() {
			if dark {
				p.FillGradient(r, stops(165, "#1f2350", 0.0, "#5b437f", 0.58, "#c9788f", 1.0), 0)
			} else {
				p.FillGradient(r, stops(165, "#e9e9fd", 0.0, "#f3e4f1", 0.58, "#ffd9dd", 1.0), 0)
			}
			x, y := r.X+r.W-aboutArtW+aboutMarkX, r.Y+aboutMarkY
			ring := style.Hex(pick2(dark, "#ffffff", "#463d80"))
			circle := func(radius, alpha float32) {
				p.Border(ui.Rect{X: x - radius, Y: y - radius, W: 2 * radius, H: 2 * radius}, ring.Alpha(alpha), 1, radius)
			}
			for _, radius := range []float32{132, 164, 198, 234} {
				circle(radius, 0.13)
			}
			if checking() {
				t := wave(p, 1.6)
				circle(108+150*t, 0.5*(1-t))
				p.AnimationFrameRate(60)
			}
			rightArt(p, aboutArt(dark), r, aboutArtW)
		})
	})
	title := now(func() string { v, _ := a.versionSaid(); return v })
	said := now(func() string { _, v := a.versionSaid(); return v })
	box.Children(func() {
		ui.Text(mygo.App.Name()).Style(style.FontSize(44), style.FontWeight(700), style.LetterSpacing(-0.8), style.LineHeight(1.18), style.SingleLine(true))
		ui.Text("由 nya 制作，与网易云音乐官方无关").Style(style.FontSize(14), style.LineHeight(1.5), style.TextColor(soft), style.Margin(2, 0, 0, 0))
		ui.Text(title).Style(style.FontSize(20), style.FontWeight(600), style.LineHeight(1.4), style.FontFeatures("tnum"), style.Margin(28, 0, 0, 0))
		ui.Show(func() bool { return said() != "" }, func() {
			ui.Text(said).Style(style.FontSize(12.5), style.LineHeight(1.5), style.TextColor(soft), style.MaxWidth(300))
		})
		if !a.updates {
			return
		}
		ui.Row().Style(style.Gap(8), style.Margin(14, 0, 0, 0)).Children(func() {
			type look struct{ dark, newer bool }
			by(func() look { return look{a.pal.dark, a.update.up != nil || a.update.ready} }, func(is look) {
				check := "检查更新"
				if is.newer {
					check = "查看更新"
				}
				fill, fg := pick2(is.dark, white, style.Hex("#2b2850")), pick2(is.dark, style.Hex("#2b2850"), white)
				heroButton(check, fill, fg).OnClick(func() {
					if a.update.up != nil && !a.update.ready {
						a.update.open = true
					} else {
						a.checkForUpdates()
					}
				})
				heroButton("这版更新了什么", pick2(is.dark, white.Alpha(0.18), style.RGBA(43, 40, 80, 0.1)), ink.text).OnClick(a.openWhatsNew)
			})
		})
	})
}

// versionSaid is the version running and how it stands: a newer one found
// or put in, or, once a check has found none, that it is the newest. Under
// it, when it last looked.
func (a *app) versionSaid() (title, said string) {
	u, v := &a.update, appVersion()
	if last := a.settings.UpdateChecked; a.updates && last > 0 {
		said = commentTime(time.Unix(last, 0), time.Now())
		if strings.HasSuffix(said, "日") {
			said += " "
		}
		said += "检查过"
	}
	switch {
	case u.ready && u.up != nil:
		return u.up.Version + " 已装好", "现在是 " + v + "，下次打开软件时换新"
	case u.up != nil:
		return "有新版本 " + u.up.Version, "现在是 " + v
	case u.checking:
		return v, "正在检查更新…"
	case u.err != "":
		return v, "上次没能检查更新"
	case u.checked:
		return v + " 已是最新", said
	}
	return v, said
}

// updateRows are how the app updates itself.
func (a *app) updateRows(k *settingsKit) {
	s := &a.settings
	a.channelRow(k)
	k.row("提醒新版本", "每天检查一次是否有新版本", func() {
		k.toggle("update-checks", "提醒新版本", &s.UpdateChecks, false, nil)
	})
	// Installing in the background goes with the checks, which find what it
	// installs.
	k.sub("自动安装更新", "后台发现新版本时直接装好，下次打开软件时生效；手动检查仍会先问你", func() bool { return s.UpdateChecks }, func() {
		k.toggle("update-downloads", "自动安装更新", &s.UpdateInstall, false, nil)
	})
	k.row("下载源", "自动：先连 GitHub，连不上再换镜像源；也可以固定用其中一个。无论从哪里下载，都会校验签名", func() {
		sources := updateSources()
		labels := make([]string, len(sources))
		for i, src := range sources {
			labels[i] = src.label
		}
		chosen := func() string {
			for _, src := range sources {
				if src.source == s.UpdateSource {
					return src.label
				}
			}
			return sources[0].label
		}
		k.choose("update-source", "下载源", chosen, labels, func(i int) {
			s.UpdateSource = sources[i].source
			a.applyUpdateSource()
			a.changed()
		})
	})
}

// supportStrip is who has supported the app, some of their faces and how
// many, and the way to the page.
func (a *app) supportStrip(k *settingsKit) {
	tone := func(dark, light string) func() style.Color {
		return now(func() style.Color { return style.Hex(pick2(a.pal.dark, dark, light)) })
	}
	soft := tone("#43272c", "#fbe3e5")
	ui.Row().Style(style.Margin(16, 0, 0, 0), style.Padding(14, 14, 14, 18), style.Gap(16), style.Radius(14), style.Align(style.Center), style.Background(soft)).Children(func() {
		by(func() listID { return sliceID(a.supportWall().Supporters) }, func(listID) {
			wall := a.supportWall()
			n := len(wall.Supporters)
			if n > 0 {
				ui.Row().Style(style.Shrink(0)).Children(func() {
					for i, s := range wall.Supporters[:min(n, 5)] {
						var over float32
						if i > 0 {
							over = -10
						}
						ui.Box().Style(style.Width(34), style.Height(34), style.Radius(999), centered, style.Background(soft), style.Margin(0, 0, 0, over)).Children(func() {
							a.supportRound(s, 30, 12.5)
						})
					}
				})
			}
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				title := "支持 Cloudy"
				if n > 0 {
					title = fmt.Sprintf("%d 位朋友支持过 Cloudy", n)
				}
				ui.Text(title).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true))
				ui.Text("免费、开源、没有广告，靠大家请的咖啡继续更新").Style(style.FontSize(12.5), style.LineHeight(1.45), style.TextColor(tone("#d2bfc3", "#6d4c52")))
			})
		})
		primaryButton("去支持", nil).OnClick(func() {
			a.support.page, a.support.all, a.support.shown = true, false, false
			a.settingsView.scroll[settingsAbout].ScrollTo(0, 0)
		})
	})
}

// talkGroup is where to talk with the author and other listeners, as two
// cards side by side: the QQ group, and a message about a problem or an
// idea, which opens under them, with the logs to send with one.
func (a *app) talkGroup(k *settingsKit) {
	ink, f := k.ink, &a.feedback
	k.bare("交流与反馈", "QQ 交流群 "+qqGroup+" 复制群号 问题和建议 写反馈 GitHub B 站私信 诊断日志 cloudy.log crash.log perf.log 闪退 内存", func() {
		fill := now(func() style.Color { fill, _ := a.cardColors(); return fill })
		card := func(title string, body, actions func()) {
			ui.Column().Style(style.Height(118), style.Padding(14, 16, 10, 16), style.Radius(14), style.Background(fill), style.MinWidth(0)).Children(func() {
				ui.Text(title).Style(style.FontSize(12.5), style.TextColor(ink.muted))
				ui.Column().Style(style.Grow(1)).Children(body)
				ui.Row().Style(style.Gap(4), style.Margin(0, 0, 0, -8)).Children(actions)
			})
		}
		grid(just(2)).Style(style.GapX(12)).Children(func() {
			card("QQ 交流群", func() {
				ui.Text(qqGroup).Style(style.FontSize(24), style.FontWeight(600), style.LetterSpacing(0.5), style.LineHeight(1.4), style.FontFeatures("tnum"))
			}, func() {
				// The window's clock, which a test moves.
				c := ui.Current()
				fresh := func() bool { return !f.copied.IsZero() && c.Now().Sub(f.copied) < copiedFor }
				tick := ticking(func() time.Duration { return copiedFor - c.Now().Sub(f.copied) }, fresh)
				label := now(func() string {
					tick()
					if fresh() {
						return "已复制"
					}
					return "复制群号"
				})
				k.button("qq-copy", label, nil, false, false).OnClick(func() {
					if copyText(qqGroup) == nil {
						f.copied = c.Now()
					}
				})
			})
			card("问题和建议", func() {
				ui.Text("会自动带上软件和系统版本").Style(style.FontSize(14), style.LineHeight(1.5), style.Margin(4, 0, 0, 0))
			}, func() {
				label := func() string {
					if f.open {
						return "收起反馈"
					}
					return "写反馈…"
				}
				k.button("feedback-open", label, nil, false, false).OnClick(func() { f.open = !f.open })
				log := k.button("diag-log", "打开诊断日志", nil, false, false)
				log.Tooltip("cloudy.log 记录播放、数据迁移和取歌时出的问题，不含登录凭据；crash.log 记录闪退时的错误；perf.log 记录切页面、切歌时占多少内存，不含歌名和账号。遇到问题、闪退或占内存时，把这几个文件发给作者")
				log.OnClick(func() {
					if path := diag.Path(); path != "" {
						mygo.Shell.ShowItemInFolder(path)
					}
				})
			})
		})
		drawer(func() bool { return f.open }, func() {
			ui.Column().Style(style.Margin(12, 0, 0, 0), style.Padding(14, 0, 0, 0), style.Radius(14), style.Background(fill)).Children(func() { a.feedbackCard(ink) })
		})
	})
}

// aboutLinks are where the app's source is, the project it was made from,
// and how a plugin is made.
func (a *app) aboutLinks(k *settingsKit) {
	ink := k.ink
	ui.Row().Style(style.Wrap(true), style.Margin(18, 0, 0, 10), style.GapX(14), style.GapY(4), style.Align(style.Center)).Children(func() {
		for _, l := range []struct{ label, url, tip string }{
			{"源码", appSource, ""},
			{"原项目 " + appOriginName, appOrigin, ""},
			{"插件开发文档", pluginDocsURL, callForSources},
		} {
			if l.url == pluginDocsURL && !a.showsPlugins() {
				continue
			}
			b := aboutLink(ink, l.label)
			if l.tip != "" {
				b.Tooltip(l.tip)
			}
			b.OnClick(func() { openLink(l.url) })
		}
		ui.Text("AGPL-3.0 开源").Style(style.FontSize(13), style.TextColor(ink.muted), style.Margin(0, 0, 0, 6))
	})
}
