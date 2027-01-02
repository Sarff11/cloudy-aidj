package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// updateDialog shows the update in the app's own glass: the check under way,
// the release notes of an update, the download of it and the restart into it.
// Its head says where it is at, once, under the dialogs' one title.
func (a *app) updateDialog() {
	u := &a.update
	ink := a.inkOn(false)
	// What the dialog is built for; the download's progress is followed in
	// place.
	type at struct {
		checking, ready, downloading bool
		err                          string
		up                           *mygo.Update
	}
	a.dialog("update", 0.35, &u.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		panel.Style(s.Width(440), s.TextColor(ink.text))
		panel.Children(func() {
			by(func() at { return at{u.checking, u.ready, u.downloading, u.err, u.up} }, func(at) {
				a.updateBody(ink)
			})
		})
	})
}

// installLabel is what the button that installs up says.
func installLabel(up *mygo.Update) string {
	if up.Older {
		return "回到稳定版"
	}
	return "下载并安装"
}

// updateNotes shows the release notes of up, the Markdown they come in
// tamed to the lines the pane shows.
func (a *app) updateNotes(up *mygo.Update, ink paneInk) {
	if up == nil {
		return
	}
	a.notesBox(up.Version, up.Notes, ink)
}

// notesBox shows release notes of version in a box of their own, which
// scrolls when they run long.
func (a *app) notesBox(version, notes string, ink paneInk) {
	a.notesBoxSized(version, notes, ink, 210, 12.5)
}

// notesBoxSized is notesBox at most most tall, its text at size.
func (a *app) notesBoxSized(version, notes string, ink paneInk, most, size float32) {
	notes = cleanNotes(version, notes)
	if notes == "" {
		return
	}
	ui.ScrollView().Style(s.MaxHeight(most), s.Padding(12, 16), s.Radius(14), s.Background(ink.hover), s.BorderWidth(0.5), s.BorderColor(ink.line)).ScrollbarInsets(s.Pad(8, 0, 8, 0)).Children(func() {
		notesText(notes, ink, size, ink.muted)
	})
}

// updateProgress draws how far the download of the update is.
func (a *app) updateProgress(ink paneInk) {
	bar := ui.Box().Style(s.Height(6), s.Radius(3), s.Background(ink.press)).Draw(func(p *ui.Painter, r ui.Rect) {
		if a.update.total <= 0 || a.update.got <= 0 {
			return
		}
		frac := min(float32(a.update.got)/float32(a.update.total), 1)
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * frac, H: r.H}, a.pal.accent, 3)
	})
	redrawn(bar, func() {})
}

// cleanNotes are the release notes of version without what the pane says
// itself, the version in a heading of its own, and without pictures.
func cleanNotes(version, notes string) string {
	var out []string
	said := false
	for _, line := range strings.Split(strings.ReplaceAll(notes, "\r\n", "\n"), "\n") {
		bare := strings.TrimSpace(line)
		if strings.HasPrefix(bare, "![") {
			continue
		}
		if !said && bare != "" {
			said = true
			if sameVersion(strings.TrimLeft(bare, "# "), version) {
				continue
			}
		}
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// notesText shows notes, cleaned, as the Markdown they are, at size: text
// in color, and what stands out of it, its headings and strong words, in
// the ink's.
func notesText(notes string, ink paneInk, size float32, color s.Color) {
	th := &markdown.Theme{
		FontSize: size, Text: color, Muted: ink.muted, Link: pal.accent, Strong: ink.text, StrongWeight: 700,
		BlockSpacing: 0.6, ItemSpacing: 0.45, ListIndent: 1.3, QuoteBar: ink.line, Rule: ink.line,
		Code: ink.text, CodeBackground: ink.hover, CodeBlockBackground: ink.hover, CodeBlockBorder: ink.line,
	}
	for i := range th.Headings {
		th.Headings[i] = markdown.HeadingStyle{Size: 1.22, Weight: 700, Color: ink.text, Top: 1.4, Bottom: 0.55}
		// CHANGELOG.md, whose versions are of level 2, has its of level 3.
		if i > 2 {
			th.Headings[i].Size = 1.1
		}
	}
	markdown.View(notes, &markdown.Options{Theme: th})
}

// updateBody is what the update dialog shows for where the update is at.
func (a *app) updateBody(ink paneInk) {
	u := &a.update
	current := ""
	if v := mygo.App.Version(); v != "" {
		current = "当前版本 " + v
	}
	title, sub := "已是最新版本", current
	switch {
	case u.checking:
		title, sub = "正在检查更新", current
	case u.ready:
		title, sub = "新版本已经装好", "重启后生效"
		if u.up != nil && u.up.Older {
			title = "稳定版已经装好"
		}
	case u.err != "":
		title, sub = "没能检查更新", u.err
		if u.installing {
			title = "没能装好更新"
		}
		if u.byHand {
			title = "回到稳定版要重新安装"
		}
	case u.up != nil:
		title, sub = "新版本 "+u.up.Version, current
		if u.up.Older {
			title = "回到稳定版 " + u.up.Version
		}
		if !u.up.Date.IsZero() {
			sub = strings.TrimSuffix(u.up.Date.Format("2006年1月2日")+" 发布 · "+sub, " · ")
		}
	}
	close := func() { u.open = false }
	dialogHeader(ink, title, sub, close)
	if (u.downloading || u.up != nil) && !u.ready && u.err == "" {
		ui.Column().Style(s.Padding(0, 28), s.Gap(12)).Children(func() {
			if u.up != nil && u.up.Older {
				ui.Text("预览版里新增的设置会恢复默认，现在的设置会先备份").Style(s.FontSize(13), s.TextColor(ink.muted), s.LineHeight(1.5))
			}
			a.updateNotes(u.up, ink)
			if u.downloading {
				a.updateProgress(ink)
			}
		})
	}
	dialogFooter(func() {
		if u.downloading {
			ui.Text(now(func() string {
				if u.total > 0 {
					return fmt.Sprintf("正在下载 %d%%", int(float64(u.got)*100/float64(u.total)))
				}
				return "正在下载…"
			})).Style(s.FontSize(12), s.TextColor(ink.muted), s.FontFeatures("tnum"))
			return
		}
		later := func(label string) { settingButton(ink, label, nil, false, false).OnClick(close) }
		switch {
		case u.ready:
			later("稍后")
			primaryButton("立即重启", nil).OnClick(func() { relaunchApp() })
		case u.up != nil && u.err == "":
			later("稍后")
			primaryButton(installLabel(u.up), iconDownload).OnClick(a.installUpdate)
		case u.err != "":
			// Neither GitHub nor its mirrors: the installers wait on a
			// cloud drive reachable from anywhere.
			if manualDownloadURL != "" {
				settingButton(ink, "从夸克网盘下载", iconDownload, false, false).OnClick(func() {
					mygo.Shell.OpenExternal(manualDownloadURL)
				})
			}
			later("关闭")
			if u.byHand {
				primaryButton("去下载", iconDownload).OnClick(func() { mygo.Shell.OpenExternal(releasesURL + "latest") })
				return
			}
			primaryButton("重试", iconReload).OnClick(a.checkForUpdates)
		default:
			later("关闭")
		}
	})
}
