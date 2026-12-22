package app

import (
	"cmp"

	"github.com/egoist/mygo/legacy/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/plugin"
)

// The login window signs in to every source that has an account, after
// Folia's (#655): the sources down the left, each with who is signed in,
// and on the right the one picked, its code to scan or its account. A
// source turned off, or kept only for matching, isn't there.

// loginSource is a source in the login window.
type loginSource struct {
	id, name string
	p        *plugin.Plugin // nil for NetEase as the main source, with a face of its own
	main     bool           // the main source, whose account is Cloudy's
	many     bool           // there are others, so that being the main one tells
	prof     *music.Account
	status   string
}

// loginSources are those the listener may sign in to: the main source
// first, then the plugins as their list has them.
func (a *app) loginSources() []loginSource {
	var list []loginSource
	if main := accountSource(); installedSource(main) {
		s := loginSource{id: main, name: accountSourceName(), prof: a.profile, status: "未登录", main: true}
		if a.signsInAsPlugin(main) {
			s.p = a.plugins.installed[main]
		}
		switch {
		case a.plugins.mainSwitching:
			s.status = "正在读取…"
		case a.profile != nil:
			s.status = cmp.Or(a.profile.Name, "已登录")
		}
		list = append(list, s)
	}
	for _, item := range a.pluginList() {
		p := a.plugins.installed[item.Info.ID]
		if p == nil || !hasPluginAccount(p) {
			continue
		}
		acc := a.pluginAccountOf(p)
		if !acc.asked {
			a.askPluginAccount(p, nil)
		}
		s := loginSource{id: item.Info.ID, name: cmp.Or(item.Info.Name, item.Info.ID), p: p, prof: acc.prof}
		switch {
		case acc.prof != nil:
			s.status = cmp.Or(acc.prof.Name, "已登录")
		case acc.failed:
			s.status = "读取失败"
		case !acc.known:
			s.status = "正在读取…"
		default:
			s.status = "未登录"
		}
		list = append(list, s)
	}
	for i := range list {
		list[i].many = len(list) > 1
	}
	return list
}

// openLoginFor opens the login window on the source of id. Nobody signed in
// to it, its sign-in starts at once.
func (a *app) openLoginFor(id string) {
	if id == accountSource() && !a.signsInAsPlugin(id) {
		if a.profile == nil {
			a.openLogin()
			return
		}
		a.closePrivateMessages()
		a.login = loginState{open: true, gen: a.login.gen + 1, pick: id}
		return
	}
	p := a.plugins.installed[id]
	if !a.signsInAsPlugin(id) {
		return
	}
	a.closePrivateMessages()
	a.login = loginState{open: true, gen: a.login.gen + 1, pick: id}
	a.askPluginAccount(p, func(s *pluginAccount) {
		l := &a.pluginUI.login
		if a.login.open && a.login.pick == id && s.prof == nil && !s.failed && !(l.open && l.p == p) {
			a.openPluginLogin(p)
		}
	})
}

// loginDialog is the login window.
func (a *app) loginDialog(c *ui.Context) {
	a.stopPluginLogin()
	a.mainLeaving(c)
	l, m := &a.login, &a.lm
	switch {
	case l.open:
		m.through = false
	case m.through:
		// It left as the account flew out of it, faded already.
		return
	default:
		m.done = loginDone{}
	}
	m.face = ui.Rect{} // noted again as the account shows
	leaving := a.loginLeaving(c.Now())
	a.dialog(c, "login", 0.35*(1-leaving), &l.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		if b := panel.Bounds(); b.W > 0 {
			m.panel = b
		}
		if leaving > 0 {
			panel.Opacity(1 - leaving)
			if a.motion == motionFull {
				s := 1 + 0.06*leaving
				panel.Scale(s, s)
			}
		}
		ink := a.inkOn(false)
		panel.TextColor(ink.text)
		list := a.loginSources()
		a.loginTint(c, l.pick)
		ui.Row(c).Size(720, 500).AlignItems(ui.Stretch).Children(func() {
			a.loginColumn(c, ink, list)
			side := ui.Column(c.Key("login-side")).Grow(1).MinWidth(0).Padding(28, 32, 26, 32).Gap(6).
				AlignItems(ui.Center).Justify(ui.Center)
			side.Children(func() { a.loginSide(c, ink, side, list) })
		})
		a.loginDoneView(c)
		if iconButton(c.Key("login-close"), iconX, 16, ink.muted, "关闭").Absolute().Top(14).Right(14).Clicked() {
			l.open = false
		}
	})
}

// loginColumn lists the sources, and the way to add one.
func (a *app) loginColumn(c *ui.Context, ink paneInk, list []loginSource) {
	line := ink.line
	ui.Column(c.Key("login-sources")).Width(232).Shrink(0).Padding(22, 12, 16, 14).Gap(2).Label("音源").Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y + 20, W: 1, H: r.H - 40}, line, 0)
	}).Children(func() {
		ui.Text(c, "音源账号").FontSize(13).FontWeight(600).TextColor(ink.muted).Margin(0, 0, 8, 8)
		ui.Scroll(c.Key("login-source-list")).Grow(1).MinHeight(0).Gap(2).Children(func() {
			picked := -1
			for i, s := range list {
				if s.id == a.login.pick {
					picked = i
				}
			}
			a.loginLens(c, ink, picked, a.login.pick)
			next := make(map[string]int, len(list))
			for i, s := range list {
				a.loginSourceRow(c, ink, s, i, next)
			}
			a.lm.rows = next
		})
		add := ui.ButtonBase(c.Key("login-add")).Height(40).PaddingX(10).Gap(10).Radius(14).AlignItems(ui.Center).
			Justify(ui.Start).FocusRing(false).Label("添加插件…")
		if add.Hovered() {
			add.Background(ink.hover.Alpha(0.6))
		}
		add.TextColor(ink.text).Children(func() {
			ui.Icon(c, iconPuzzle).Size(16, 16).TextColor(ink.muted)
			ui.Text(c, "添加插件…").FontSize(13.5)
		})
		if add.Clicked() {
			a.login.open = false
			a.pluginUI.adding, a.pluginUI.asked = true, false
		}
	})
}

// loginSourceRow is the row of s, at in the list. The row picked lies on
// the lens (loginLens), which slides to it.
func (a *app) loginSourceRow(c *ui.Context, ink paneInk, s loginSource, at int, next map[string]int) {
	selected := a.login.pick == s.id
	label := s.name + "：" + s.status
	if s.main && s.many {
		label = s.name + "（主平台）：" + s.status
	}
	b := ui.ButtonBase(c.Key("login-source-" + s.id)).Height(52).PaddingX(10).Gap(10).Radius(14).AlignItems(ui.Center).
		Justify(ui.Start).FocusRing(false).Label(label).Selected(selected)
	bg, weight := ui.Transparent, 500
	if selected {
		weight = 600
	} else if b.Hovered() {
		bg = ink.hover.Alpha(0.6)
	}
	b.Background(b.AnimateColor("bg", bg, motionHover))
	a.loginRowMoved(b, s.id, at, next)
	b.TextColor(ink.text).Children(func() {
		if s.prof != nil && s.prof.ImageURL != "" {
			a.avatar(c, s.prof.ImageURL, 32, ink.press)
		} else {
			a.sourceMark(c, s.id, s.name, 32)
		}
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).MinWidth(0).Children(func() {
				ui.Text(c, s.name).FontSize(14).FontWeight(weight).SingleLine().Shrink(1).MinWidth(0)
				if s.main && s.many {
					a.mainTag(c, s.id)
				}
			})
			ui.Text(c, s.status).FontSize(12).TextColor(ink.muted).SingleLine()
		})
	})
	if b.Clicked() && !selected {
		a.openLoginFor(s.id)
	}
}

// sourceMark is a source's first letter on a round tile of its color, for
// one with no picture of its own.
func (a *app) sourceMark(c *ui.Context, id, name string, size float32) {
	ui.Box(c).Size(size, size).Radius(size / 2).Shrink(0).Center().LinearGradient(colorSurface(a.sourceColor(id))).Children(func() {
		ui.Text(c, firstLetter(name)).FontSize(size * 0.44).FontWeight(600).TextColor(white)
	})
}

// mainTag marks the main source's row, in its color.
func (a *app) mainTag(c *ui.Context, id string) {
	color := a.sourceColor(id)
	ink := color.Mix(white, 0.35)
	if !a.pal.dark {
		ink = color.Mix(ui.RGB(0, 0, 0), 0.2)
	}
	ui.Box(c).Height(17).PaddingX(6).Radius(999).Shrink(0).Center().Background(color.Alpha(0.18)).Children(func() {
		ui.Text(c, "主平台").FontSize(10.5).FontWeight(600).TextColor(ink)
	})
}

// accountFace is the account signed in on the side: its picture in a ring of
// its source's color, the source's mark at its corner.
func (a *app) accountFace(c *ui.Context, ink paneInk, s loginSource, size float32) {
	color := a.sourceColor(s.id)
	ring := size + 8
	ui.Box(c).Size(ring, ring).Shrink(0).Center().Children(func() {
		ui.Box(c).Absolute().Top(0).Left(0).Size(ring, ring).Radius(ring/2).Border(1.5, color.Alpha(0.55))
		pic := ui.Box(c.Key("login-face")).Size(size, size).Shrink(0)
		if b := pic.Bounds(); b.W > 0 {
			a.lm.face = b
		}
		pic.Children(func() { a.accountPicture(c, s.prof.ImageURL, firstLetter(cmp.Or(s.prof.Name, s.name)), color, size) })
		if s.p != nil || s.id != music.NetEase || s.many {
			mark := float32(24)
			ui.Box(c).Absolute().Right(0).Bottom(0).Size(mark, mark).Radius(mark/2).Center().
				LinearGradient(colorSurface(color)).Shadow(0, 2, 6, 0, ui.RGBA(0, 0, 0, 0.3)).Children(func() {
				ui.Text(c, firstLetter(s.name)).FontSize(11).FontWeight(700).TextColor(white)
			})
		}
	})
}

// loginSide is the picked source: its sign-in, or who is signed in.
func (a *app) loginSide(c *ui.Context, ink paneInk, side ui.Element, list []loginSource) {
	var picked *loginSource
	for i := range list {
		if list[i].id == a.login.pick {
			picked = &list[i]
		}
	}
	a.loginSee(c, side, a.loginSceneOf(picked))
	switch {
	case picked == nil && len(list) > 0:
		// What was picked went, turned off: the first in its place.
		a.openLoginFor(list[0].id)
	case picked == nil:
		ui.Text(c, "还没有能登录的音源").FontSize(20).FontWeight(700)
		ui.Text(c, "装一个支持登录的音源插件，就能在这里登录").FontSize(13).TextColor(ink.muted).TextAlign(ui.Center)
	case picked.main && a.plugins.mainSwitching:
		ui.Text(c, loginTitle(picked.name)).FontSize(20).FontWeight(700).TextAlign(ui.Center)
		ui.Text(c, "正在读取账号…").FontSize(13).TextColor(ink.muted)
	case picked.p == nil && (picked.prof == nil || a.login.finished):
		a.neteaseLogin(c, side)
	case picked.p != nil && a.pluginUI.login.open && a.pluginUI.login.p == picked.p:
		a.pluginLoginSide(c)
	case picked.prof != nil:
		a.loginAccount(c, ink, *picked)
	default:
		a.loginOut(c, ink, *picked)
	}
}

// loginAccount is who is signed in to s, and the way out, asked about
// first.
func (a *app) loginAccount(c *ui.Context, ink paneInk, s loginSource) {
	l := &a.login
	a.accountFace(c, ink, s, 88)
	ui.Text(c, cmp.Or(s.prof.Name, "已登录")).FontSize(22).FontWeight(700).Margin(14, 0, 0, 0).SingleLine()
	words := "已登录" + s.name + "账号"
	ui.Text(c, words).FontSize(13).TextColor(ink.muted)
	canLeave := s.p == nil || s.p.Can("signOut")
	canMain := !s.main && s.p != nil && canBeMain(s.p)
	if !canLeave && !canMain {
		return
	}
	leaving := s.p != nil && a.pluginAccountOf(s.p).leaving
	ui.Row(c).Gap(10).Margin(20, 0, 0, 0).Children(func() {
		if canMain && !l.leaving && !leaving {
			if b := pillButton(c.Key("login-main"), nil, "设为主平台", a.sourceColor(s.id), white); b.Clicked() {
				a.makeMain(c, s, b)
			}
		}
		if !canLeave {
			return
		}
		switch {
		case leaving:
			settingButton(c.Key("login-leaving"), ink, "正在退出…", nil, true, false).Height(36)
		case l.leaving:
			if settingButton(c.Key("login-stay"), ink, "取消", nil, false, false).Height(36).Clicked() {
				l.leaving = false
			}
			if dangerButton(c.Key("login-leave"), "退出登录", iconSignOut, false).Height(36).Clicked() {
				l.leaving = false
				if s.p == nil || s.main {
					a.signOut()
				} else {
					a.pluginSignOut(s.p)
				}
			}
		default:
			if settingButton(c.Key("login-ask-leave"), ink, "退出登录…", nil, false, true).Height(36).Clicked() {
				l.leaving = true
			}
		}
	})
}

// loginOut is a source nobody is signed in to, with no sign-in under way:
// as one failed or was closed, or its account couldn't be read.
func (a *app) loginOut(c *ui.Context, ink paneInk, s loginSource) {
	ui.Text(c, loginTitle(s.name)).FontSize(20).FontWeight(700).TextAlign(ui.Center)
	sub := "还没有登录"
	switch s.status {
	case "读取失败":
		sub = "没能读取账号，可以重新登录"
	case "正在读取…":
		sub = "正在读取账号…"
	}
	ui.Text(c, sub).FontSize(13).TextColor(ink.muted).TextAlign(ui.Center)
	if s.status == "正在读取…" {
		return
	}
	ui.Box(c).Margin(14, 0, 0, 0).Children(func() {
		if pillButton(c.Key("login-start"), nil, "登录", a.pal.accent, a.pal.onAccent).Clicked() {
			a.openPluginLogin(s.p)
		}
	})
}
