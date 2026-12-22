package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/legacy/ui"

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
	k.bare("", "源码 开源 GitHub AGPL 原项目 "+appOriginName+" 插件开发文档 "+callForSources, func() { a.aboutLinks(k) })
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
	c, ink, dark := k.c, k.ink, a.pal.dark
	soft := ui.Hex(pick2(dark, "#dcd9ee", "#4c4768"))
	box := ui.Column(c.Key("about-hero")).Height(aboutArtH).Padding(32, 28, 0, 28).AlignItems(ui.Start)
	checking := a.update.checking && a.supportMoves()
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		clipTop(p, r, mainRadius, func() {
			if dark {
				p.FillGradient(r, stops(165, "#1f2350", 0.0, "#5b437f", 0.58, "#c9788f", 1.0), 0)
			} else {
				p.FillGradient(r, stops(165, "#e9e9fd", 0.0, "#f3e4f1", 0.58, "#ffd9dd", 1.0), 0)
			}
			x, y := r.X+r.W-aboutArtW+aboutMarkX, r.Y+aboutMarkY
			ring := ui.Hex(pick2(dark, "#ffffff", "#463d80"))
			circle := func(radius, alpha float32) {
				p.Stroke(ui.Rect{X: x - radius, Y: y - radius, W: 2 * radius, H: 2 * radius}, ring.Alpha(alpha), radius, 1)
			}
			for _, radius := range []float32{132, 164, 198, 234} {
				circle(radius, 0.13)
			}
			if checking {
				t := wave(p, 1.6)
				circle(108+150*t, 0.5*(1-t))
				p.AnimationFrameRate(60)
			}
			rightArt(p, aboutArt(dark), r, aboutArtW)
		})
	})
	title, said := a.versionSaid()
	box.Children(func() {
		ui.Text(c, mygo.App.Name()).FontSize(44).FontWeight(700).LetterSpacing(-0.8).LineHeight(1.18).SingleLine()
		ui.Text(c, "由 nya 制作，与网易云音乐官方无关").FontSize(14).LineHeight(1.5).TextColor(soft).Margin(2, 0, 0, 0)
		ui.Text(c, title).FontSize(20).FontWeight(600).LineHeight(1.4).FontFeatures("tnum").Margin(28, 0, 0, 0)
		if said != "" {
			ui.Text(c, said).FontSize(12.5).LineHeight(1.5).TextColor(soft).MaxWidth(300)
		}
		if !a.updates {
			return
		}
		ui.Row(c).Gap(8).Margin(14, 0, 0, 0).Children(func() {
			check := "检查更新"
			if a.update.up != nil || a.update.ready {
				check = "查看更新"
			}
			fill, fg := pick2(dark, white, ui.Hex("#2b2850")), pick2(dark, ui.Hex("#2b2850"), white)
			if heroButton(c.Key("check-updates"), check, fill, fg).Clicked() {
				if a.update.up != nil && !a.update.ready {
					a.update.open = true
				} else {
					a.checkForUpdates()
				}
			}
			if heroButton(c.Key("whats-new"), "这版更新了什么", pick2(dark, white.Alpha(0.18), ui.RGBA(43, 40, 80, 0.1)), ink.text).Clicked() {
				a.openWhatsNew()
			}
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
	k.sub("自动安装更新", "后台发现新版本时直接装好，下次打开软件时生效；手动检查仍会先问你", s.UpdateChecks, func() {
		k.toggle("update-downloads", "自动安装更新", &s.UpdateInstall, false, nil)
	})
	k.row("下载源", "自动：先连 GitHub，连不上再换镜像源；也可以固定用其中一个。无论从哪里下载，都会校验签名", func() {
		sources := updateSources()
		labels := make([]string, len(sources))
		chosen := sources[0].label
		for i, src := range sources {
			labels[i] = src.label
			if src.source == s.UpdateSource {
				chosen = src.label
			}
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
	c, dark := k.c, a.pal.dark
	soft := ui.Hex(pick2(dark, "#43272c", "#fbe3e5"))
	wall := a.supportWall()
	n := len(wall.Supporters)
	ui.Row(c.Key("support-strip")).Margin(16, 0, 0, 0).Padding(14, 14, 14, 18).Gap(16).Radius(14).AlignItems(ui.Center).Background(soft).Children(func() {
		if n > 0 {
			ui.Row(c).Shrink(0).Children(func() {
				for i, s := range wall.Supporters[:min(n, 5)] {
					var over float32
					if i > 0 {
						over = -10
					}
					ui.Box(c.Key(i)).Size(34, 34).Radius(999).Center().Background(soft).Margin(0, 0, 0, over).Children(func() {
						a.supportRound(c, s, 30, 12.5)
					})
				}
			})
		}
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
			title := "支持 Cloudy"
			if n > 0 {
				title = fmt.Sprintf("%d 位朋友支持过 Cloudy", n)
			}
			ui.Text(c, title).FontSize(14).FontWeight(600).SingleLine()
			ui.Text(c, "免费、开源、没有广告，靠大家请的咖啡继续更新").FontSize(12.5).LineHeight(1.45).TextColor(ui.Hex(pick2(dark, "#d2bfc3", "#6d4c52")))
		})
		if primaryButton(c.Key("support-open"), "去支持", nil, a.pal, false).Clicked() {
			a.support.page, a.support.all, a.support.shown = true, false, false
			a.settingsView.scroll[settingsAbout].Y = 0
		}
	})
}

// talkGroup is where to talk with the author and other listeners, as two
// cards side by side: the QQ group, and a message about a problem or an
// idea, which opens under them, with the logs to send with one.
func (a *app) talkGroup(k *settingsKit) {
	c, ink, f := k.c, k.ink, &a.feedback
	k.bare("交流与反馈", "QQ 交流群 "+qqGroup+" 复制群号 问题和建议 写反馈 GitHub B 站私信 诊断日志 cloudy.log crash.log 闪退", func() {
		card := func(title string, body, actions func()) {
			fill, _ := a.cardColors()
			ui.Column(c.Key(title)).Height(118).Padding(14, 16, 10, 16).Radius(14).Background(fill).MinWidth(0).Children(func() {
				ui.Text(c, title).FontSize(12.5).TextColor(ink.muted)
				ui.Column(c).Grow(1).Children(body)
				ui.Row(c).Gap(4).Margin(0, 0, 0, -8).Children(actions)
			})
		}
		ui.Grid(c).Columns(2).GapX(12).Children(func() {
			card("QQ 交流群", func() {
				ui.Text(c, qqGroup).FontSize(24).FontWeight(600).LetterSpacing(0.5).LineHeight(1.4).FontFeatures("tnum")
			}, func() {
				label := "复制群号"
				if !f.copied.IsZero() && c.Now().Sub(f.copied) < copiedFor {
					label = "已复制"
				}
				if k.button("qq-copy", label, nil, false, false).Clicked() && copyText(qqGroup) == nil {
					f.copied = c.Now()
					time.AfterFunc(copiedFor, func() { a.post(func() {}) })
				}
			})
			card("问题和建议", func() {
				ui.Text(c, "会自动带上软件和系统版本").FontSize(14).LineHeight(1.5).Margin(4, 0, 0, 0)
			}, func() {
				label := "写反馈…"
				if f.open {
					label = "收起反馈"
				}
				if k.button("feedback-open", label, nil, false, false).Clicked() {
					f.open = !f.open
				}
				log := k.button("diag-log", "打开诊断日志", nil, false, false)
				log.Tooltip("cloudy.log 记录播放、数据迁移和音源出的问题，不含登录凭据；crash.log 记录闪退时的错误。遇到问题或闪退时，把这两个文件发给作者")
				if log.Clicked() {
					if path := diag.Path(); path != "" {
						mygo.Shell.ShowItemInFolder(path)
					}
				}
			})
		})
		drawer(c, "feedback-drawer", f.open, func() {
			fill, _ := a.cardColors()
			ui.Column(c).Margin(12, 0, 0, 0).Padding(14, 0, 0, 0).Radius(14).Background(fill).Children(func() { a.feedbackCard(c, ink) })
		})
	})
}

// aboutLinks are where the app's source is, the project it was made from,
// and how a plugin is made.
func (a *app) aboutLinks(k *settingsKit) {
	c, ink := k.c, k.ink
	ui.Row(c).Wrap().Margin(18, 0, 0, 10).GapX(14).GapY(4).AlignItems(ui.Center).Children(func() {
		for _, l := range []struct{ label, url, tip string }{
			{"源码", appSource, ""},
			{"原项目 " + appOriginName, appOrigin, ""},
			{"插件开发文档", pluginDocsURL, callForSources},
		} {
			b := aboutLink(c.Key(l.url), ink, l.label)
			if l.tip != "" {
				b.Tooltip(l.tip)
			}
			if b.Clicked() {
				openLink(l.url)
			}
		}
		ui.Text(c, "AGPL-3.0 开源").FontSize(13).TextColor(ink.muted).Margin(0, 0, 0, 6)
	})
}
