package app

import (
	"cmp"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"rsc.io/qr"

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
func (a *app) loginDialog() {
	l, m := &a.login, &a.lm
	a.mainLeaving()
	hereRev := here().rev
	ui.Effect(func() {
		hereRev.Get()
		a.stopPluginLogin()
		if l.open {
			m.through = false
		} else {
			m.done = loginDone{}
		}
	})
	a.growing("login", func() bool { return l.open }, growOpen, func(g *grown) {
		a.dialogsUp++
		ui.OnCleanup(func() { a.dialogsUp-- })
		shown := ui.NewSignal(true)
		ui.Watch(shown.Get, func(on, _ bool) {
			if !on {
				l.open = false
				shown.Set(true)
				a.redraw()
			}
		})
		d := &dialogCome{grown: g, flies: g.use && a.motion == motionFull}
		ui.DialogBase(shown, func(back, panel ui.Element) {
			leave := ui.NewSignal(float32(0))
			follow(func() [2]time.Time { return [2]time.Time{m.mainLeft, m.done.at} }, func(ts, _ [2]time.Time) {
				leave.Set(0)
				if ts[0].IsZero() && !m.done.out {
					return
				}
				ui.OnFrame(func(f ui.Frame) bool {
					if ts != [2]time.Time{m.mainLeft, m.done.at} {
						return false
					}
					v := a.loginLeaving(f.Now)
					leave.Set(v)
					return v < 1
				})
			})
			k := now(func() float32 {
				if m.through {
					return 0
				}
				return 1 - leave.Get()
			})
			back.Style(style.Background(func() style.Color { return style.RGBA(0, 0, 0, .35*d.at()*k()) }))
			a.dialogPane(panel, 26, false)
			if d.flies {
				flyPanel(panel, d)
			} else if a.motion == motionFull {
				panel.Style(ui.LivePose(func() style.Transform { return style.Transform{Scale: lerp(.92, 1, d.at())} }))
			}
			panel.Style(ui.LiveOpacity(func() float32 { return d.at() * k() }))
			if a.motion == motionFull {
				panel.Style(style.Scale(func() float32 { return 1 + .06*leave.Get() }))
			}
			loginBounds(panel, &m.panel)
			ink := a.inkOn(false)
			panel.Style(style.TextColor(ink.text))
			a.loginTint()
			list := ui.NewMemoFunc(now(a.loginSources), slices.Equal[[]loginSource])
			ui.Row().Style(style.Width(720), style.Height(500), style.Align(style.Stretch)).Children(func() {
				ui.Dynamic(func() { a.loginColumn(ink, list.Get()) })
				type scene struct {
					source                           loginSource
					state                            loginState
					method, gen, mode                int
					code                             *qr.Code
					image                            *ui.Bitmap
					text, err, avatar, scanner, step string
					leaving, pluginOpen              bool
				}
				by(func() scene {
					p := &a.pluginUI.login
					st := *l
					st.cookieText, st.cookieErr, st.cookieBusy = "", "", false
					key := scene{state: st, method: p.method, gen: p.gen, mode: a.motion, code: p.code, image: p.picture, text: p.text, err: p.err, avatar: p.avatar, scanner: p.scanner, pluginOpen: p.open}
					for _, src := range list.Get() {
						if src.id == l.pick {
							key.source = src
							key.step = a.loginSceneOf(&src)
							key.leaving = src.main && a.signOutBusy || src.p != nil && a.pluginAccountOf(src.p).leaving
							break
						}
					}
					return key
				}, func(key scene) {
					m.face = ui.Rect{}
					side := ui.Column().Key("login-side").Style(style.Grow(1), style.MinWidth(0), style.Padding(28, 32, 26, 32), style.Gap(6), centered)
					side.Children(func() { a.loginSide(ink, side, list.Peek()) })
				})
			})
			a.loginDoneView()
			iconButton(iconX, 16, ink.muted, "关闭").Key("login-close").Style(style.Position(style.Absolute), style.Top(14), style.Right(14)).OnClick(func() { l.open = false })
		})
	})
}

// loginColumn lists the sources, and the way to add one.
func (a *app) loginColumn(ink paneInk, list []loginSource) {
	line := ink.line
	ui.Column().Key("login-sources").Style(style.Width(232), style.Shrink(0), style.Padding(22, 12, 16, 14), style.Gap(2)).Label(a.accountsTitle()).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y + 20, W: 1, H: r.H - 40}, line, 0)
	}).Children(func() {
		ui.Text(a.accountsTitle()).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(ink.muted), style.Margin(0, 0, 8, 8))
		barBeside(ui.ScrollView().Key("login-source-list").Style(style.Grow(1), style.MinHeight(0), style.Gap(2)), 12).Children(func() {
			a.loginLens(ink, list)
			next := make(map[string]int, len(list))
			for i, s := range list {
				a.loginSourceRow(ink, s, i, next)
			}
			a.lm.rows = next
		})
		if !a.showsPlugins() {
			ui.Text("更多音源，敬请期待").Key("login-more").Style(style.FontSize(13), style.TextColor(ink.muted), style.Margin(0, 0, 8, 10))
			return
		}
		add := ui.ButtonBase().Key("login-add").Style(style.Height(40), style.Padding(0, 10), style.Gap(10), style.Radius(14), style.Align(style.Center), style.Justify(style.Start)).FocusRing(false).Label("添加插件")
		add.Style(style.Hover(style.Background(ink.hover.Alpha(.6))))
		add.Style(style.TextColor(ink.text)).Children(func() {
			ui.Icon(iconPuzzle).Style(style.Width(16), style.Height(16), style.TextColor(ink.muted))
			ui.Text("添加插件").Style(style.FontSize(13.5))
		})
		add.OnClick(func() {
			a.login.open = false
			a.pluginUI.adding, a.pluginUI.asked = true, false
		})
	})
}

// loginSourceRow is the row of s, at in the list. The row picked lies on
// the lens (loginLens), which slides to it.
func (a *app) loginSourceRow(ink paneInk, s loginSource, at int, next map[string]int) {
	selected := now(func() bool { return a.login.pick == s.id })
	label := s.name + "：" + s.status
	if s.main && s.many {
		label = s.name + "（主平台）：" + s.status
	}
	b := ui.ButtonBase().Key("login-source-"+s.id).Style(style.Height(52), style.Padding(0, 10), style.Gap(10), style.Radius(14), style.Align(style.Center), style.Justify(style.Start)).FocusRing(false).Label(label).AccessSelected(selected)
	hover := hovering(b)
	b.Style(style.Background(style.Transparent), style.When(func() bool { return !selected() && hover.Get() }, style.Background(ink.hover.Alpha(.6))), turnColors)
	a.loginRowMoved(b, s.id, at, next)
	b.Style(style.TextColor(ink.text)).Children(func() {
		if s.prof != nil && s.prof.ImageURL != "" {
			a.avatar(just(s.prof.ImageURL), 32, ink.press)
		} else {
			a.sourceMark(s.id, s.name, 32)
		}
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.MinWidth(0)).Children(func() {
				ui.Text(s.name).Style(style.FontSize(14), style.FontWeight(500), style.When(selected, style.FontWeight(600)), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				if s.main && s.many {
					a.mainTag(s.id)
				}
			})
			ui.Text(s.status).Style(style.FontSize(12), style.TextColor(ink.muted), style.SingleLine(true))
		})
	})
	b.OnClick(func() {
		if !selected() {
			a.openLoginFor(s.id)
		}
	})
}

// sourceMark is a source's first letter on a round tile of its color, for
// one with no picture of its own.
func (a *app) sourceMark(id, name string, size float32) {

	ui.Box().Style(style.Width(size), style.Height(size), style.Radius(size/2), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), ui.GradientFill(colorSurface(a.sourceColor(id)))).Children(func() {
		ui.Text(firstLetter(name)).Style(style.FontSize(size*0.44), style.FontWeight(600), style.TextColor(white))
	})
}

// mainTag marks the main source's row, in its color.
func (a *app) mainTag(id string) {
	color := a.sourceColor(id)
	ink := color.Mix(white, 0.35)
	if !a.pal.dark {
		ink = color.Mix(style.RGB(0, 0, 0), 0.2)
	}

	ui.Box().Style(style.Height(17), style.Padding(0, 6, 0, 6), style.Radius(999), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Background(color.Alpha(0.18))).Children(func() {

		ui.Text("主平台").Style(style.FontSize(10.5), style.FontWeight(600), style.TextColor(ink))
	})
}

// accountFace is the account signed in on the side: its picture in a ring of
// its source's color, the source's mark at its corner.
func (a *app) accountFace(ink paneInk, s loginSource, size float32) {
	color := a.sourceColor(s.id)
	ring := size + 8
	ui.Box().Style(style.Width(ring), style.Height(ring), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {

		ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(ring), style.Height(ring), style.Radius(ring/2), style.BorderWidth(1.5), style.BorderColor(color.Alpha(0.55)))
		pic := ui.Box().Key("login-face").Style(style.Width(size), style.Height(size), style.NoShrink(true))
		loginBounds(pic, &a.lm.face)
		pic.Children(func() { a.accountPicture(s.prof.ImageURL, firstLetter(cmp.Or(s.prof.Name, s.name)), color, size) })
		if s.p != nil || s.id != music.NetEase || s.many {
			mark := float32(24)

			ui.Box().Style(style.Position(style.Absolute), style.Right(0), style.Bottom(0), style.Width(mark), style.Height(mark), style.Radius(mark/2), style.Align(style.Center), style.Justify(style.Center), ui.GradientFill(colorSurface(color)), style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 6, Spread: 0, Color: style.RGBA(0, 0, 0, 0.3)})).Children(func() {
				ui.Text(firstLetter(s.name)).Style(style.FontSize(11), style.FontWeight(700), style.TextColor(white))
			})
		}
	})
}

// loginSide is the picked source: its sign-in, or who is signed in.
func (a *app) loginSide(ink paneInk, side ui.Element, list []loginSource) {
	var picked *loginSource
	for i := range list {
		if list[i].id == a.login.pick {
			picked = &list[i]
		}
	}
	a.loginSee(side, a.loginSceneOf(picked))

	switch {
	case picked == nil && len(list) > 0:
		// What was picked went, turned off: the first in its place.
		a.openLoginFor(list[0].id)
	case picked == nil && !a.showsPlugins():
		ui.Text("网易云音乐没有准备好").Style(style.FontSize(20), style.FontWeight(700))
		ui.Text("请到首页重试").Style(style.FontSize(13), style.TextColor(ink.muted))
	case picked == nil:
		ui.Text("还没有能登录的音源").Style(style.FontSize(20), style.FontWeight(700))

		ui.Text("装一个支持登录的音源插件，就能在这里登录").Style(style.FontSize(13), style.TextColor(ink.muted), style.TextAlign(style.Center))
	case picked.main && a.plugins.mainSwitching:
		ui.Text(loginTitle(picked.name)).Style(style.FontSize(20), style.FontWeight(700), style.TextAlign(style.Center))

		ui.Text("正在读取账号…").Style(style.FontSize(13), style.TextColor(ink.muted))
	case picked.p == nil && (picked.prof == nil || a.login.finished):
		a.neteaseLogin(side)
	case picked.p != nil && a.pluginUI.login.open && a.pluginUI.login.p == picked.p:
		a.pluginLoginSide()
	case picked.prof != nil:
		a.loginAccount(ink, *picked)
	default:
		a.loginOut(ink, *picked)
	}
}

// loginAccount is who is signed in to s, and the way out, asked about
// first.
func (a *app) loginAccount(ink paneInk, s loginSource) {
	l := &a.login
	a.accountFace(ink, s, 88)
	ui.Text(cmp.Or(s.prof.Name, "已登录")).Style(style.FontSize(22), style.FontWeight(700), style.Margin(14, 0, 0, 0), style.SingleLine(true))
	words := "已登录" + s.name + "账号"
	ui.Text(words).Style(style.FontSize(13), style.TextColor(ink.muted))
	canLeave := s.p == nil || s.p.Can("signOut")
	canMain := !s.main && s.p != nil && canBeMain(s.p)
	if !canLeave && !canMain {
		return
	}
	leaving := s.main && a.signOutBusy || s.p != nil && a.pluginAccountOf(s.p).leaving
	ui.Row().Style(style.Gap(10), style.Margin(20, 0, 0, 0)).Children(func() {
		if canMain && !l.leaving && !leaving {
			b := pillButton(nil, "设为主平台", a.sourceColor(s.id), white).Key("login-main")
			b.OnClick(func() {
				a.makeMain(s, b)
			})
		}
		if !canLeave {
			return
		}
		switch {
		case leaving:
			settingButton(ink, "正在退出…", nil, true, false).Key("login-leaving").Style(style.Height(36))
		case l.leaving:
			settingButton(ink, "取消", nil, false, false).Key("login-stay").Style(style.Height(36)).OnClick(func() {
				l.leaving = false
			})
			dangerButton("退出登录", iconSignOut).Key("login-leave").Style(style.Height(36)).OnClick(func() {
				l.leaving = false
				if s.p == nil || s.main {
					a.signOut()
				} else {
					a.pluginSignOut(s.p)
				}
			})
		default:
			settingButton(ink, "退出登录", nil, false, true).Key("login-ask-leave").Style(style.Height(36)).OnClick(func() {
				l.leaving = true
			})
		}
	})
}

// loginOut is a source nobody is signed in to, with no sign-in under way:
// as one failed or was closed, or its account couldn't be read.
func (a *app) loginOut(ink paneInk, s loginSource) {
	ui.Text(loginTitle(s.name)).Style(style.FontSize(20), style.FontWeight(700), style.TextAlign(style.Center))
	sub := "还没有登录"
	switch s.status {
	case "读取失败":
		sub = "没能读取账号，可以重新登录"
	case "正在读取…":
		sub = "正在读取账号…"
	}

	ui.Text(sub).Style(style.FontSize(13), style.TextColor(ink.muted), style.TextAlign(style.Center))
	if s.status == "正在读取…" {
		return
	}
	ui.Box().Style(style.Margin(14, 0, 0, 0)).Children(func() {

		pillButton(nil, "登录", pal.accent, pal.onAccent).OnClick(func() {
			a.openPluginLogin(s.p)
		})
	})
}
